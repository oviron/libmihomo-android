package geodb

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/component/geodata"
	"github.com/metacubex/mihomo/component/geodata/router"
	"github.com/metacubex/mihomo/component/profile/cachefile"
	"github.com/metacubex/mihomo/component/resource"
	C "github.com/metacubex/mihomo/constant"
	"google.golang.org/protobuf/proto"
)

func useHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	C.SetHomeDir(dir)
	reloadCountry()
	t.Cleanup(reloadCountry)
	return dir
}

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// Each of these used to reach mmdb.IPInstance, whose log.Fatalln ends the
// process (and with it the VPN); a returned error is the fix.
func TestCountryCodeWithoutUsableMMDB(t *testing.T) {
	t.Run("missing", func(t *testing.T) {
		useHome(t)
		if _, err := CountryCode("192.0.2.1"); err == nil {
			t.Fatal("lookup without an MMDB succeeded")
		}
	})
	t.Run("corrupt", func(t *testing.T) {
		useHome(t)
		write(t, C.Path.MMDB(), []byte("not a maxmind database"))
		if _, err := CountryCode("192.0.2.1"); err == nil {
			t.Fatal("lookup in a corrupt MMDB succeeded")
		}
	})
	t.Run("records that are not a country layout", func(t *testing.T) {
		useHome(t)
		write(t, C.Path.MMDB(), testMMDB("GeoLite2-ASN", encString("x"), encString("y")))
		if _, err := CountryCode("8.8.8.8"); err == nil {
			t.Fatal("lookup in a database of string records succeeded")
		}
	})
	t.Run("a custom type name with country records", func(t *testing.T) {
		useHome(t)
		rec := encMap(map[string][]byte{"country": encMap(map[string][]byte{"iso_code": encString("US")})})
		write(t, C.Path.MMDB(), testMMDB("CustomGeo", rec, rec))
		if code, err := CountryCode("8.8.8.8"); err != nil || code != "us" {
			t.Fatalf("CountryCode = %q, %v; want us", code, err)
		}
	})
	t.Run("malformed record", func(t *testing.T) {
		useHome(t)
		// Meta-geoip0 codes must be strings; mihomo's own reader panics here.
		write(t, C.Path.MMDB(), testMMDB("Meta-geoip0", []byte{0<<5 | 1, 4, 0xA1, 7}, encString("cn")))
		if _, err := CountryCode("8.8.8.8"); err == nil {
			t.Fatal("a malformed record was read as a code")
		}
	})
	t.Run("invalid ip", func(t *testing.T) {
		useHome(t)
		if _, err := CountryCode("not-an-ip"); err == nil {
			t.Fatal("lookup of an invalid IP succeeded")
		}
	})
	t.Run("valid", func(t *testing.T) {
		useHome(t)
		write(t, C.Path.MMDB(), singDB("us"))
		if code, err := CountryCode("8.8.8.8"); err != nil || code != "us" {
			t.Fatalf("CountryCode = %q, %v; want us", code, err)
		}
	})
}

func TestValidate(t *testing.T) {
	for _, kind := range []Kind{MMDB, ASN, GeoIP, GeoSite} {
		if err := Validate(kind, nil, Use{}); err == nil {
			t.Errorf("%s: empty file accepted", kind)
		}
		if err := Validate(kind, []byte("\x00\x01garbage"), Use{}); err == nil {
			t.Errorf("%s: garbage accepted", kind)
		}
	}
	if err := Validate("NOPE", []byte("x"), Use{}); err == nil {
		t.Error("unknown kind accepted")
	}
	asn := testMMDB("GeoLite2-ASN", encMap(map[string][]byte{
		"autonomous_system_number":       encUint(6, 15169),
		"autonomous_system_organization": encString("Example"),
	}), encMap(map[string][]byte{"autonomous_system_number": encUint(6, 13335)}))
	cases := []struct {
		name string
		kind Kind
		data []byte
		ok   bool
	}{
		{"country MMDB", MMDB, singDB("us"), true},
		// mihomo reads any other type name as MaxMind's layout; ASN records
		// are maps without a country, so they decode to no code, as upstream.
		{"ASN database as the country MMDB", MMDB, asn, true},
		{"custom type name, MaxMind records", MMDB, testMMDB("CustomGeo", encMap(map[string][]byte{"country": encMap(map[string][]byte{"iso_code": encString("US")})}), encMap(map[string][]byte{})), true},
		{"MaxMind layout with a malformed iso_code", MMDB, testMMDB("CustomGeo", encMap(map[string][]byte{"country": encMap(map[string][]byte{"iso_code": encUint(6, 1)})}), encMap(map[string][]byte{})), false},
		{"country database as ASN", ASN, singDB("us"), false},
		{"ASN database", ASN, asn, true},
		{"ASN database with foreign records", ASN, testMMDB("GeoLite2-ASN", encString("x"), encString("y")), false},
		// mihomo reads it, but LookupASN panics on any address it lacks.
		{"ipinfo ASN database", ASN, testMMDB("ipinfo generic_asn_free.mmdb", encMap(map[string][]byte{"asn": encString("AS1")}), encMap(map[string][]byte{"asn": encString("AS2")})), false},
		// No description, as the Meta-geoip0 database Flint ships.
		{"Meta-geoip0 without description", MMDB, testMMDB("Meta-geoip0", encString("us"), []byte{0<<5 | 2, 4, encString("cn")[0], 'c', 'n', encString("private")[0], 'p', 'r', 'i', 'v', 'a', 't', 'e'}), true},
		// A record deep in the tree, not only at the probed addresses.
		{"Meta-geoip0 with a malformed record", MMDB, testMMDB("Meta-geoip0", encString("us"), []byte{0<<5 | 1, 4, 0xA1, 7}), false},
	}
	for _, c := range cases {
		if err := Validate(c.kind, c.data, Use{}); (err == nil) != c.ok {
			t.Errorf("%s: Validate = %v, want ok=%v", c.name, err, c.ok)
		}
	}
}

func geosite(t *testing.T, lists ...string) []byte {
	t.Helper()
	var entries []*router.GeoSite
	for _, l := range lists {
		entries = append(entries, &router.GeoSite{
			CountryCode: l,
			Domain:      []*router.Domain{{Type: router.Domain_Full, Value: l + ".example"}},
		})
	}
	data, err := proto.Marshal(&router.GeoSiteList{Entry: entries})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestValidateGeoSiteNeedsTheListsInUse(t *testing.T) {
	use := Use{Sites: []string{"google", "category-ads-all"}}
	if err := Validate(GeoSite, geosite(t, "CN"), use); err == nil {
		t.Fatal("a GeoSite with only cn was accepted for a config using google")
	}
	if err := Validate(GeoSite, geosite(t, "cn", "GOOGLE", "category-ads-all"), use); err != nil {
		t.Fatalf("a complete GeoSite was refused: %v", err)
	}
	// cn is what mihomo's own check loads; it is required as before.
	if err := Validate(GeoSite, geosite(t, "google", "category-ads-all"), use); err == nil {
		t.Fatal("a GeoSite without cn was accepted")
	}
}

// serve answers every request with the body body() returns at that moment.
func serve(t *testing.T, status int, body func() []byte) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write(body())
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func setURL(t *testing.T, get func() string, set func(string), url string) {
	t.Helper()
	old := get()
	set(url)
	t.Cleanup(func() { set(old) })
}

func TestUpdateReplacesOnlyWithAValidDownload(t *testing.T) {
	useHome(t)
	path := C.Path.GeoSite()
	use := Use{Sites: []string{"google"}}
	current := geosite(t, "cn", "google")
	write(t, path, current)

	for name, srv := range map[string]struct {
		status int
		body   []byte
	}{
		"garbage":           {http.StatusOK, []byte("<html>captive portal</html>")},
		"empty":             {http.StatusOK, nil},
		"404":               {http.StatusNotFound, []byte("not found")},
		"lacks a used list": {http.StatusOK, geosite(t, "cn")},
	} {
		t.Run(name, func(t *testing.T) {
			setURL(t, geodata.GeoSiteUrl, geodata.SetGeoSiteUrl, serve(t, srv.status, func() []byte { return srv.body })+"/geosite.dat")
			if changed, err := Update(GeoSite, use); err == nil || changed {
				t.Fatalf("Update = %v, %v; want an error", changed, err)
			}
			if got, _ := os.ReadFile(path); !bytes.Equal(got, current) {
				t.Fatal("a failed update touched the database in place")
			}
		})
	}

	next := geosite(t, "cn", "google", "new")
	setURL(t, geodata.GeoSiteUrl, geodata.SetGeoSiteUrl, serve(t, http.StatusOK, func() []byte { return next })+"/geosite.dat")
	changed, err := Update(GeoSite, use)
	if err != nil || !changed {
		t.Fatalf("Update = %v, %v; want a replacement", changed, err)
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, next) {
		t.Fatal("the database was not replaced")
	}
	if changed, err := Update(GeoSite, use); err != nil || changed {
		t.Fatalf("second Update = %v, %v; want unchanged", changed, err)
	}
	leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".*.tmp"))
	if len(leftovers) != 0 {
		t.Fatalf("temporary files left behind: %v", leftovers)
	}
}

// A damaged MMDB in place is replaced: mihomo's own updater opens it first
// and exits the process.
func TestUpdateReplacesADamagedMMDB(t *testing.T) {
	useHome(t)
	write(t, C.Path.MMDB(), []byte("damaged"))
	setURL(t, geodata.MmdbUrl, geodata.SetMmdbUrl, serve(t, http.StatusOK, func() []byte { return singDB("us") })+"/country.mmdb")
	if changed, err := Update(MMDB, Use{Countries: true}); err != nil || !changed {
		t.Fatalf("Update = %v, %v; want the damaged file replaced", changed, err)
	}
	if code, err := CountryCode("8.8.8.8"); err != nil || code != "us" {
		t.Fatalf("CountryCode after update = %q, %v", code, err)
	}
}

// Lookups running through an update see the old answer or the new one,
// never an error or a crash, and the new one once the update returns.
func TestCountryCodeDuringUpdate(t *testing.T) {
	useHome(t)
	write(t, C.Path.MMDB(), singDB("us"))
	setURL(t, geodata.MmdbUrl, geodata.SetMmdbUrl, serve(t, http.StatusOK, func() []byte { return singDB("de") })+"/country.mmdb")

	var stop atomic.Bool
	var wg sync.WaitGroup
	errs := make(chan string, 8)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for !stop.Load() {
				code, err := CountryCode("8.8.8.8")
				if err != nil || (code != "us" && code != "de") {
					select {
					case errs <- code + " " + errString(err):
					default:
					}
					return
				}
			}
		}()
	}
	if changed, err := Update(MMDB, Use{Countries: true}); err != nil || !changed {
		t.Fatalf("Update = %v, %v", changed, err)
	}
	if code, err := CountryCode("8.8.8.8"); err != nil || code != "de" {
		t.Fatalf("CountryCode after update = %q, %v; want de", code, err)
	}
	stop.Store(true)
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatalf("lookup during update: %s", e)
	}
}

func errString(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

func TestEnsure(t *testing.T) {
	useHome(t)
	srv := serve(t, http.StatusOK, func() []byte { return singDB("us") })
	if err := Ensure(MMDB, Use{Countries: true}, srv+"/country.mmdb", ""); err != nil {
		t.Fatalf("Ensure of a missing MMDB: %v", err)
	}
	if code, err := CountryCode("8.8.8.8"); err != nil || code != "us" {
		t.Fatalf("after Ensure: %q, %v", code, err)
	}
	// Present and valid: no download (the URL now fails).
	if err := Ensure(MMDB, Use{Countries: true}, "http://127.0.0.1:1/none", ""); err != nil {
		t.Fatalf("Ensure of a valid MMDB downloaded: %v", err)
	}
	write(t, C.Path.MMDB(), []byte("damaged"))
	if err := Ensure(MMDB, Use{Countries: true}, "http://127.0.0.1:1/none", ""); err == nil {
		t.Fatal("Ensure accepted a damaged MMDB it could not replace")
	}
}

// A database with a new record type reaches getCountryCode whole: reader
// and type are published together.
func TestTypeChangeReachesCountryCode(t *testing.T) {
	useHome(t)
	write(t, C.Path.MMDB(), singDB("us"))
	if code, _ := CountryCode("8.8.8.8"); code != "us" {
		t.Fatalf("before: %q", code)
	}
	meta := testMMDB("Meta-geoip0", encString("de"), encString("cn"))
	setURL(t, geodata.MmdbUrl, geodata.SetMmdbUrl, serve(t, http.StatusOK, func() []byte { return meta })+"/country.mmdb")
	if changed, err := Update(MMDB, Use{Countries: true}); err != nil || !changed {
		t.Fatalf("Update = %v, %v", changed, err)
	}
	if code, err := CountryCode("8.8.8.8"); err != nil || code != "de" {
		t.Fatalf("CountryCode = %q, %v", code, err)
	}
}

// A damaged file on disk is replaced by a full download: no If-None-Match
// is sent for it, so a server answering 304 cannot keep it in place.
func TestEnsureRefetchesADamagedFileInFull(t *testing.T) {
	useHome(t)
	resource.SetETag(true)
	t.Cleanup(func() { resource.SetETag(false) })
	damaged := []byte("damaged but remembered")
	write(t, C.Path.MMDB(), damaged)
	var conditional atomic.Int32
	var url string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") != "" {
			conditional.Add(1)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		_, _ = w.Write(singDB("us"))
	}))
	defer srv.Close()
	url = srv.URL + "/country.mmdb"
	// The ETag cache remembers the damaged file as this URL's content.
	cachefile.Cache().SetETagWithHash(url, cachefile.EtagWithHash{Hash: utils.MakeHash(damaged), ETag: `"v0"`, Time: time.Now()})
	if err := Ensure(MMDB, Use{Countries: true}, url, ""); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	if conditional.Load() != 0 {
		t.Fatal("a conditional request was sent for a damaged file")
	}
	if code, err := CountryCode("8.8.8.8"); err != nil || code != "us" {
		t.Fatalf("after Ensure: %q, %v", code, err)
	}
}

// Ensure downloads with the profile's own user agent.
func TestEnsureSendsTheProfilesUserAgent(t *testing.T) {
	useHome(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != "profile-ua/1" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = w.Write(singDB("us"))
	}))
	defer srv.Close()
	if err := Ensure(MMDB, Use{Countries: true}, srv.URL+"/country.mmdb", "profile-ua/1"); err != nil {
		t.Fatalf("Ensure with the profile's user agent: %v", err)
	}
}

func TestUpdateUnknownKind(t *testing.T) {
	if _, err := Update("NOPE", Use{}); err == nil {
		t.Fatal("unknown kind accepted")
	}
}

func TestUseKinds(t *testing.T) {
	got := Use{Countries: true, ASN: true, Sites: []string{"x"}}.Kinds()
	if len(got) != 3 || got[0] != MMDB || got[1] != ASN || got[2] != GeoSite {
		t.Fatalf("Kinds = %v", got)
	}
	if got := (Use{Countries: true, GeodataMode: true}).Kinds(); len(got) != 1 || got[0] != GeoIP {
		t.Fatalf("geodata mode Kinds = %v", got)
	}
	if got := (Use{}).Kinds(); len(got) != 0 {
		t.Fatalf("empty Use Kinds = %v", got)
	}
}
