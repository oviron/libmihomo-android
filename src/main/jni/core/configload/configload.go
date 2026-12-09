// Package configload parses a mihomo profile and applies it only once it is
// complete: a refused profile leaves what runs exactly as it was, and a
// tunnel never routes through a config the user did not write.
package configload

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"sync"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/common/yaml"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	"github.com/metacubex/mihomo/hub/executor"
	"github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/tunnel"

	"github.com/oviron/libmihomo-android/geodb"
)

// Profile is a parsed config ready to apply, with what parsing loses: the
// YAML order of its proxy groups, and what it reads from the geo databases.
type Profile struct {
	Config        *config.Config
	GroupOrder    []string
	GroupExpected map[string]string
	Geo           geodb.Use
}

// ErrEmptyProfile refuses a profile with nothing to route by: no proxies,
// providers or rules and no mode of its own. Applied, it routes everything
// DIRECT without saying so. A profile that names its mode (direct, say)
// means it.
var ErrEmptyProfile = errors.New("the profile has no proxies, providers, rules or mode")

func isEmpty(raw *config.RawConfig, buf []byte) bool {
	if len(raw.Proxy) > 0 || len(raw.ProxyProvider) > 0 || len(raw.Rule) > 0 || len(raw.RuleProvider) > 0 {
		return false
	}
	var keys struct {
		Mode *string `yaml:"mode"`
	}
	// An age-encrypted profile does not decode here; with nothing else in
	// it, it counts as naming no mode.
	if err := yaml.Unmarshal(buf, &keys); err != nil {
		return true
	}
	return keys.Mode == nil
}

// ensureGeo makes sure the country database the candidate's geodata mode
// reads is on disk and valid before parsing, when the candidate switches
// the mode and uses it. The parse then switches the live mode too (see
// parse), and live GEOIP rules read that mode's database at every match:
// a missing MMDB there ends the process (mmdb.IPInstance calls
// log.Fatalln). When the modes match, the parse checks the database
// itself as before.
func ensureGeo(raw *config.RawConfig, geo geodb.Use) error {
	if !geo.Countries || raw.GeodataMode == executor.GetGeneral().GeodataMode {
		return nil
	}
	kind, url := geodb.MMDB, raw.GeoXUrl.Mmdb
	if raw.GeodataMode {
		kind, url = geodb.GeoIP, raw.GeoXUrl.GeoIp
	}
	if err := geodb.Ensure(kind, geo, url); err != nil {
		return fmt.Errorf("geodata-mode %v needs the %s database: %w", raw.GeodataMode, kind, err)
	}
	return nil
}

// Apply loads the profile at path, prepares what it needs before anything
// runs it, selects selected in its groups, and only then hands it to
// mihomo. On any error nothing that runs has changed. Callers serialize
// Apply with every other change of the running config.
func Apply(path string, selected map[string]string) (*Profile, error) {
	profile, err := Load(path)
	if err != nil {
		return nil, err
	}
	if err := Prepare(profile.Config); err != nil {
		return nil, err
	}
	// Selections are set on the groups before they route anything, and
	// again after mihomo restores its cached ones, so the caller's win.
	SelectInGroups(profile.Config.Proxies, selected)
	// No rule matches while the tunnel is suspended (ApplyConfig suspends
	// it as well): the moment to hand mihomo a country MMDB of a new type.
	tunnel.OnSuspend()
	geodb.ApplyPending()
	executor.ApplyConfig(profile.Config, true)
	SelectInGroups(profile.Config.Proxies, selected)
	return profile, nil
}

// Load reads and parses the profile at path. It returns either a complete
// profile or an error, never a fallback.
func Load(path string) (*Profile, error) {
	buf, err := os.ReadFile(path) // #nosec G304 -- path supplied by consumer, runs in app sandbox
	if err != nil {
		return nil, err
	}
	raw, err := config.UnmarshalRawConfig(buf)
	if err != nil {
		return nil, err
	}
	if isEmpty(raw, buf) {
		return nil, ErrEmptyProfile
	}
	// Snapshot the YAML group order before ParseRawConfig: it sorts
	// raw.ProxyGroup in place.
	order, expected := groupOrder(raw)
	geo := geoUse(raw)
	geo.GeodataMode = raw.GeodataMode
	if err := ensureGeo(raw, geo); err != nil {
		return nil, err
	}

	// With the database the candidate's mode reads ensured, the parse may
	// switch the mode (it initializes that database for the candidate's
	// GEOIP rules); otherwise it keeps the live one.
	cfg, err := parse(raw, !geo.Countries)
	if err != nil {
		return nil, err
	}
	return &Profile{Config: cfg, GroupOrder: order, GroupExpected: expected, Geo: geo}, nil
}

// parse runs mihomo's ParseRawConfig without letting it reach the running
// tunnel. ParseRawConfig applies the candidate's general settings for its
// whole duration (temporaryUpdateGeneral, hub/executor/executor.go), which
// can be minutes while a geo database downloads; among them is the tunnel
// mode, so a candidate with mode: direct would route the live tunnel
// DIRECT meanwhile, and the geodata mode, which live GEOIP rules read at
// every match: switched to MMDB with no MMDB on disk, a live match ends
// the process. Every setting with a live effect that parsing reads only
// to copy is therefore parsed with the live value and set back to the
// candidate's afterwards, including the geodata loader and site matcher,
// and the geodata mode when pinMode is set. The mode cannot be pinned for
// a candidate with GEOIP rules: the parser initializes the database of
// the mode it runs in for them. ensureGeo has fetched that database, so
// the switch is safe; live GEOIP rules meanwhile look their codes up in
// the candidate mode's database, and a code missing there does not match.
//
// What still follows the candidate during the parse: the geo URLs, user
// agent and ETag switch (they only steer downloads, which the geo writers'
// lock keeps the parse's own), the interface cache flush (a refresh), and
// ipv6 when the candidate enables it and the live config does not
// (parseIPV6 reads it again for DNS and tun; DNS may answer AAAA meanwhile).
func parse(raw *config.RawConfig, pinMode bool) (*config.Config, error) {
	want := pinLive(raw, pinMode)
	release := geodb.Hold()
	cfg, err := config.ParseRawConfig(raw)
	release()
	if err != nil {
		return nil, err
	}
	want.restore(cfg.General)
	return cfg, nil
}

// applyOnly are the general settings updateGeneral pushes to the running
// tunnel that parsing never reads.
type applyOnly struct {
	raw               config.RawConfig // only the fields pinLive saves
	mark, idle, intvl int
	geo               geoPin
}

// geodata settings and ipv6 are saved apart, restored the same way.
type geoPin struct {
	mode          bool
	loader, sites string
	ipv6          bool
}

func pinLive(raw *config.RawConfig, pinMode bool) applyOnly {
	live := executor.GetGeneral()
	var saved config.RawConfig
	saved.Mode = raw.Mode
	saved.FindProcessMode = raw.FindProcessMode
	saved.TCPConcurrent = raw.TCPConcurrent
	saved.InboundTfo = raw.InboundTfo
	saved.InboundMPTCP = raw.InboundMPTCP
	saved.DisableKeepAlive = raw.DisableKeepAlive
	saved.UnifiedDelay = raw.UnifiedDelay
	saved.Interface = raw.Interface
	want := applyOnly{raw: saved, mark: raw.RoutingMark, idle: raw.KeepAliveIdle, intvl: raw.KeepAliveInterval}
	want.geo = geoPin{mode: raw.GeodataMode, loader: raw.GeodataLoader, sites: raw.GeositeMatcher, ipv6: raw.IPv6}
	if pinMode {
		raw.GeodataMode = live.GeodataMode
	}
	raw.GeodataLoader = live.GeodataLoader
	raw.GeositeMatcher = live.GeositeMatcher
	// ipv6 off: do now what parseIPV6 would, then parse with the live
	// value. ipv6 on can only follow the candidate: pinning it off would
	// make parseIPV6 drop the IPv6 ranges the candidate asked for.
	if !raw.IPv6 && live.IPv6 {
		raw.DNS.FakeIPRange6 = ""
		raw.Tun.Inet6Address = nil
		raw.IPv6 = true
	}

	raw.Mode = live.Mode
	raw.FindProcessMode = live.FindProcessMode
	raw.TCPConcurrent = live.TCPConcurrent
	raw.InboundTfo = live.InboundTfo
	raw.InboundMPTCP = live.InboundMPTCP
	raw.DisableKeepAlive = live.DisableKeepAlive
	raw.UnifiedDelay = live.UnifiedDelay
	raw.Interface = live.Interface
	raw.RoutingMark = live.RoutingMark
	raw.KeepAliveIdle = live.KeepAliveIdle
	raw.KeepAliveInterval = live.KeepAliveInterval
	return want
}

func (w applyOnly) restore(g *config.General) {
	g.Mode = w.raw.Mode
	g.FindProcessMode = w.raw.FindProcessMode
	g.TCPConcurrent = w.raw.TCPConcurrent
	g.InboundTfo = w.raw.InboundTfo
	g.InboundMPTCP = w.raw.InboundMPTCP
	g.DisableKeepAlive = w.raw.DisableKeepAlive
	g.UnifiedDelay = w.raw.UnifiedDelay
	g.Interface = w.raw.Interface
	g.RoutingMark = w.mark
	g.KeepAliveIdle = w.idle
	g.KeepAliveInterval = w.intvl
	g.GeodataMode = w.geo.mode
	g.GeodataLoader = w.geo.loader
	g.GeositeMatcher = w.geo.sites
	g.IPv6 = w.geo.ipv6
}

// ReadRaw reads the profile at path into mihomo's raw shape, with mihomo's
// defaults for what it leaves out, without parsing it.
func ReadRaw(path string) (*config.RawConfig, error) {
	buf, err := os.ReadFile(path) // #nosec G304 -- path supplied by consumer, runs in app sandbox
	if err != nil {
		return nil, err
	}
	return config.UnmarshalRawConfig(buf)
}

type vehicleOwner interface {
	Vehicle() P.Vehicle
}

// prepareBudget bounds the time Prepare spends fetching providers, all at
// once, while the caller holds the config lock.
var prepareBudget = 20 * time.Second

// Prepare gives every provider content before the config is published.
// mihomo publishes rules and proxies first and initializes providers
// afterwards, only logging a failure (executor.loadProvider), so a
// RULE-SET with no content matches nothing and its traffic falls through
// to later rules, and a group of an empty provider routes DIRECT.
//
// A provider's file on disk is parsed into it now (SideUpdate), so mihomo's
// Initial later finds the same content and does no work; a file that does
// not parse counts as missing. A provider with nothing usable on disk is
// fetched (Update), all at once within prepareBudget. A provider that ends
// up with no content refuses the config, unless its own payload gave it
// fallback content. Classical rule providers may load geo databases while
// parsing, so this runs under the geo writers' lock.
//
// Left to mihomo, with a warning: an HTTP provider with no usable file that
// is fetched through a proxy of its own config (that proxy does not exist
// until the config is applied).
func Prepare(cfg *config.Config) error {
	release := geodb.Hold()
	defer release()

	var providers []P.Provider
	for _, pv := range cfg.Providers {
		if pv.VehicleType() != P.Compatible {
			providers = append(providers, pv)
		}
	}
	for _, pv := range cfg.RuleProviders {
		providers = append(providers, pv)
	}

	var (
		mu      sync.Mutex
		errs    []error
		pending = map[string]bool{}
		wg      sync.WaitGroup
	)
	fail := func(pv P.Provider, err error) {
		if counted(pv) > 0 {
			log.Warnln("[Config] provider %s: %v; using its payload", pv.Name(), err)
			return
		}
		mu.Lock()
		errs = append(errs, fmt.Errorf("provider %s: %w", pv.Name(), err))
		mu.Unlock()
	}
	for _, pv := range providers {
		owner, ok := pv.(vehicleOwner)
		if !ok {
			continue
		}
		v := owner.Vehicle()
		if v.Type() != P.File && v.Type() != P.HTTP {
			continue
		}
		cached := loadCached(pv, v.Path())
		switch {
		case cached == nil:
			continue
		case v.Type() == P.File:
			fail(pv, cached)
			continue
		}
		if proxy := v.Proxy(); proxy != "" && proxy != "DIRECT" {
			log.Warnln("[Config] provider %s has no usable cached copy and is fetched through %s once applied", pv.Name(), proxy)
			continue
		}
		mu.Lock()
		pending[pv.Name()] = true
		mu.Unlock()
		wg.Add(1)
		go func(pv P.Provider) {
			defer wg.Done()
			err := pv.Update()
			mu.Lock()
			delete(pending, pv.Name())
			mu.Unlock()
			if err != nil {
				fail(pv, err)
			}
		}(pv)
	}

	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(prepareBudget):
		mu.Lock()
		for name := range pending {
			pv := find(providers, name)
			if counted(pv) == 0 {
				errs = append(errs, fmt.Errorf("provider %s: not fetched within %v", name, prepareBudget))
			}
		}
		mu.Unlock()
	}
	mu.Lock()
	defer mu.Unlock()
	return errors.Join(errs...)
}

// loadCached parses the provider's file into it. It returns nil once the
// provider has the file's content, otherwise why not.
func loadCached(pv P.Provider, path string) error {
	buf, err := os.ReadFile(path) // #nosec G304 -- provider path from the config, inside the app sandbox
	if err != nil {
		return err
	}
	// SideUpdate is promoted from mihomo's generic resource.Fetcher; the
	// rule provider's content type is unexported, so it is called by name.
	m := reflect.ValueOf(pv).MethodByName("SideUpdate")
	if !m.IsValid() {
		return errors.New("provider cannot load its file")
	}
	out := m.Call([]reflect.Value{reflect.ValueOf(buf)})
	if e, _ := out[len(out)-1].Interface().(error); e != nil {
		return fmt.Errorf("cached file does not parse: %w", e)
	}
	return nil
}

func counted(pv P.Provider) int {
	if pv == nil {
		return 0
	}
	if c, ok := pv.(interface{ Count() int }); ok {
		return c.Count()
	}
	return 0
}

func find(providers []P.Provider, name string) P.Provider {
	for _, pv := range providers {
		if pv.Name() == name {
			return pv
		}
	}
	return nil
}

// SelectInGroups selects mapping[group] in each select group of proxies.
func SelectInGroups(proxies map[string]C.Proxy, mapping map[string]string) {
	if len(mapping) == 0 {
		return
	}
	for name, proxy := range proxies {
		selected, ok := mapping[name]
		if !ok {
			continue
		}
		outbound, ok := proxy.(*adapter.Proxy)
		if !ok {
			continue
		}
		if selector, ok := outbound.ProxyAdapter.(outboundgroup.SelectAble); ok {
			selector.ForceSet(selected)
		}
	}
}

func groupOrder(raw *config.RawConfig) ([]string, map[string]string) {
	order := make([]string, 0, len(raw.ProxyGroup))
	expected := map[string]string{}
	for _, g := range raw.ProxyGroup {
		if name, ok := g["name"].(string); ok && name != "" {
			order = append(order, name)
			if status, ok := g["expected-status"]; ok {
				expected[name] = fmt.Sprint(status)
			}
		}
	}
	return order, expected
}
