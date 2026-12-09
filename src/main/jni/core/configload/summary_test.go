package configload

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

const summaryProfile = `
mode: global
dns: {enable: true, nameserver: [1.1.1.1]}
tun: {enable: true, include-package: [org.example.app], exclude-package: [org.example.other]}
proxies:
  - {name: one, type: ss, server: proxy.example.invalid, port: 8388, cipher: aes-128-gcm, password: secret-not-in-summary}
  - {name: two, type: socks5, server: proxy.example.invalid, port: 1080}
proxy-providers:
  zsub: {type: file, path: ./z.yaml}
  asub: {type: file, path: ./a.yaml}
proxy-groups:
  - {name: Main, type: select, proxies: [one, two, DIRECT], use: [asub]}
rules:
  - DOMAIN,example.invalid,Main
  - MATCH,DIRECT
`

func TestSummarize(t *testing.T) {
	raw, err := ReadRaw(writeProfile(t, t.TempDir(), summaryProfile))
	if err != nil {
		t.Fatal(err)
	}
	s := Summarize(raw)
	if s.Mode != "global" || !s.DNS.Enable || !s.Tun.Enable || s.RuleCount != 2 {
		t.Fatalf("unexpected summary: %+v", s)
	}
	if !slices.Equal(s.Tun.IncludePackage, []string{"org.example.app"}) ||
		!slices.Equal(s.Tun.ExcludePackage, []string{"org.example.other"}) {
		t.Fatalf("tun packages: %+v", s.Tun)
	}
	if len(s.Proxies) != 2 || s.Proxies[0] != (SummaryProxy{"one", "ss"}) {
		t.Fatalf("proxies: %+v", s.Proxies)
	}
	if g := s.ProxyGroups; len(g) != 1 || g[0].Name != "Main" ||
		!slices.Equal(g[0].Proxies, []string{"one", "two", "DIRECT"}) || !slices.Equal(g[0].Use, []string{"asub"}) {
		t.Fatalf("groups: %+v", s.ProxyGroups)
	}
	if !slices.Equal(s.ProxyProviders, []string{"asub", "zsub"}) {
		t.Fatalf("providers: %v", s.ProxyProviders)
	}
	out, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"secret-not-in-summary", "proxy.example.invalid"} {
		if strings.Contains(string(out), leak) {
			t.Fatalf("summary carries %q: %s", leak, out)
		}
	}
}
