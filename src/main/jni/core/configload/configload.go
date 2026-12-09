// Package configload parses a mihomo profile and applies it only once it
// parsed: a refused profile leaves what runs exactly as it was, and a
// tunnel never routes through a config the user did not write.
package configload

import (
	"errors"
	"fmt"
	"os"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/common/yaml"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub/executor"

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

// Apply loads the profile at path, selects selected in its groups and only
// then hands it to mihomo. On any error nothing that runs has changed.
// Callers serialize Apply with every other change of the running config.
//
// Providers are initialized by mihomo after the config is published, as
// upstream does: one that fails to load is logged and stays empty.
func Apply(path string, selected map[string]string) (*Profile, error) {
	profile, err := Load(path)
	if err != nil {
		return nil, err
	}
	// Selections are set on the groups before they route anything, and
	// again after mihomo restores its cached ones, so the caller's win.
	SelectInGroups(profile.Config.Proxies, selected)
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
	cfg, err := parse(raw)
	if err != nil {
		return nil, err
	}
	return &Profile{Config: cfg, GroupOrder: order, GroupExpected: expected, Geo: geo}, nil
}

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

// ensureGeo downloads and validates, before parsing, the country database
// of the candidate's geodata mode when the candidate switches the mode.
// ParseRawConfig applies the candidate's geodata mode to the running
// tunnel for its whole duration (temporaryUpdateGeneral), and live GEOIP
// rules read the database of the current mode at every match: switched to
// MMDB with no valid MMDB on disk, a match ends the process
// (mmdb.IPInstance calls log.Fatalln). The database is needed when the
// candidate's own rules read it, or when it is the MMDB (live rules may).
// A failure refuses the profile before anything changed. With the mode
// unchanged, the parse checks its databases itself, as upstream.
func ensureGeo(raw *config.RawConfig, geo geodb.Use) error {
	if raw.GeodataMode == executor.GetGeneral().GeodataMode {
		return nil
	}
	if !geo.Countries && raw.GeodataMode {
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

// parse runs mihomo's ParseRawConfig, holding the geo writers' lock (the
// parser may download a geo database itself), without letting the
// candidate's tunnel mode reach the running tunnel. ParseRawConfig applies
// the candidate's general settings for its whole duration
// (temporaryUpdateGeneral, hub/executor/executor.go), which can be minutes
// while a geo database downloads; a candidate with mode: direct would
// route the live tunnel DIRECT meanwhile. The settings with a live effect
// that parsing only copies are therefore parsed with the live values and
// set back to the candidate's afterwards. The rest (geodata settings, geo
// URLs, user agent, ETag, ipv6) follows the candidate during the parse, as
// upstream; ensureGeo covers the geodata mode.
func parse(raw *config.RawConfig) (*config.Config, error) {
	want := pinLive(raw)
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
}

func pinLive(raw *config.RawConfig) applyOnly {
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
