// Package geodb reads and updates mihomo's geo databases without the paths
// that end the process or race: mihomo's mmdb package calls log.Fatalln
// when the MMDB or ASN file is missing or unreadable, its updaters open the
// old file first and write the new one in place, and its config parser
// downloads and deletes the same files under locks of its own.
//
// Every writer of the files goes through Hold: Update here, and the config
// parse (configload holds it around ParseRawConfig, where mihomo's
// geodata.Init* may download or delete a database).
package geodb

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/component/geodata"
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

// writeMu serializes everything that writes a database file.
var writeMu sync.Mutex

// Hold takes the writers' lock and returns its release. The config parse
// holds it, so an update never reads the URLs the parse applies only for
// its duration, nor writes a file the parse is downloading.
func Hold() (release func()) {
	writeMu.Lock()
	return writeMu.Unlock
}

// pathMu serializes our calls into C.Path.MMDB and C.Path.ASN, which
// write a package global (constant.GeoipName, ASNName) each time they run
// (upstream: constant/path.go, MMDB and ASN). mihomo's own calls are not
// covered.
var pathMu sync.Mutex

// Path is where mihomo reads the database of kind.
func Path(kind Kind) (string, error) {
	pathMu.Lock()
	defer pathMu.Unlock()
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

// Update downloads the database of kind from its configured URL and, only
// when the download is a valid database of that kind holding every list
// use needs, replaces the file in one rename. It reports whether the file
// changed. The file in place is never opened through mihomo first, so a
// missing or damaged one is simply replaced.
func Update(kind Kind, use Use) (bool, error) {
	if _, err := Path(kind); err != nil {
		return false, err
	}
	release := Hold()
	defer release()
	return download(kind, url(kind), use)
}

// Ensure makes sure the database of kind is on disk and valid for use,
// downloading it from url if not, before anything may read it.
func Ensure(kind Kind, use Use, url string) error {
	path, err := Path(kind)
	if err != nil {
		return err
	}
	release := Hold()
	defer release()
	if data, err := os.ReadFile(path); err == nil && Validate(kind, data, use) == nil { // #nosec G304 -- mihomo's own data path
		return nil
	}
	if _, err := download(kind, url, use); err != nil {
		return err
	}
	return nil
}

// download fetches kind from url and replaces the file when it changed and
// validates. Callers hold writeMu.
func download(kind Kind, url string, use Use) (bool, error) {
	path, _ := Path(kind)
	var oldHash utils.HashType
	if buf, err := os.ReadFile(path); err == nil { // #nosec G304 -- mihomo's own data path
		oldHash = utils.MakeHash(buf)
	}
	vehicle := resource.NewHTTPVehicle(url, path, "", nil, downloadTimeout, 0)
	data, hash, err := vehicle.Read(context.Background(), oldHash)
	if err != nil {
		return false, fmt.Errorf("can't download %s: %w", kind, err)
	}
	if oldHash.Equal(hash) {
		if err := Validate(kind, data, use); data != nil && err != nil {
			return false, fmt.Errorf("invalid %s database: %w", kind, err)
		}
		return false, nil
	}
	if err := Validate(kind, data, use); err != nil {
		return false, fmt.Errorf("invalid %s database: %w", kind, err)
	}
	if err := replace(kind, path, data); err != nil {
		return false, fmt.Errorf("can't save %s database: %w", kind, err)
	}
	return true, nil
}

// replace writes data beside path and renames it over path, so a reader
// sees the old file or the new one, never a partial write.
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
	oldType := mmdbType(path)
	if err := os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	switch kind {
	case MMDB:
		reloadCountry()
		reloadIP(path, oldType)
	case ASN:
		// ASNReader is one pointer: a rule copying it while it is
		// replaced reads the old reader or the new one, never a mix.
		reloadMihomo(path, mmdb.ReloadASN, func() { _ = mmdb.ASNInstance() })
	case GeoIP:
		geodata.ClearGeoIPCache()
	case GeoSite:
		geodata.ClearGeoSiteCache()
	}
	return nil
}

// pendingIP is set when a new country MMDB could not be handed to
// mihomo's rules yet (see reloadIP).
var pendingIP atomic.Bool

// reloadIP points mihomo's rule reader at the new country MMDB. That
// reader is a two-word struct (reader, record type) that GEOIP rules copy
// while ReloadIP may rewrite it (upstream: component/mmdb/mmdb.go,
// IPInstance/ReloadIP). With the same record type on both sides a torn
// copy still pairs a reader with its type, so the swap is done at once;
// with a different type it waits for ApplyPending, which a config apply
// runs with the tunnel suspended.
func reloadIP(path, oldType string) {
	if newType := mmdbType(path); oldType == "" || oldType == newType {
		reloadMihomo(path, mmdb.ReloadIP, func() { _ = mmdb.IPInstance() })
		return
	}
	pendingIP.Store(true)
}

// ApplyPending hands mihomo's rules a country MMDB whose record type
// changed in an update. Call it with no rule matching (tunnel suspended).
func ApplyPending() {
	if !pendingIP.Swap(false) {
		return
	}
	path, _ := Path(MMDB)
	reloadMihomo(path, mmdb.ReloadIP, func() { _ = mmdb.IPInstance() })
}

// mmdbType is the database type of the MMDB at path, "" if it does not open.
func mmdbType(path string) string {
	reader, err := maxminddb.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = reader.Close() }()
	return reader.Metadata.DatabaseType
}

// reloadMihomo resets mihomo's reader and loads the new file at once,
// while it is known to be valid, so no rule lookup is the one to open it.
// The old reader is never closed: a rule may still be reading through it.
// The old file's mapping stays until the process ends.
func reloadMihomo(path string, reset, load func()) {
	if err := openMMDB(path); err != nil {
		return
	}
	reset()
	pathMu.Lock()
	defer pathMu.Unlock()
	load()
}

// openMMDB opens a MaxMind-format file and reads its metadata.
func openMMDB(path string) error {
	reader, err := maxminddb.Open(path)
	if err != nil {
		return err
	}
	return reader.Close()
}

var errEmpty = errors.New("empty file")
