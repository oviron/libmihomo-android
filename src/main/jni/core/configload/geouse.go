package configload

import (
	"slices"
	"strings"

	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/rules/common"
	"github.com/metacubex/mihomo/rules/logic"

	"github.com/flint-proxy/libmihomo-android/geodb"
)

// geoUse reads which geo databases and lists the raw config uses, the way
// mihomo's parser reaches geodata.Init*: the rule types of rules and
// sub-rules (logic rules included), and the DNS fallback filter,
// nameserver policy and fake-ip filter. Rule lines are split by mihomo's
// own parsers, so text inside another rule's payload (a DOMAIN-REGEX
// mentioning GEOIP, say) is not taken for a rule.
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
		tp, payload, target, _ := common.ParseRulePayload(line, true)
		walkRule(tp, payload, target, func(tp, payload string) {
			switch tp {
			case "GEOSITE":
				addSite(payload)
			case "GEOIP", "SRC-GEOIP":
				addCountry(payload)
			case "IP-ASN", "SRC-IP-ASN":
				use.ASN = true
			}
		})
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

// walkRule visits a rule and, for AND, OR, NOT and SUB-RULE, every rule
// inside it, with the types mihomo's logic parser finds. The callback
// returns a placeholder rule: nothing is built or loaded.
func walkRule(tp, payload, target string, visit func(tp, payload string)) {
	visit(tp, payload)
	parse := func(tp, payload, target string, _ []string, _ map[string][]C.Rule) (C.Rule, error) {
		walkRule(tp, payload, target, visit)
		return common.NewDomain("rule.invalid", target), nil
	}
	switch tp {
	case "AND":
		_, _ = logic.NewAND(payload, target, parse)
	case "OR":
		_, _ = logic.NewOR(payload, target, parse)
	case "NOT":
		_, _ = logic.NewNOT(payload, target, parse)
	case "SUB-RULE":
		_, _ = logic.NewSubRule(payload, target, nil, parse)
	}
}
