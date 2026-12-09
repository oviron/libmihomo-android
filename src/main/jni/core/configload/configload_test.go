package configload

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/geodata"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
)

// The live tunnel these tests apply to is mihomo's process-wide one, so
// they run in order and never in parallel; TestColdStartAppliesNothing
// must stay first in this file.

const goodProfile = `
mode: rule
proxies:
  - {name: example, type: socks5, server: proxy.example.invalid, port: 1080}
  - {name: other, type: socks5, server: proxy.example.invalid, port: 1081}
proxy-groups:
  - {name: Zeta, type: select, proxies: [example, other, DIRECT]}
  - {name: Alpha, type: url-test, proxies: [example], url: "http://probe.example.invalid", expected-status: 204}
rules:
  - DOMAIN,keep.example.invalid,Zeta
  - MATCH,DIRECT
`

// mihomo fetches geo databases and providers through its own tunnel, so
// the running rules route those test downloads: MATCH,DIRECT lets them
// reach the local test server.

func writeProfile(t *testing.T, dir, body string) string {
	t.Helper()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func home(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	C.SetHomeDir(dir)
	return dir
}

// liveRules is what the running tunnel routes by.
func liveRules() []string {
	var out []string
	for _, r := range tunnel.Rules() {
		out = append(out, r.RuleType().String()+","+r.Payload()+","+r.Adapter())
	}
	return out
}

func sameRules(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestColdStartAppliesNothing(t *testing.T) {
	dir := home(t)
	before := liveRules()
	if len(before) != 0 {
		t.Skipf("the tunnel already has rules: %v", before)
	}
	if _, err := Apply(writeProfile(t, dir, "mode: rule\nrules:\n  - MATCH,missing-proxy\n"), nil); err == nil {
		t.Fatal("Apply of a broken profile succeeded")
	}
	if got := liveRules(); len(got) != 0 {
		t.Fatalf("a refused cold start left rules running: %v", got)
	}
	if _, ok := tunnel.Proxies()["Zeta"]; ok {
		t.Fatal("a refused cold start published proxies")
	}
}

func TestApplyKeepsYAMLGroupOrderAndSelects(t *testing.T) {
	dir := home(t)
	profile, err := Apply(writeProfile(t, dir, goodProfile), map[string]string{"Zeta": "other"})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if got := profile.GroupOrder; len(got) != 2 || got[0] != "Zeta" || got[1] != "Alpha" {
		t.Fatalf("group order = %v, want [Zeta Alpha]", got)
	}
	if got := profile.GroupExpected["Alpha"]; got != "204" {
		t.Fatalf("expected-status = %q, want 204", got)
	}
	if got := len(liveRules()); got != 2 {
		t.Fatalf("live rules = %d, want 2", got)
	}
	group := tunnel.Proxies()["Zeta"].Adapter().(interface{ Now() string })
	if got := group.Now(); got != "other" {
		t.Fatalf("Zeta selects %q, want other", got)
	}
}

// A profile that fails must leave the running tunnel exactly as it was.
func TestApplyFailureKeepsTheRunningConfig(t *testing.T) {
	cases := map[string]string{
		"rule to an unknown proxy": "mode: direct\nrules:\n  - MATCH,missing-proxy\n",
		"broken yaml":              "mode: [rule\n",
		"empty profile":            "log-level: info\n",
		// The motivating case: a GEOIP rule with no MMDB on disk and no way
		// to download one.
		"geo database unavailable": "mode: direct\ngeox-url:\n  mmdb: http://127.0.0.1:1/country.mmdb\nproxies:\n  - {name: p, type: socks5, server: proxy.example.invalid, port: 1}\nrules:\n  - GEOIP,CN,DIRECT\n  - MATCH,p\n",
		"proxy provider unreachable": `
mode: direct
proxy-providers:
  sub: {type: http, url: "http://127.0.0.1:1/sub.yaml", interval: 3600}
proxy-groups:
  - {name: G, type: select, use: [sub]}
rules:
  - MATCH,G
`,
		"rule provider unreachable": `
mode: direct
proxies:
  - {name: p, type: socks5, server: proxy.example.invalid, port: 1}
rule-providers:
  ads: {type: http, behavior: domain, url: "http://127.0.0.1:1/ads.yaml", interval: 3600}
rules:
  - RULE-SET,ads,REJECT
  - MATCH,p
`,
		"file provider missing": `
mode: direct
proxy-providers:
  local: {type: file, path: ./missing.yaml}
proxy-groups:
  - {name: G, type: select, use: [local]}
rules:
  - MATCH,G
`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			dir := home(t)
			if _, err := Apply(writeProfile(t, dir, goodProfile), nil); err != nil {
				t.Fatalf("Apply good: %v", err)
			}
			rules, mode, mmdbURL := liveRules(), tunnel.Mode(), geodata.MmdbUrl()

			profile, err := Apply(writeProfile(t, dir, body), nil)
			if err == nil {
				t.Fatal("Apply succeeded, want an error")
			}
			t.Logf("refused: %v", err)
			if profile != nil {
				t.Fatalf("Apply returned a profile with its error: %+v", profile)
			}
			if got := liveRules(); !sameRules(got, rules) {
				t.Fatalf("live rules changed: %v → %v", rules, got)
			}
			if tunnel.Mode() != mode || geodata.MmdbUrl() != mmdbURL {
				t.Fatalf("live settings changed: mode %v→%v, mmdb url %q→%q", mode, tunnel.Mode(), mmdbURL, geodata.MmdbUrl())
			}
		})
	}
}

func TestApplyEmptyProfile(t *testing.T) {
	for _, body := range []string{"", "log-level: info\n"} {
		if _, err := Apply(writeProfile(t, home(t), body), nil); !errors.Is(err, ErrEmptyProfile) {
			t.Errorf("Apply(%q) = %v, want ErrEmptyProfile", body, err)
		}
	}
	// A profile that names its mode, or brings only rule providers (for
	// DNS policy), means it.
	for _, body := range []string{"mode: direct\n", "mode: global\n",
		"rule-providers:\n  r: {type: inline, behavior: domain, payload: [example.invalid]}\n"} {
		if _, err := Apply(writeProfile(t, home(t), body), nil); err != nil {
			t.Errorf("Apply(%q) = %v, want it accepted", body, err)
		}
	}
}

// mihomo applies a candidate's general settings for the whole parse,
// which waits here on a geo download: the running tunnel must keep its
// own mode and rules meanwhile.
func TestParseDoesNotReachTheRunningTunnel(t *testing.T) {
	dir := home(t)
	if _, err := Apply(writeProfile(t, dir, goodProfile), nil); err != nil {
		t.Fatalf("Apply good: %v", err)
	}
	rules, mode := liveRules(), tunnel.Mode()

	asked := make(chan struct{})
	answer := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(asked)
		<-answer
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	done := make(chan error, 1)
	go func() {
		_, err := Apply(writeProfile(t, dir, "mode: direct\ngeox-url:\n  mmdb: "+srv.URL+"/country.mmdb\nproxies:\n  - {name: p, type: socks5, server: proxy.example.invalid, port: 1}\nrules:\n  - GEOIP,CN,DIRECT\n  - MATCH,p\n"), nil)
		done <- err
	}()
	select {
	case <-asked:
	case <-time.After(10 * time.Second):
		t.Fatal("the parse never asked for the geo database")
	}
	if tunnel.Mode() != mode {
		t.Errorf("during the parse the running tunnel's mode is %v, want %v", tunnel.Mode(), mode)
	}
	if got := liveRules(); !sameRules(got, rules) {
		t.Errorf("during the parse the running rules are %v", got)
	}
	close(answer)
	if err := <-done; err == nil {
		t.Fatal("Apply succeeded without its geo database")
	}
	if tunnel.Mode() != mode || !sameRules(liveRules(), rules) {
		t.Fatal("the refused profile changed the running tunnel")
	}
}

// The candidate's own mode is what it runs with once accepted.
func TestApplyKeepsTheCandidatesMode(t *testing.T) {
	dir := home(t)
	if _, err := Apply(writeProfile(t, dir, goodProfile), nil); err != nil {
		t.Fatal(err)
	}
	profile, err := Apply(writeProfile(t, dir, "mode: global\nproxies:\n  - {name: p, type: socks5, server: proxy.example.invalid, port: 1}\nrules:\n  - MATCH,p\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if profile.Config.General.Mode != tunnel.Global || tunnel.Mode() != tunnel.Global {
		t.Fatalf("mode = %v / live %v, want global", profile.Config.General.Mode, tunnel.Mode())
	}
}

func TestLoadMissingFile(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "config.yaml")); err == nil {
		t.Fatal("Load of a missing file succeeded")
	}
}
