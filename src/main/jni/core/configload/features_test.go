package configload

import (
	"strings"
	"testing"
)

func TestUnsupportedFakeTCP(t *testing.T) {
	raw, err := ReadRaw(writeProfile(t, t.TempDir(), `
proxies:
  - {name: fast, type: hysteria, server: proxy.example.invalid, port: 443, protocol: faketcp, auth-str: x, up: 10, down: 10}
  - {name: ok, type: hysteria, server: proxy.example.invalid, port: 443, protocol: udp, auth-str: x, up: 10, down: 10}
rules:
  - MATCH,ok
`))
	if err != nil {
		t.Fatal(err)
	}
	err = unsupported(raw, true)
	if err == nil || !strings.Contains(err.Error(), `"fast"`) {
		t.Fatalf("unsupported = %v; want an error naming fast", err)
	}
	if err := unsupported(raw, false); err != nil {
		t.Fatalf("a build with faketcp refused it: %v", err)
	}
	raw.Proxy = raw.Proxy[1:]
	if err := unsupported(raw, true); err != nil {
		t.Fatalf("udp Hysteria refused: %v", err)
	}

	// obfs-protocol overrides protocol, as in mihomo's NewHysteria.
	for _, c := range []struct {
		protocol, obfs string
		refused        bool
	}{
		{"faketcp", "udp", false},
		{"udp", "faketcp", true},
		{"", "faketcp", true},
	} {
		p := map[string]any{"name": "h", "type": "hysteria", "protocol": c.protocol}
		if c.obfs != "" {
			p["obfs-protocol"] = c.obfs
		}
		raw.Proxy = []map[string]any{p}
		if err := unsupported(raw, true); (err != nil) != c.refused {
			t.Errorf("protocol %q obfs-protocol %q: %v, want refused=%v", c.protocol, c.obfs, err, c.refused)
		}
	}
}
