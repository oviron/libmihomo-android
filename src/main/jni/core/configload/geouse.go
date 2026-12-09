package configload

import (
	"regexp"
	"slices"
	"strings"

	"github.com/metacubex/mihomo/config"

	"github.com/oviron/libmihomo-android/geodb"
)

// geoRule finds geo matchers in a rule line, also inside logic rules
// such as AND,((GEOIP,CN),(NETWORK,UDP)),DIRECT.
var geoRule = regexp.MustCompile(`(?i)(?:^|[,(])\s*(SRC-GEOIP|GEOIP|GEOSITE|SRC-IP-ASN|IP-ASN)\s*,\s*([^,()]+)`)

// geoUse reads which geo databases and lists the raw config uses, the way
// mihomo's parser reaches geodata.Init*: rules and sub-rules, and the DNS
// fallback filter, nameserver policy and fake-ip filter.
func geoUse(raw *config.RawConfig) geodb.Use {
	var use geodb.Use
	addSite := func(code string) {
		code = strings.ToLower(strings.TrimSpace(code))
		code = strings.TrimPrefix(code, "!")
		if i := strings.IndexByte(code, '@'); i >= 0 {
			code = code[:i]
		}
		if code != "" && !slices.Contains(use.Sites, code) {
			use.Sites = append(use.Sites, code)
		}
	}
	addCountry := func(code string) {
		code = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(code), "!")))
		if code == "lan" || code == "" { // GEOIP,LAN needs no database
			return
		}
		use.Countries = true
		if !slices.Contains(use.GeoIPCodes, code) {
			use.GeoIPCodes = append(use.GeoIPCodes, code)
		}
	}
	scan := func(line string) {
		for _, m := range geoRule.FindAllStringSubmatch(line, -1) {
			switch strings.ToUpper(m[1]) {
			case "GEOSITE":
				addSite(m[2])
			case "GEOIP", "SRC-GEOIP":
				addCountry(m[2])
			default:
				use.ASN = true
			}
		}
	}
	for _, line := range raw.Rule {
		scan(line)
	}
	for _, lines := range raw.SubRules {
		for _, line := range lines {
			scan(line)
		}
	}

	dns := raw.DNS
	if dns.Enable && len(dns.Fallback) > 0 {
		if dns.FallbackFilter.GeoIP {
			addCountry(dns.FallbackFilter.GeoIPCode)
		}
		for _, site := range dns.FallbackFilter.GeoSite {
			addSite(site)
		}
	}
	if dns.NameServerPolicy != nil {
		for pair := dns.NameServerPolicy.Oldest(); pair != nil; pair = pair.Next() {
			addGeositeKeys(pair.Key, addSite)
		}
	}
	for _, entry := range dns.FakeIPFilter {
		addGeositeKeys(entry, addSite)
	}
	return use
}

// addGeositeKeys adds the lists of a "geosite:a,b" key.
func addGeositeKeys(key string, add func(string)) {
	if len(key) < 8 || !strings.EqualFold(key[:8], "geosite:") {
		return
	}
	for _, code := range strings.Split(key[8:], ",") {
		add(code)
	}
}
