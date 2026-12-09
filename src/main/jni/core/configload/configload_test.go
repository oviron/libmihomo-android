package configload

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/metacubex/mihomo/component/geodata"
	C "github.com/metacubex/mihomo/constant"
)

const goodProfile = `
mode: rule
proxies:
  - {name: example, type: socks5, server: proxy.example.invalid, port: 1080}
proxy-groups:
  - {name: Zeta, type: select, proxies: [example, DIRECT]}
  - {name: Alpha, type: url-test, proxies: [example], url: "http://probe.example.invalid", expected-status: 204}
rules:
  - MATCH,Zeta
`

func writeProfile(t *testing.T, dir, body string) string {
	t.Helper()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadKeepsYAMLGroupOrder(t *testing.T) {
	dir := t.TempDir()
	C.SetHomeDir(dir)
	profile, err := Load(writeProfile(t, dir, goodProfile))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if profile.Config == nil || len(profile.Config.Rules) != 1 {
		t.Fatalf("config not parsed: %+v", profile.Config)
	}
	if got := profile.GroupOrder; len(got) != 2 || got[0] != "Zeta" || got[1] != "Alpha" {
		t.Fatalf("group order = %v, want [Zeta Alpha]", got)
	}
	if got := profile.GroupExpected["Alpha"]; got != "204" {
		t.Fatalf("expected-status = %q, want 204", got)
	}
}

// A profile that fails to parse must come back as an error with nothing to
// apply, so the caller keeps the config that runs instead of a default one.
func TestLoadFailureReturnsNothingToApply(t *testing.T) {
	cases := map[string]string{
		"rule to an unknown proxy": "mode: rule\nrules:\n  - MATCH,missing-proxy\n",
		"broken yaml":              "mode: [rule\n",
		// The motivating case: a GEOIP rule with no MMDB on disk and no way
		// to download one.
		"geo database unavailable": "mode: rule\ngeox-url:\n  mmdb: http://127.0.0.1:1/country.mmdb\nrules:\n  - GEOIP,CN,DIRECT\n  - MATCH,DIRECT\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			C.SetHomeDir(dir)
			live, err := Load(writeProfile(t, dir, goodProfile))
			if err != nil {
				t.Fatalf("Load good: %v", err)
			}
			mmdbURL, mode := geodata.MmdbUrl(), geodata.GeodataMode()

			profile, err := Load(writeProfile(t, dir, body))
			if err == nil {
				t.Fatal("Load succeeded, want an error")
			}
			t.Logf("refused: %v", err)
			if profile != nil {
				t.Fatalf("Load returned a profile with its error: %+v", profile)
			}
			// ParseRawConfig applies geox-url and the geodata mode only while
			// it parses; a failure must leave them as they were.
			if geodata.MmdbUrl() != mmdbURL || geodata.GeodataMode() != mode {
				t.Fatalf("geodata settings changed: url %q→%q, mode %v→%v",
					mmdbURL, geodata.MmdbUrl(), mode, geodata.GeodataMode())
			}
			if live.Config == nil || len(live.Config.Rules) != 1 {
				t.Fatal("the previously loaded profile changed")
			}
		})
	}
}

func TestLoadMissingFile(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "config.yaml")); err == nil {
		t.Fatal("Load of a missing file succeeded")
	}
}
