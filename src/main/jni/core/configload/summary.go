package configload

import (
	"fmt"
	"slices"

	"github.com/metacubex/mihomo/config"
)

// Summary is the part of a profile a front end reads to describe it: its
// mode, whether it brings DNS, which apps its tun block selects, and the
// names of its proxies, groups and providers. Keys and shapes are those of
// the full raw config, so code reading one reads the other, and the reply
// stays small however many proxies a subscription carries.
type Summary struct {
	Mode           string         `json:"mode"`
	DNS            SummaryDNS     `json:"dns"`
	Tun            SummaryTun     `json:"tun"`
	Proxies        []SummaryProxy `json:"proxies"`
	ProxyGroups    []SummaryGroup `json:"proxy-groups"`
	ProxyProviders []string       `json:"proxy-providers"`
	RuleCount      int            `json:"rule-count"`
}

type SummaryDNS struct {
	Enable bool `json:"enable"`
}

type SummaryTun struct {
	Enable         bool     `json:"enable"`
	IncludePackage []string `json:"include-package,omitempty"`
	ExcludePackage []string `json:"exclude-package,omitempty"`
}

type SummaryProxy struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type SummaryGroup struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Proxies []string `json:"proxies,omitempty"`
	Use     []string `json:"use,omitempty"`
}

// Summarize takes the Summary out of a raw config.
func Summarize(raw *config.RawConfig) Summary {
	s := Summary{
		Mode:           raw.Mode.String(),
		DNS:            SummaryDNS{Enable: raw.DNS.Enable},
		Tun:            SummaryTun{Enable: raw.Tun.Enable, IncludePackage: raw.Tun.IncludePackage, ExcludePackage: raw.Tun.ExcludePackage},
		Proxies:        make([]SummaryProxy, 0, len(raw.Proxy)),
		ProxyGroups:    make([]SummaryGroup, 0, len(raw.ProxyGroup)),
		ProxyProviders: make([]string, 0, len(raw.ProxyProvider)),
		RuleCount:      len(raw.Rule),
	}
	for _, p := range raw.Proxy {
		s.Proxies = append(s.Proxies, SummaryProxy{Name: str(p["name"]), Type: str(p["type"])})
	}
	for _, g := range raw.ProxyGroup {
		s.ProxyGroups = append(s.ProxyGroups, SummaryGroup{
			Name:    str(g["name"]),
			Type:    str(g["type"]),
			Proxies: strs(g["proxies"]),
			Use:     strs(g["use"]),
		})
	}
	for name := range raw.ProxyProvider {
		s.ProxyProviders = append(s.ProxyProviders, name)
	}
	slices.Sort(s.ProxyProviders)
	return s
}

func str(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

func strs(v any) []string {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		out = append(out, str(item))
	}
	return out
}
