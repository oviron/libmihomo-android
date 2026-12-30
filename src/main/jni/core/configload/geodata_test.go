package configload

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/metacubex/mihomo/component/geodata"
	"github.com/metacubex/mihomo/component/geodata/router"
	"google.golang.org/protobuf/proto"
)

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
	if _, err := Apply(writeProfile(t, dir, goodProfile), nil, true); err != nil {
		t.Fatal(err)
	}
	if geodata.GeodataMode() {
		t.Fatal("the live config is in geodata mode")
	}
	cand := "mode: rule\ngeodata-mode: true\ngeox-url:\n  geoip: %s\nproxies:\n  - {name: p, type: socks5, server: proxy.example.invalid, port: 1}\nrules:\n  - GEOIP,CN,DIRECT\n  - MATCH,DIRECT\n"

	_, err := Apply(writeProfile(t, dir, strings.Replace(cand, "%s", "http://127.0.0.1:1/geoip.dat", 1)), nil, true)
	if err == nil || !strings.Contains(err.Error(), "geodata-mode") {
		t.Fatalf("Apply = %v; want a refusal before the parse", err)
	}
	if geodata.GeodataMode() {
		t.Fatal("a refused switch left the live tunnel in geodata mode")
	}

	dat := geoipDat(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(dat) }))
	defer srv.Close()
	if _, err := Apply(writeProfile(t, dir, strings.Replace(cand, "%s", srv.URL+"/geoip.dat", 1)), nil, true); err != nil {
		t.Fatalf("Apply with its database reachable: %v", err)
	}
	if !geodata.GeodataMode() {
		t.Fatal("the accepted candidate does not run in geodata mode")
	}
	// An unset geodata-mode keeps the live one (mihomo's DefaultRawConfig
	// reads the global), so switching back names it, and brings the MMDB
	// MMDB mode needs.
	switchBack(t, dir)
}

// A switch from .dat to MMDB mode needs the MMDB only when the candidate
// looks countries up; otherwise it is parsed as upstream does, with no
// download and no refusal.
func TestSwitchToMMDBMode(t *testing.T) {
	dir := home(t)
	toDat := func() {
		t.Helper()
		dat := geoipDat(t)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(dat) }))
		defer srv.Close()
		live := "mode: rule\ngeodata-mode: true\ngeox-url:\n  geoip: " + srv.URL + "/geoip.dat\nproxies:\n  - {name: p, type: socks5, server: proxy.example.invalid, port: 1}\nrules:\n  - GEOIP,CN,DIRECT\n  - MATCH,DIRECT\n"
		if _, err := Apply(writeProfile(t, dir, live), nil, true); err != nil || !geodata.GeodataMode() {
			t.Fatalf("live .dat config: %v, geodata mode %v", err, geodata.GeodataMode())
		}
	}
	defer switchBack(t, dir)
	mmdbPath := filepath.Join(dir, "geoip.metadb")

	toDat()
	noGeoIP := "mode: rule\ngeodata-mode: false\ngeox-url:\n  mmdb: http://127.0.0.1:1/country.mmdb\nproxies:\n  - {name: p, type: socks5, server: proxy.example.invalid, port: 1}\nrules:\n  - MATCH,DIRECT\n"
	if _, err := Apply(writeProfile(t, dir, noGeoIP), nil, true); err != nil {
		t.Fatalf("a switch without country lookups was refused: %v", err)
	}
	if _, err := os.Stat(mmdbPath); err == nil {
		t.Fatal("a switch without country lookups downloaded an MMDB")
	}

	toDat()
	withGeoIP := "mode: rule\ngeodata-mode: false\ngeox-url:\n  mmdb: %s\nproxies:\n  - {name: p, type: socks5, server: proxy.example.invalid, port: 1}\nrules:\n  - GEOIP,CN,DIRECT\n  - MATCH,DIRECT\n"
	_, err := Apply(writeProfile(t, dir, strings.Replace(withGeoIP, "%s", "http://127.0.0.1:1/country.mmdb", 1)), nil, true)
	if err == nil || !strings.Contains(err.Error(), "geodata-mode") {
		t.Fatalf("Apply = %v; want a refusal before the parse", err)
	}
	if !geodata.GeodataMode() {
		t.Fatal("the refused candidate switched the live tunnel to MMDB mode")
	}
	mmdb := countryMMDB()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(mmdb) }))
	defer srv.Close()
	if _, err := Apply(writeProfile(t, dir, strings.Replace(withGeoIP, "%s", srv.URL+"/country.mmdb", 1)), nil, true); err != nil {
		t.Fatalf("Apply with an MMDB reachable: %v", err)
	}
	if _, err := os.Stat(mmdbPath); err != nil {
		t.Fatalf("the MMDB was not put in place: %v", err)
	}
}

// switchBack returns the live tunnel to goodProfile in MMDB mode.
func switchBack(t *testing.T, dir string) {
	t.Helper()
	mmdb := countryMMDB()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(mmdb) }))
	defer srv.Close()
	if _, err := Apply(writeProfile(t, dir, "geodata-mode: false\ngeox-url:\n  mmdb: "+srv.URL+"/country.mmdb\n"+goodProfile), nil, true); err != nil || geodata.GeodataMode() {
		t.Fatalf("switching back: %v, geodata mode %v", err, geodata.GeodataMode())
	}
}
