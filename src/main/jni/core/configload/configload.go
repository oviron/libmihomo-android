// Package configload parses a mihomo profile and applies it only once it is
// complete: a refused profile leaves what runs exactly as it was, and a
// tunnel never routes through a config the user did not write.
package configload

import (
	"errors"
	"fmt"
	"os"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	"github.com/metacubex/mihomo/hub/executor"
	"github.com/metacubex/mihomo/log"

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

// ErrEmptyProfile refuses a profile with no proxies, no proxy providers
// and no rules: applied, it routes everything DIRECT.
var ErrEmptyProfile = errors.New("the profile has no proxies, proxy providers or rules")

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
	executor.ApplyConfig(profile.Config, true)
	SelectInGroups(profile.Config.Proxies, selected)
	return profile, nil
}

// Load reads and parses the profile at path. It returns either a complete
// profile or an error, never a fallback.
func Load(path string) (*Profile, error) {
	raw, err := ReadRaw(path)
	if err != nil {
		return nil, err
	}
	if len(raw.Proxy) == 0 && len(raw.ProxyProvider) == 0 && len(raw.Rule) == 0 {
		return nil, ErrEmptyProfile
	}
	// Snapshot the YAML group order before ParseRawConfig: it sorts
	// raw.ProxyGroup in place.
	order, expected := groupOrder(raw)
	geo := geoUse(raw)

	cfg, err := parse(raw)
	if err != nil {
		return nil, err
	}
	geo.GeodataMode = cfg.General.GeodataMode
	return &Profile{Config: cfg, GroupOrder: order, GroupExpected: expected, Geo: geo}, nil
}

// parse runs mihomo's ParseRawConfig without letting it reach the running
// tunnel. ParseRawConfig applies the candidate's general settings for its
// whole duration (temporaryUpdateGeneral, hub/executor/executor.go), which
// can be minutes while a geo database downloads; among them is the tunnel
// mode, so a candidate with mode: direct would route the live tunnel
// DIRECT meanwhile. The settings that only matter once applied are
// therefore parsed with the live values and set back to the candidate's
// afterwards. What parsing itself needs (geodata mode, loader, URLs, the
// user agent) stays the candidate's, under the geo writers' lock. ipv6 is
// the exception: parsing reads it again for DNS and tun (parseIPV6), so
// resolver.DisableIPv6 follows the candidate during the parse.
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

type vehicleOwner interface {
	Vehicle() P.Vehicle
}

// Prepare makes sure every provider has content before the config is
// published. mihomo publishes rules and proxies first and initializes
// providers afterwards, only logging a failure (executor.loadProvider), so
// a RULE-SET with no content matches nothing and its traffic falls through
// to later rules, and a group of an empty provider routes DIRECT. A
// provider whose file is on disk is left to that initialization; one with
// no file is fetched now (Update loads it and writes the file Initial then
// reads), and a failure refuses the config.
//
// Not covered: an HTTP provider fetched through a proxy of its own config
// (that proxy does not exist until the config is applied; it is left to
// mihomo), and a cached file that no longer parses (mihomo then fetches it
// and only logs a failure).
func Prepare(cfg *config.Config) error {
	var errs []error
	check := func(pv P.Provider) {
		owner, ok := pv.(vehicleOwner)
		if !ok {
			return
		}
		v := owner.Vehicle()
		switch v.Type() {
		case P.File:
			if _, err := os.Stat(v.Path()); err != nil {
				errs = append(errs, fmt.Errorf("provider %s: %w", pv.Name(), err))
			}
		case P.HTTP:
			if _, err := os.Stat(v.Path()); err == nil {
				return
			}
			if proxy := v.Proxy(); proxy != "" && proxy != "DIRECT" {
				log.Warnln("[Config] provider %s has no cached copy and is fetched through %s once applied", pv.Name(), proxy)
				return
			}
			if err := pv.Update(); err != nil {
				errs = append(errs, fmt.Errorf("provider %s: %w", pv.Name(), err))
			}
		}
	}
	for _, pv := range cfg.Providers {
		if pv.VehicleType() != P.Compatible {
			check(pv)
		}
	}
	for _, pv := range cfg.RuleProviders {
		check(pv)
	}
	return errors.Join(errs...)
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
