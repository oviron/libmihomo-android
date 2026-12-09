// Package configload parses a mihomo profile without touching what runs.
package configload

import (
	"fmt"
	"os"

	"github.com/metacubex/mihomo/config"
	// ParseRawConfig's temporaryUpdateGeneral is a linkname body that lives
	// in executor; without the import the package does not link on its own.
	_ "github.com/metacubex/mihomo/hub/executor"
)

// Profile is a parsed config ready to apply, with the YAML order of its
// proxy groups, which parsing loses.
type Profile struct {
	Config        *config.Config
	GroupOrder    []string
	GroupExpected map[string]string
}

// Load reads and parses the profile at path. It returns either a complete
// profile or an error, never a fallback: a caller that keeps what runs on
// error never routes traffic through a config the user did not write.
// mihomo applies some general settings (geox-url, geodata mode and loader)
// only while parsing and rolls them back, so a failed Load changes nothing.
func Load(path string) (*Profile, error) {
	buf, err := os.ReadFile(path) // #nosec G304 -- path supplied by consumer, runs in app sandbox
	if err != nil {
		return nil, err
	}
	raw, err := config.UnmarshalRawConfig(buf)
	if err != nil {
		return nil, err
	}
	// Snapshot the YAML group order before ParseRawConfig: it sorts
	// raw.ProxyGroup in place.
	order, expected := groupOrder(raw)
	cfg, err := config.ParseRawConfig(raw)
	if err != nil {
		return nil, err
	}
	return &Profile{Config: cfg, GroupOrder: order, GroupExpected: expected}, nil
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
