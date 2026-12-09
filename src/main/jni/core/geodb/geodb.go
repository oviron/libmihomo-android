// Package geodb reads and updates mihomo's geo databases without the paths
// that end the process: mihomo's mmdb package calls log.Fatalln when the
// MMDB or ASN file is missing or unreadable, and its updaters open the old
// file first and write the new one in place.
package geodb

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/component/geodata"
	_ "github.com/metacubex/mihomo/component/geodata/standard" // registers the "standard" loader
	"github.com/metacubex/mihomo/component/mmdb"
	"github.com/metacubex/mihomo/component/resource"
	C "github.com/metacubex/mihomo/constant"
	"github.com/oschwald/maxminddb-golang"
)

// Kind names a database the way the updateGeoData action does.
type Kind string

const (
	MMDB    Kind = "MMDB"
	ASN     Kind = "ASN"
	GeoIP   Kind = "GEOIP"
	GeoSite Kind = "GEOSITE"
)

const downloadTimeout = 90 * time.Second

// oldReaderGrace is how long a replaced MMDB stays mapped: a lookup that
// fetched the old reader just before the swap finishes on it.
const oldReaderGrace = time.Minute

// updateMu serializes every update, manual or scheduled, so two never
// download or replace the same file at once.
var updateMu sync.Mutex

// Path is where mihomo reads the database of kind.
func Path(kind Kind) (string, error) {
	switch kind {
	case MMDB:
		return C.Path.MMDB(), nil
	case ASN:
		return C.Path.ASN(), nil
	case GeoIP:
		return C.Path.GeoIP(), nil
	case GeoSite:
		return C.Path.GeoSite(), nil
	}
	return "", fmt.Errorf("unknown geo database: %q", kind)
}

func url(kind Kind) string {
	switch kind {
	case MMDB:
		return geodata.MmdbUrl()
	case ASN:
		return geodata.ASNUrl()
	case GeoIP:
		return geodata.GeoIpUrl()
	default:
		return geodata.GeoSiteUrl()
	}
}

// openMMDB opens a MaxMind-format file and reads its metadata, which is
// what mihomo's loader needs to succeed.
func openMMDB(path string) error {
	reader, err := maxminddb.Open(path)
	if err != nil {
		return err
	}
	return reader.Close()
}

// CountryCode looks ip up in the country MMDB. A missing or unreadable
// database is an error, not the process exit mmdb.IPInstance would make it.
func CountryCode(ip string) (code string, err error) {
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return "", fmt.Errorf("invalid IP address: %q", ip)
	}
	path := C.Path.MMDB()
	if err := openMMDB(path); err != nil {
		return "", fmt.Errorf("can't load MMDB %s: %w", filepath.Base(path), err)
	}
	// A malformed record can panic inside the decoder (an unchecked type
	// assertion in LookupCode); it is the database's fault, not ours.
	defer func() {
		if r := recover(); r != nil {
			code, err = "", fmt.Errorf("malformed MMDB record for %s: %v", ip, r)
		}
	}()
	codes := mmdb.IPInstance().LookupCode(parsed)
	if len(codes) == 0 {
		return "", nil
	}
	return codes[0], nil
}

// Update downloads the database of kind and, only when the download is a
// valid database, replaces the file in one rename. It reports whether the
// file changed. The file in place is never opened through mihomo first, so
// a missing or damaged one is simply replaced.
func Update(kind Kind) (bool, error) {
	path, err := Path(kind)
	if err != nil {
		return false, err
	}
	updateMu.Lock()
	defer updateMu.Unlock()

	var oldHash utils.HashType
	if buf, err := os.ReadFile(path); err == nil { // #nosec G304 -- mihomo's own data path
		oldHash = utils.MakeHash(buf)
	}
	vehicle := resource.NewHTTPVehicle(url(kind), path, "", nil, downloadTimeout, 0)
	data, hash, err := vehicle.Read(context.Background(), oldHash)
	if err != nil {
		return false, fmt.Errorf("can't download %s: %w", kind, err)
	}
	if oldHash.Equal(hash) {
		return false, nil
	}
	if err := Validate(kind, data); err != nil {
		return false, fmt.Errorf("invalid %s database: %w", kind, err)
	}
	if err := replace(kind, path, data); err != nil {
		return false, fmt.Errorf("can't save %s database: %w", kind, err)
	}
	return true, nil
}

// Validate checks that data loads as a database of kind.
func Validate(kind Kind, data []byte) error {
	if len(data) == 0 {
		return errors.New("empty file")
	}
	switch kind {
	case MMDB, ASN:
		reader, err := maxminddb.FromBytes(data)
		if err != nil {
			return err
		}
		return reader.Close()
	case GeoIP, GeoSite:
		loader, err := geodata.GetGeoDataLoader("standard")
		if err != nil {
			return err
		}
		if kind == GeoIP {
			_, err = loader.LoadIPByBytes(data, "cn")
		} else {
			_, err = loader.LoadSiteByBytes(data, "cn")
		}
		return err
	}
	return fmt.Errorf("unknown geo database: %q", kind)
}

// replace writes data beside path and renames it over path, so a reader
// sees the old file or the new one, never a partial write. A mapped MMDB
// keeps its old inode until it is closed after the grace period.
func replace(kind Kind, path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil { // #nosec G302 -- public geo data, same mode mihomo writes
		return err
	}

	var old *maxminddb.Reader
	switch kind {
	case MMDB:
		// Only a file that opens can be handed to IPInstance; otherwise
		// there is no reader of ours to close.
		if openMMDB(path) == nil {
			old = mmdb.IPInstance().Reader
		}
	case ASN:
		if openMMDB(path) == nil {
			old = mmdb.ASNInstance().Reader
		}
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	switch kind {
	case MMDB:
		mmdb.ReloadIP()
	case ASN:
		mmdb.ReloadASN()
	case GeoIP:
		geodata.ClearGeoIPCache()
	case GeoSite:
		geodata.ClearGeoSiteCache()
	}
	if old != nil {
		time.AfterFunc(oldReaderGrace, func() { _ = old.Close() })
	}
	return nil
}
