//go:build android && cgo && debug

package main

import (
	"errors"
	"os"
	"runtime/pprof"
	"sync"

	"github.com/metacubex/mihomo/log"
)

// A CPU profile of the running core, the input for profile-guided
// optimization (default.pgo, see MAINTENANCE.md). Debug builds only.
var cpuProfile struct {
	mu   sync.Mutex
	file *os.File
}

func handleStartCpuProfile(path string) error {
	cpuProfile.mu.Lock()
	defer cpuProfile.mu.Unlock()
	if cpuProfile.file != nil {
		return errors.New("a CPU profile is already running")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600) // #nosec G304 -- debug builds only, path from the consumer
	if err != nil {
		return err
	}
	if err := pprof.StartCPUProfile(f); err != nil {
		_ = f.Close()
		return err
	}
	cpuProfile.file = f
	log.Infoln("[PPROF] CPU profile started: %s", path)
	return nil
}

func handleStopCpuProfile() (string, error) {
	cpuProfile.mu.Lock()
	defer cpuProfile.mu.Unlock()
	if cpuProfile.file == nil {
		return "", errors.New("no CPU profile is running")
	}
	pprof.StopCPUProfile()
	path := cpuProfile.file.Name()
	err := cpuProfile.file.Close()
	cpuProfile.file = nil
	log.Infoln("[PPROF] CPU profile written: %s", path)
	return path, err
}
