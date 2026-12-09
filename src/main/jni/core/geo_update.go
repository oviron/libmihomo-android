//go:build android && cgo

package main

import (
	"errors"
	"os"
	"sync"
	"time"

	"github.com/metacubex/mihomo/component/geodata"
	"github.com/metacubex/mihomo/component/updater"
	"github.com/metacubex/mihomo/log"

	"github.com/oviron/libmihomo-android/geodb"
)

var geoUpdaterOnce sync.Once

// startGeoUpdater runs mihomo's geo-auto-update schedule, which only its CLI
// main starts. The loop re-reads the settings, so a later config moves or stops it.
func startGeoUpdater() {
	if !updater.GeoAutoUpdate() {
		return
	}
	geoUpdaterOnce.Do(func() { go geoUpdateLoop() })
}

func geoUpdateLoop() {
	log.Infoln("[GEO] auto-update started")
	for {
		if kinds, paths, due := geoUpdateDue(); due {
			if err := updateGeoKinds(kinds); err != nil {
				log.Warnln("[GEO] auto-update failed: %v", err)
			} else {
				markGeoChecked(paths)
			}
		}
		time.Sleep(time.Hour)
	}
}

// geoUpdateDue reads the settings under runLock, which a config apply writes
// them under, and is due once the oldest database in use is a full interval old.
func geoUpdateDue() ([]geodb.Kind, []string, bool) {
	runLock.Lock()
	auto := updater.GeoAutoUpdate()
	interval := time.Duration(updater.GeoUpdateInterval()) * time.Hour
	kinds := geoKindsInUse()
	runLock.Unlock()
	if !auto || interval <= 0 {
		return nil, nil, false
	}
	var oldest time.Time
	var onDisk []string
	for _, kind := range kinds {
		path, _ := geodb.Path(kind)
		if info, err := os.Stat(path); err == nil {
			onDisk = append(onDisk, path)
			if oldest.IsZero() || info.ModTime().Before(oldest) {
				oldest = info.ModTime()
			}
		}
	}
	// Like mihomo: no database on disk yet, nothing to refresh.
	return kinds, onDisk, len(onDisk) > 0 && time.Since(oldest) >= interval
}

// geoKindsInUse are the databases the running config reads, the set
// mihomo's own UpdateGeoDatabases refreshes.
func geoKindsInUse() []geodb.Kind {
	var kinds []geodb.Kind
	if geodata.GeoIpEnable() {
		if geodata.GeodataMode() {
			kinds = append(kinds, geodb.GeoIP)
		} else {
			kinds = append(kinds, geodb.MMDB)
		}
	}
	if geodata.ASNEnable() {
		kinds = append(kinds, geodb.ASN)
	}
	if geodata.GeoSiteEnable() {
		kinds = append(kinds, geodb.GeoSite)
	}
	return kinds
}

// updateGeoKinds updates each database in turn; geodb serializes them with
// a manual update, so the two never replace one file at once.
func updateGeoKinds(kinds []geodb.Kind) error {
	var errs []error
	for _, kind := range kinds {
		if _, err := geodb.Update(kind); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// markGeoChecked restarts the interval: an unchanged database is not
// rewritten, and its old mtime would otherwise ask for a check every hour.
func markGeoChecked(paths []string) {
	now := time.Now()
	for _, path := range paths {
		_ = os.Chtimes(path, now, now)
	}
}
