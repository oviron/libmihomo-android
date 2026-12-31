//go:build android && cgo

package main

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/metacubex/mihomo/component/updater"
	"github.com/metacubex/mihomo/log"

	"github.com/flint-proxy/libmihomo-android/geodb"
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

// GeoUpdateResult is the outcome for one database of updateGeoDatabases.
type GeoUpdateResult struct {
	Type    geodb.Kind `json:"type"`
	File    string     `json:"file"`
	Updated bool       `json:"updated"`
	Error   string     `json:"error,omitempty"`
}

// handleUpdateGeoDatabases updates the databases the accepted config reads,
// the set the scheduled update refreshes, through the same lock and checks,
// and answers one result per file. With no config applied none is in use
// and the list is empty. A database that was checked restarts its
// auto-update interval.
func handleUpdateGeoDatabases() []GeoUpdateResult {
	runLock.Lock()
	use := geoInUse
	runLock.Unlock()
	kinds := use.Kinds()
	results := make([]GeoUpdateResult, 0, len(kinds))
	var checked []string
	for _, kind := range kinds {
		path, _ := geodb.Path(kind)
		result := GeoUpdateResult{Type: kind, File: filepath.Base(path)}
		updated, err := geodb.Update(kind, use)
		result.Updated = updated
		if err != nil {
			log.Warnln("[GEO] update %s failed: %v", kind, err)
			result.Error = err.Error()
		} else {
			checked = append(checked, path)
		}
		results = append(results, result)
	}
	markGeoChecked(checked)
	return results
}
