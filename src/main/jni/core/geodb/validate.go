package geodb

import (
	"fmt"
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

// Validate checks that data is a database of kind that mihomo can read and
// that holds every list use names (for the .dat files; MMDBs are checked
// by type and by decoding probe records).
func Validate(kind Kind, data []byte, use Use) error {
	if len(data) == 0 {
		return errEmpty
	}
	switch kind {
	case MMDB:
		return validateMMDB(data, func(r *maxminddb.Reader) (func(any) error, error) {
			format, err := countryFormat(r.Metadata.DatabaseType)
			if err != nil {
				return nil, err
			}
			return countryRecord(format), nil
		})
	case ASN:
		return validateMMDB(data, asnRecord)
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

// validateMMDB opens data and walks every network in it, decoding each
// record and checking it with the record check pick returns for the
// database's type. maxminddb's own Verify is stricter than mihomo needs
// and refuses databases mihomo reads (Meta-geoip0 has no description).
func validateMMDB(data []byte, pick func(*maxminddb.Reader) (func(any) error, error)) error {
	reader, err := maxminddb.FromBytes(data)
	if err != nil {
		return err
	}
	defer func() { _ = reader.Close() }()
	check, err := pick(reader)
	if err != nil {
		return err
	}
	return walk(reader, check)
}

// walk decodes the record of every network and checks it.
func walk(r *maxminddb.Reader, check func(any) error) error {
	it := r.Networks(maxminddb.SkipAliasedNetworks)
	for it.Next() {
		var record any
		network, err := it.Network(&record)
		if err != nil {
			return err
		}
		if err := check(record); err != nil {
			return fmt.Errorf("record for %s: %w", network, err)
		}
	}
	return it.Err()
}

// countryRecord checks a record has the shape mihomo's IPReader.LookupCode
// reads for format without failing.
func countryRecord(format string) func(any) error {
	return func(record any) error {
		switch format {
		case formatSing:
			if _, ok := record.(string); !ok {
				return fmt.Errorf("code of type %T", record)
			}
		case formatMetaV0:
			switch v := record.(type) {
			case string:
			case []any:
				for _, item := range v {
					if _, ok := item.(string); !ok {
						return fmt.Errorf("code of type %T", item)
					}
				}
			default:
				return fmt.Errorf("record of type %T", record)
			}
		default:
			// What LookupCode decodes: country.iso_code, a string when
			// present. A record without it has no code, as upstream.
			m, ok := record.(map[string]any)
			if !ok {
				return fmt.Errorf("record of type %T", record)
			}
			if c, ok := m["country"]; ok {
				country, ok := c.(map[string]any)
				if !ok {
					return fmt.Errorf("country of type %T", c)
				}
				if code, ok := country["iso_code"]; ok {
					if _, ok := code.(string); !ok {
						return fmt.Errorf("iso_code of type %T", code)
					}
				}
			}
		}
		return nil
	}
}

// asnRecord accepts the GeoLite2 ASN layout mihomo's ASNReader.LookupASN
// reads. The "ipinfo generic_asn_free.mmdb" type it also reads is refused:
// LookupASN slices its asn field as ASN[2:], which panics for any address
// the database lacks (upstream: component/mmdb/reader.go, LookupASN).
func asnRecord(r *maxminddb.Reader) (func(any) error, error) {
	switch r.Metadata.DatabaseType {
	case "GeoLite2-ASN", "DBIP-ASN-Lite (compat=GeoLite2-ASN)":
	default:
		return nil, fmt.Errorf("not an ASN database this core reads safely: type %q", r.Metadata.DatabaseType)
	}
	return func(record any) error {
		m, ok := record.(map[string]any)
		if !ok {
			return fmt.Errorf("record of type %T", record)
		}
		if n, ok := m["autonomous_system_number"]; ok {
			if _, ok := n.(uint64); !ok {
				return fmt.Errorf("autonomous_system_number of type %T", n)
			}
		}
		if o, ok := m["autonomous_system_organization"]; ok {
			if _, ok := o.(string); !ok {
				return fmt.Errorf("autonomous_system_organization of type %T", o)
			}
		}
		return nil
	}, nil
}

// needed is the list names a .dat must hold: "cn", which mihomo's own check
// (geodata.Verify) loads, and every list the config uses.
func needed(codes []string) []string {
	out := []string{"cn"}
	for _, c := range codes {
		if !slices.Contains(out, strings.ToLower(c)) {
			out = append(out, c)
		}
	}
	return out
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
