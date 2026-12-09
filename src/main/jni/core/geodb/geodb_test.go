package geodb

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/metacubex/mihomo/component/geodata"
	"github.com/metacubex/mihomo/component/geodata/router"
	C "github.com/metacubex/mihomo/constant"
	"google.golang.org/protobuf/proto"
)

func useHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	C.SetHomeDir(dir)
	return dir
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
		if err := os.WriteFile(C.Path.MMDB(), []byte("not a maxmind database"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := CountryCode("192.0.2.1"); err == nil {
			t.Fatal("lookup in a corrupt MMDB succeeded")
		}
	})
	t.Run("invalid ip", func(t *testing.T) {
		useHome(t)
		if _, err := CountryCode("not-an-ip"); err == nil {
			t.Fatal("lookup of an invalid IP succeeded")
		}
	})
}

func TestValidateRejectsGarbage(t *testing.T) {
	for _, kind := range []Kind{MMDB, ASN, GeoIP, GeoSite} {
		if err := Validate(kind, nil); err == nil {
			t.Errorf("%s: empty file accepted", kind)
		}
		if err := Validate(kind, []byte("\x00\x01garbage")); err == nil {
			t.Errorf("%s: garbage accepted", kind)
		}
	}
	if err := Validate("NOPE", []byte("x")); err == nil {
		t.Error("unknown kind accepted")
	}
}

func geosite(t *testing.T, domain string) []byte {
	t.Helper()
	data, err := proto.Marshal(&router.GeoSiteList{Entry: []*router.GeoSite{{
		CountryCode: "CN",
		Domain:      []*router.Domain{{Type: router.Domain_Full, Value: domain}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func serve(t *testing.T, status int, body []byte) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	old := geodata.GeoSiteUrl()
	geodata.SetGeoSiteUrl(srv.URL + "/geosite.dat")
	t.Cleanup(func() { geodata.SetGeoSiteUrl(old) })
}

func TestUpdateReplacesOnlyWithAValidDownload(t *testing.T) {
	useHome(t)
	path := C.Path.GeoSite()
	current := geosite(t, "old.example")
	if err := os.WriteFile(path, current, 0o600); err != nil {
		t.Fatal(err)
	}

	for name, srv := range map[string]struct {
		status int
		body   []byte
	}{
		"garbage": {http.StatusOK, []byte("<html>captive portal</html>")},
		"empty":   {http.StatusOK, nil},
		"404":     {http.StatusNotFound, []byte("not found")},
	} {
		t.Run(name, func(t *testing.T) {
			serve(t, srv.status, srv.body)
			if changed, err := Update(GeoSite); err == nil || changed {
				t.Fatalf("Update = %v, %v; want an error", changed, err)
			}
			if got, _ := os.ReadFile(path); !bytes.Equal(got, current) {
				t.Fatal("a failed update touched the database in place")
			}
		})
	}

	next := geosite(t, "new.example")
	serve(t, http.StatusOK, next)
	changed, err := Update(GeoSite)
	if err != nil || !changed {
		t.Fatalf("Update = %v, %v; want a replacement", changed, err)
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, next) {
		t.Fatal("the database was not replaced")
	}
	if changed, err := Update(GeoSite); err != nil || changed {
		t.Fatalf("second Update = %v, %v; want unchanged", changed, err)
	}
	leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".*.tmp"))
	if len(leftovers) != 0 {
		t.Fatalf("temporary files left behind: %v", leftovers)
	}
}

// A damaged MMDB in place must be replaceable: mihomo's own updater opens it
// first and exits the process.
func TestUpdateReplacesADamagedMMDB(t *testing.T) {
	useHome(t)
	if err := os.WriteFile(C.Path.MMDB(), []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("still not a database"))
	}))
	defer srv.Close()
	old := geodata.MmdbUrl()
	geodata.SetMmdbUrl(srv.URL + "/country.mmdb")
	defer geodata.SetMmdbUrl(old)
	if _, err := Update(MMDB); err == nil {
		t.Fatal("an invalid MMDB download was accepted")
	}
}

func TestUpdateUnknownKind(t *testing.T) {
	if _, err := Update("NOPE"); err == nil {
		t.Fatal("unknown kind accepted")
	}
}
