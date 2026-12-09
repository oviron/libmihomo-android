//go:build android && cgo

package main

import (
	"errors"
	"os"
	"sync"
	"time"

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
		if use, paths, due := geoUpdateDue(); due {
			if err := updateGeoUse(use); err != nil {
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
func geoUpdateDue() (geodb.Use, []string, bool) {
	runLock.Lock()
	auto := updater.GeoAutoUpdate()
	interval := time.Duration(updater.GeoUpdateInterval()) * time.Hour
	use := geoInUse
	runLock.Unlock()
	if !auto || interval <= 0 {
		return use, nil, false
	}
	var oldest time.Time
	var onDisk []string
	for _, kind := range use.Kinds() {
		path, _ := geodb.Path(kind)
		if info, err := os.Stat(path); err == nil {
			onDisk = append(onDisk, path)
			if oldest.IsZero() || info.ModTime().Before(oldest) {
				oldest = info.ModTime()
			}
		}
	}
	// Like mihomo: no database on disk yet, nothing to refresh.
	return use, onDisk, len(onDisk) > 0 && time.Since(oldest) >= interval
}

// updateGeoUse updates each database the accepted config reads, in turn.
// The set comes from that config, not from mihomo's geodata.*Enable flags,
// which a refused config also turns on and nothing turns off.
func updateGeoUse(use geodb.Use) error {
	var errs []error
	for _, kind := range use.Kinds() {
		if _, err := geodb.Update(kind, use); err != nil {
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
