//go:build android && cgo

package main

import (
	"encoding/json"
	"runtime"
	"runtime/debug"

	"github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/log"
)

// maxMemoryLimitMB bounds memory-limit-mb (64 GiB), far above any phone
// and far below where the shift to bytes could overflow.
const maxMemoryLimitMB = 64 << 10

func handleInitClash(paramsString string) bool {
	runLock.Lock()
	defer runLock.Unlock()
	var params = InitParams{}
	if err := json.Unmarshal([]byte(paramsString), &params); err != nil {
		return false
	}
	// #nosec G115 -- Android Build.VERSION.SDK_INT is single-digit-decade int.
	version.Store(int32(params.Version))
	constant.SetHomeDir(params.HomeDir)
	switch mb := params.MemoryLimitMB; {
	case mb == 0:
	case mb < 0 || mb > maxMemoryLimitMB:
		log.Warnln("[APP] memory-limit-mb %d ignored: outside 1..%d", mb, maxMemoryLimitMB)
	default:
		debug.SetMemoryLimit(int64(mb) << 20)
		log.Infoln("[APP] Go memory limit set to %d MiB", mb)
	}
	isInit.Store(true)
	return true
}

func handleGetIsInit() bool {
	return isInit.Load()
}

func handleForceGC() {
	log.Infoln("[APP] request force GC")
	runtime.GC()
	debug.FreeOSMemory()
}
