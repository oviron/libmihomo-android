package geodb

import (
	"fmt"
	"net"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/oschwald/maxminddb-golang"
)

// countryReader is the MMDB that getCountryCode reads, opened by this
// package with errors returned, never through mmdb.IPInstance (which ends
// the process on a missing file). It is published whole through an
// atomic pointer and never closed: a reader replaced by an update stays
// mapped for lookups that already hold it.
type countryReader struct {
	*maxminddb.Reader
	kind string
}

var (
	country     atomic.Pointer[countryReader]
	countryOpen sync.Mutex
)

// openCountry opens path only as a complete country database whose every
// record decodes: mihomo may be writing the file in place
// (geodata.InitGeoIP downloads it outside any lock of ours). A partial
// file lacks the metadata at its end and fails to open; a partial, foreign
// or damaged one is an error here, tried again on the next lookup, never
// published. The walk runs once per file (about 0.15 s on a laptop for the
// shipped GEOIP.metadb).
func openCountry(path string) (*countryReader, error) {
	reader, err := maxminddb.Open(path)
	if err != nil {
		return nil, err
	}
	kind, err := countryFormat(reader.Metadata.DatabaseType)
	if err == nil {
		err = walk(reader, countryRecord(kind))
	}
	if err != nil {
		_ = reader.Close()
		return nil, err
	}
	return &countryReader{Reader: reader, kind: kind}, nil
}

// currentCountry returns the published reader, opening the file on first
// use or after an update dropped it.
func currentCountry() (*countryReader, error) {
	if r := country.Load(); r != nil {
		return r, nil
	}
	countryOpen.Lock()
	defer countryOpen.Unlock()
	if r := country.Load(); r != nil {
		return r, nil
	}
	path, _ := Path(MMDB)
	r, err := openCountry(path)
	if err != nil {
		return nil, err
	}
	country.Store(r)
	return r, nil
}

// reloadCountry drops the published reader; the next lookup opens the new
// file. The dropped one is not closed (see countryReader).
func reloadCountry() {
	countryOpen.Lock()
	country.Store(nil)
	countryOpen.Unlock()
}

// CountryCode looks ip up in the country MMDB. A missing, unreadable or
// foreign database, or a malformed record, is an error.
func CountryCode(ip string) (string, error) {
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return "", fmt.Errorf("invalid IP address: %q", ip)
	}
	r, err := currentCountry()
	if err != nil {
		return "", fmt.Errorf("can't load MMDB: %w", err)
	}
	codes, err := lookupCountry(r.Reader, r.kind, parsed)
	if err != nil {
		return "", fmt.Errorf("malformed MMDB record for %s: %w", ip, err)
	}
	if len(codes) == 0 {
		return "", nil
	}
	return codes[0], nil
}

// The record formats mihomo's IPReader.LookupCode reads
// (component/mmdb/reader.go), decoded here with errors instead of its
// unchecked type assertions.
const (
	formatMaxmind = "maxmind"
	formatSing    = "sing-geoip"
	formatMetaV0  = "Meta-geoip0"
)

// countryFormat accepts the database types mihomo can read country codes
// from; anything else (an ASN database in its place, say) is refused.
func countryFormat(databaseType string) (string, error) {
	switch {
	case databaseType == formatSing, databaseType == formatMetaV0:
		return databaseType, nil
	case strings.Contains(databaseType, "Country"), strings.Contains(databaseType, "City"):
		return formatMaxmind, nil
	}
	return "", fmt.Errorf("not a country database: type %q", databaseType)
}

func lookupCountry(r *maxminddb.Reader, kind string, ip net.IP) ([]string, error) {
	switch kind {
	case formatSing:
		var code string
		if err := r.Lookup(ip, &code); err != nil {
			return nil, err
		}
		if code == "" {
			return nil, nil
		}
		return []string{code}, nil
	case formatMetaV0:
		var record any
		if err := r.Lookup(ip, &record); err != nil {
			return nil, err
		}
		switch v := record.(type) {
		case nil:
			return nil, nil
		case string:
			return []string{v}, nil
		case []any:
			out := make([]string, 0, len(v))
			for _, item := range v {
				s, ok := item.(string)
				if !ok {
					return nil, fmt.Errorf("code of type %T", item)
				}
				out = append(out, s)
			}
			return out, nil
		default:
			return nil, fmt.Errorf("record of type %T", record)
		}
	default:
		var record struct {
			Country struct {
				IsoCode string `maxminddb:"iso_code"`
			} `maxminddb:"country"`
		}
		if err := r.Lookup(ip, &record); err != nil {
			return nil, err
		}
		if record.Country.IsoCode == "" {
			return nil, nil
		}
		return []string{strings.ToLower(record.Country.IsoCode)}, nil
	}
}
