package configload

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/geodata"
	"github.com/metacubex/mihomo/component/geodata/router"
	"github.com/metacubex/mihomo/tunnel"
	"google.golang.org/protobuf/proto"
)

const providerProfile = `
mode: rule
proxy-providers:
  sub: {type: http, url: "%URL%", path: ./sub.yaml, interval: 3600%PAYLOAD%}
proxy-groups:
  - {name: G, type: select, use: [sub]}
rules:
  - MATCH,G
`

const cachedSub = "proxies:\n  - {name: cached, type: socks5, server: proxy.example.invalid, port: 1080}\n"

func providerProfileFor(url, payload string) string {
	return strings.NewReplacer("%URL%", url, "%PAYLOAD%", payload).Replace(providerProfile)
}

func TestPrepareProviders(t *testing.T) {
	const offline = "http://127.0.0.1:1/sub.yaml"
	t.Run("valid cache, offline", func(t *testing.T) {
		dir := home(t)
		if err := os.WriteFile(filepath.Join(dir, "sub.yaml"), []byte(cachedSub), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Apply(writeProfile(t, dir, providerProfileFor(offline, "")), nil); err != nil {
			t.Fatalf("a provider with a valid cache was refused offline: %v", err)
		}
		if p := tunnel.Providers()["sub"]; p == nil || p.Count() != 1 {
			t.Fatal("the cached provider has no proxies")
		}
	})
	t.Run("broken cache, offline", func(t *testing.T) {
		dir := home(t)
		if _, err := Apply(writeProfile(t, dir, goodProfile), nil); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "sub.yaml"), []byte("proxies: [not a proxy"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Apply(writeProfile(t, dir, providerProfileFor(offline, "")), nil); err == nil {
			t.Fatal("a provider with a broken cache and no network was accepted")
		}
	})
	t.Run("payload fallback, offline", func(t *testing.T) {
		dir := home(t)
		payload := ", payload: [{name: fallback, type: socks5, server: proxy.example.invalid, port: 1}]"
		if _, err := Apply(writeProfile(t, dir, providerProfileFor(offline, payload)), nil); err != nil {
			t.Fatalf("a provider with a payload fallback was refused offline: %v", err)
		}
	})
	t.Run("fetched within the budget, or refused", func(t *testing.T) {
		dir := home(t)
		if _, err := Apply(writeProfile(t, dir, goodProfile), nil); err != nil {
			t.Fatal(err)
		}
		release := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			<-release
			_, _ = w.Write([]byte(cachedSub))
		}))
		defer srv.Close()
		defer close(release)
		old := prepareBudget
		prepareBudget = 300 * time.Millisecond
		defer func() { prepareBudget = old }()
		start := time.Now()
		_, err := Apply(writeProfile(t, dir, providerProfileFor(srv.URL+"/sub.yaml", "")), nil)
		if err == nil || !strings.Contains(err.Error(), "not fetched within") {
			t.Fatalf("Apply = %v; want a budget refusal", err)
		}
		if took := time.Since(start); took > 5*time.Second {
			t.Fatalf("the budget did not bound the wait: %v", took)
		}
	})
}

func geoipDat(t *testing.T) []byte {
	t.Helper()
	data, err := proto.Marshal(&router.GeoIPList{Entry: []*router.GeoIP{{
		CountryCode: "CN",
		Cidr:        []*router.CIDR{{Ip: []byte{1, 0, 1, 0}, Prefix: 24}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// A candidate that switches the geodata mode and uses GEOIP gets its
// mode's database before the parse can switch the live mode; without it,
// it is refused before anything changes.
func TestGeodataModeSwitch(t *testing.T) {
	dir := home(t)
	if _, err := Apply(writeProfile(t, dir, goodProfile), nil); err != nil {
		t.Fatal(err)
	}
	if geodata.GeodataMode() {
		t.Fatal("the live config is in geodata mode")
	}
	cand := "mode: rule\ngeodata-mode: true\ngeox-url:\n  geoip: %s\nproxies:\n  - {name: p, type: socks5, server: proxy.example.invalid, port: 1}\nrules:\n  - GEOIP,CN,DIRECT\n  - MATCH,p\n"

	_, err := Apply(writeProfile(t, dir, strings.Replace(cand, "%s", "http://127.0.0.1:1/geoip.dat", 1)), nil)
	if err == nil || !strings.Contains(err.Error(), "geodata-mode") {
		t.Fatalf("Apply = %v; want a refusal before the parse", err)
	}
	if geodata.GeodataMode() {
		t.Fatal("a refused switch left the live tunnel in geodata mode")
	}

	dat := geoipDat(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(dat) }))
	defer srv.Close()
	if _, err := Apply(writeProfile(t, dir, strings.Replace(cand, "%s", srv.URL+"/geoip.dat", 1)), nil); err != nil {
		t.Fatalf("Apply with its database reachable: %v", err)
	}
	if !geodata.GeodataMode() {
		t.Fatal("the accepted candidate does not run in geodata mode")
	}
	// An unset geodata-mode keeps the live one (mihomo's DefaultRawConfig
	// reads the global), so switching back names it.
	if _, err := Apply(writeProfile(t, dir, "geodata-mode: false\n"+goodProfile), nil); err != nil || geodata.GeodataMode() {
		t.Fatalf("switching back: %v, geodata mode %v", err, geodata.GeodataMode())
	}
}

// A candidate that switches the geodata mode without GEOIP rules is parsed
// in the live mode, so live GEOIP rules never read a database that may
// not exist.
func TestGeodataModePinnedWithoutGEOIP(t *testing.T) {
	dir := home(t)
	if _, err := Apply(writeProfile(t, dir, goodProfile), nil); err != nil {
		t.Fatal(err)
	}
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
		_, err := Apply(writeProfile(t, dir, "geodata-mode: true\ngeox-url:\n  geosite: "+srv.URL+"/geosite.dat\nproxies:\n  - {name: p, type: socks5, server: proxy.example.invalid, port: 1}\nrules:\n  - GEOSITE,google,p\n  - MATCH,p\n"), nil)
		done <- err
	}()
	select {
	case <-asked:
	case <-time.After(10 * time.Second):
		t.Fatal("the parse never asked for GeoSite")
	}
	if geodata.GeodataMode() {
		t.Error("during the parse the live tunnel is in geodata mode")
	}
	close(answer)
	if err := <-done; err == nil {
		t.Fatal("Apply succeeded without GeoSite")
	}
}
