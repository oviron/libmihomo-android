package configload

import (
	"slices"
	"testing"
)

func TestGeoUse(t *testing.T) {
	raw, err := ReadRaw(writeProfile(t, t.TempDir(), `
rules:
  - GEOSITE,Google,DIRECT
  - AND,((GEOIP,CN),(NETWORK,UDP)),DIRECT
  - GEOIP,LAN,DIRECT
  - SRC-IP-ASN,13335,DIRECT
  - MATCH,DIRECT
sub-rules:
  s:
    - GEOSITE,category-ads-all@ads,REJECT
dns:
  enable: true
  fallback: [tls://1.1.1.1]
  fallback-filter: {geoip: true, geoip-code: RU, geosite: [gfw]}
  nameserver-policy:
    "geosite:private,netflix": 1.1.1.1
  fake-ip-filter: ["geosite:apple"]
`))
	if err != nil {
		t.Fatal(err)
	}
	use := geoUse(raw)
	if !use.Countries || !use.ASN {
		t.Fatalf("Countries=%v ASN=%v", use.Countries, use.ASN)
	}
	slices.Sort(use.GeoIPCodes)
	if !slices.Equal(use.GeoIPCodes, []string{"cn", "ru"}) {
		t.Fatalf("GeoIP codes = %v", use.GeoIPCodes)
	}
	slices.Sort(use.Sites)
	want := []string{"apple", "category-ads-all", "gfw", "google", "netflix", "private"}
	if !slices.Equal(use.Sites, want) {
		t.Fatalf("sites = %v, want %v", use.Sites, want)
	}

	none, err := ReadRaw(writeProfile(t, t.TempDir(), "rules:\n  - GEOIP,LAN,DIRECT\n  - MATCH,DIRECT\n"))
	if err != nil {
		t.Fatal(err)
	}
	if u := geoUse(none); u.Countries || u.ASN || len(u.Sites) > 0 {
		t.Fatalf("a config without geo databases uses %+v", u)
	}
}

// Text inside another rule's payload is not a rule.
func TestGeoUseReadsRuleTypesOnly(t *testing.T) {
	raw, err := ReadRaw(writeProfile(t, t.TempDir(), `
rules:
  - DOMAIN-REGEX,^(foo|bar(GEOIP,NO-SUCH-LIST))$,REJECT
  - PROCESS-NAME-REGEX,(GEOSITE,x),DIRECT
  - DOMAIN,geoip.example.invalid,DIRECT
  - OR,((DOMAIN,a.example.invalid),(NOT,((GEOSITE,nested)))),DIRECT
  - SUB-RULE,(IP-ASN,13335),s
  - MATCH,DIRECT
`))
	if err != nil {
		t.Fatal(err)
	}
	use := geoUse(raw)
	if use.Countries || len(use.GeoIPCodes) > 0 {
		t.Fatalf("a regex payload was read as GEOIP: %+v", use)
	}
	if !slices.Equal(use.Sites, []string{"nested"}) {
		t.Fatalf("sites = %v, want [nested]", use.Sites)
	}
	if !use.ASN {
		t.Fatal("IP-ASN inside SUB-RULE was missed")
	}
}
