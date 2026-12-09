package geodb

import (
	"fmt"
	"net"
	"slices"
	"strings"

	"github.com/metacubex/mihomo/component/geodata/router"
	"github.com/oschwald/maxminddb-golang"
	"google.golang.org/protobuf/proto"
)

// Use is what the accepted config reads from the geo databases: whether it
// looks up countries (GEOIP rules, the DNS fallback filter), ASNs (IP-ASN
// rules), and which GEOIP and GEOSITE lists it names. It decides which
// databases are kept up to date and what a replacement must hold.
type Use struct {
	GeodataMode bool     `json:"geodata-mode"`
	Countries   bool     `json:"countries"`
	ASN         bool     `json:"asn"`
	GeoIPCodes  []string `json:"geoip-codes,omitempty"`
	Sites       []string `json:"geosite-codes,omitempty"`
}

// Kinds are the databases the config reads, as mihomo picks them.
func (u Use) Kinds() []Kind {
	var kinds []Kind
	if u.Countries {
		if u.GeodataMode {
			kinds = append(kinds, GeoIP)
		} else {
			kinds = append(kinds, MMDB)
		}
	}
	if u.ASN {
		kinds = append(kinds, ASN)
	}
	if len(u.Sites) > 0 {
		kinds = append(kinds, GeoSite)
	}
	return kinds
}

// Probe addresses for a decode check of a replacement MMDB.
var probes = []net.IP{net.ParseIP("8.8.8.8"), net.ParseIP("1.1.1.1"), net.ParseIP("2001:4860:4860::8888")}

// probesFor skips the IPv6 probe in an IPv4-only database, where the
// lookup is an error by design.
func probesFor(r *maxminddb.Reader) []net.IP {
	if r.Metadata.IPVersion == 4 {
		return probes[:2]
	}
	return probes
}

// Validate checks that data is a database of kind that mihomo can read and
// that holds every list use names (for the .dat files; MMDBs are checked
// by type and by decoding probe records).
func Validate(kind Kind, data []byte, use Use) error {
	if len(data) == 0 {
		return errEmpty
	}
	switch kind {
	case MMDB:
		return validateMMDB(data, func(r *maxminddb.Reader) error {
			format, err := countryFormat(r.Metadata.DatabaseType)
			if err != nil {
				return err
			}
			for _, ip := range probesFor(r) {
				if _, err := lookupCountry(r, format, ip); err != nil {
					return fmt.Errorf("record for %s: %w", ip, err)
				}
			}
			return nil
		})
	case ASN:
		return validateMMDB(data, validateASN)
	case GeoIP:
		var list router.GeoIPList
		if err := proto.Unmarshal(data, &list); err != nil {
			return err
		}
		have := make([]string, 0, len(list.Entry))
		for _, e := range list.Entry {
			have = append(have, e.CountryCode)
		}
		return requireLists("GeoIP", have, needed(use.GeoIPCodes))
	case GeoSite:
		var list router.GeoSiteList
		if err := proto.Unmarshal(data, &list); err != nil {
			return err
		}
		have := make([]string, 0, len(list.Entry))
		for _, e := range list.Entry {
			have = append(have, e.CountryCode)
		}
		return requireLists("GeoSite", have, needed(use.Sites))
	}
	return fmt.Errorf("unknown geo database: %q", kind)
}

func validateMMDB(data []byte, check func(*maxminddb.Reader) error) error {
	reader, err := maxminddb.FromBytes(data)
	if err != nil {
		return err
	}
	defer func() { _ = reader.Close() }()
	return check(reader)
}

// validateASN accepts the types mihomo's ASNReader.LookupASN reads.
func validateASN(r *maxminddb.Reader) error {
	var record any
	switch r.Metadata.DatabaseType {
	case "GeoLite2-ASN", "DBIP-ASN-Lite (compat=GeoLite2-ASN)":
		record = &struct {
			Number uint32 `maxminddb:"autonomous_system_number"`
			Org    string `maxminddb:"autonomous_system_organization"`
		}{}
	case "ipinfo generic_asn_free.mmdb":
		record = &struct {
			ASN  string `maxminddb:"asn"`
			Name string `maxminddb:"name"`
		}{}
	default:
		return fmt.Errorf("not an ASN database mihomo reads: type %q", r.Metadata.DatabaseType)
	}
	for _, ip := range probesFor(r) {
		if err := r.Lookup(ip, record); err != nil {
			return fmt.Errorf("record for %s: %w", ip, err)
		}
	}
	return nil
}

// needed is the list names a .dat must hold: those the config uses, or
// "cn", which mihomo's own check loads, when it names none.
func needed(codes []string) []string {
	if len(codes) == 0 {
		return []string{"cn"}
	}
	return codes
}

func requireLists(name string, have, need []string) error {
	for i := range have {
		have[i] = strings.ToLower(have[i])
	}
	var missing []string
	for _, code := range need {
		if !slices.Contains(have, strings.ToLower(code)) {
			missing = append(missing, code)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%s lacks lists the config uses: %s", name, strings.Join(missing, ", "))
	}
	return nil
}
