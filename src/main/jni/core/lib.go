//go:build android && cgo

package main

/*
#include <stdlib.h>
*/
import "C"

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/metacubex/mihomo/component/dialer"
	"github.com/metacubex/mihomo/component/process"
	"github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/log"
	"github.com/oviron/libmihomo-android/platform"
	"github.com/oviron/libmihomo-android/reply"
	t "github.com/oviron/libmihomo-android/tun"
	"golang.org/x/sync/semaphore"
)

// Semaphore weight=full = exclusive critical section; weight=1 = shared hot path.
const (
	tunSemCapacity = 4
	tunSemFullLock = tunSemCapacity
)

func main() {}

var (
	eventListener   unsafe.Pointer
	eventListenerMu sync.RWMutex
)

// TunHandler owns one TUN listener and one JNI global ref (callback).
// Concurrency fence: clear() acquires weight=full while hot paths take
// weight=1, so a `closed` check after Acquire is race-free. Always close().
type TunHandler struct {
	listener io.Closer
	callback unsafe.Pointer
	closed   bool

	limit *semaphore.Weighted
}

// errNoConfig refuses a tunnel with no config applied: mihomo's tunnel
// with no rules sends everything DIRECT.
var errNoConfig = errors.New("no config applied: set up a config before starting the TUN")

// errNoTunFd refuses a start without a TUN to run on. A core without a TUN
// (ports only) is the startListener action, asked for by name.
var errNoTunFd = errors.New("no TUN file descriptor; use the startListener action for a core without a TUN")

func (th *TunHandler) start(fd int, device, stack, address, dns string, mtu int) error {
	runLock.Lock()
	defer runLock.Unlock()
	_ = th.limit.Acquire(context.Background(), tunSemFullLock)
	defer th.limit.Release(tunSemFullLock)
	if currentConfig == nil {
		_ = syscall.Close(fd)
		th.clear()
		return errNoConfig
	}
	th.initHook()
	listener, err := t.Start(fd, device, stack, address, dns, mtu)
	if err != nil {
		th.clear()
		return fmt.Errorf("TUN start failed: %w", err)
	}
	th.listener = listener
	return nil
}

func (th *TunHandler) close() {
	_ = th.limit.Acquire(context.Background(), tunSemFullLock)
	defer th.limit.Release(tunSemFullLock)
	th.clear()
}

func (th *TunHandler) clear() {
	th.closed = true
	th.removeHook()
	if th.listener != nil {
		_ = th.listener.Close()
		th.listener = nil
	}
	if th.callback != nil {
		releaseObject(th.callback)
		th.callback = nil
	}
}

func (th *TunHandler) handleProtect(fd int) {
	_ = th.limit.Acquire(context.Background(), 1)
	defer th.limit.Release(1)
	if th.closed {
		return
	}
	protect(th.callback, fd)
}

func (th *TunHandler) handleResolveProcess(source, target net.Addr) string {
	_ = th.limit.Acquire(context.Background(), 1)
	defer th.limit.Release(1)
	if th.closed {
		return ""
	}
	var protocol int
	uid := -1
	switch source.Network() {
	case "udp", "udp4", "udp6":
		protocol = syscall.IPPROTO_UDP
	case "tcp", "tcp4", "tcp6":
		protocol = syscall.IPPROTO_TCP
	}
	if version.Load() < 29 {
		uid = platform.QuerySocketUidFromProcFs(source, target)
	}
	return resolveProcess(th.callback, protocol, source.String(), target.String(), uid)
}

func (th *TunHandler) initHook() {
	dialer.DefaultSocketHook = func(network, address string, conn syscall.RawConn) error {
		if platform.ShouldBlockConnection() {
			return errBlocked
		}
		return conn.Control(func(fd uintptr) {
			tunHandler.handleProtect(int(fd))
		})
	}
	process.DefaultPackageNameResolver = func(metadata *constant.Metadata) (string, error) {
		src, dst := metadata.RawSrcAddr, metadata.RawDstAddr
		if src == nil || dst == nil {
			return "", process.ErrInvalidNetwork
		}
		result := tunHandler.handleResolveProcess(src, dst)
		if parts := strings.SplitN(result, "\n", 2); len(parts) == 2 {
			if uid, err := strconv.ParseUint(parts[0], 10, 32); err == nil {
				metadata.Uid = uint32(uid)
			}
			return parts[1], nil
		}
		return result, nil
	}
}

func (th *TunHandler) removeHook() {
	dialer.DefaultSocketHook = nil
	process.DefaultPackageNameResolver = nil
}

var (
	tunLock    sync.Mutex
	errBlocked = errors.New("blocked")
	tunHandler *TunHandler
)

// stopTunLocked tears down the active TunHandler; caller must hold tunLock.
func stopTunLocked() {
	if tunHandler != nil {
		tunHandler.close()
	}
}

func handleStopTun() {
	tunLock.Lock()
	defer tunLock.Unlock()
	stopTunLocked()
}

// handleStartTun replaces the running TUN, if any, with one on fd. The old
// one is closed first: Android hands over a new interface and the two
// cannot share the tunnel. A failure leaves no TUN, closes fd and returns
// the reason.
func handleStartTun(callback unsafe.Pointer, fd int, device, stack, address, dns string, mtu int) error {
	tunLock.Lock()
	defer tunLock.Unlock()
	stopTunLocked()
	if fd <= 0 {
		// JNI glue always wraps the callback with new_global before invoking
		// us; release here so the global ref does not leak.
		releaseObject(callback)
		return errNoTunFd
	}
	tunHandler = &TunHandler{
		callback: callback,
		limit:    semaphore.NewWeighted(tunSemCapacity),
	}
	if err := tunHandler.start(fd, device, stack, address, dns, mtu); err != nil {
		log.Errorln("[TUN] %v", err)
		return err
	}
	return nil
}

func handleUpdateDns(value string) {
	go func() {
		log.Infoln("[DNS] updateDns %s", value)
		dns.UpdateSystemDNS(strings.Split(value, ","))
		dns.FlushCacheWithDefaultResolver()
	}()
}

// send forwards the result to the C callback and releases the JNI global ref
// when this is not the message-listener channel. The release is deferred so
// an encoding failure does not leak the global ref. A caller waiting for a
// reply that cannot be encoded gets an error instead of no answer.
func (result *ActionResult) send() {
	if result.Method != messageMethod {
		defer releaseObject(result.callback)
	}
	data, err := result.encode()
	if err != nil {
		log.Warnln("[Bridge] %s reply not sent: %v", result.Method, err)
		if result.Method == messageMethod {
			return
		}
		result.Code, result.Data = reply.CodeError, err.Error()
		if data, err = result.encode(); err != nil {
			return
		}
	}
	// The bytes are not touched again, so they back the string as they are;
	// invokeResult copies them into C memory.
	invokeResult(result.callback, unsafe.String(unsafe.SliceData(data), len(data)))
}

//export invokeAction
func invokeAction(callback unsafe.Pointer, paramsChar *C.char) {
	params := takeCString(paramsChar)
	var action = &Action{}
	err := json.Unmarshal([]byte(params), action)
	if err != nil {
		// No id or method to answer to; the callback is given back all the same.
		result := ActionResult{callback: callback}
		result.error(err.Error())
		return
	}
	result := ActionResult{
		Id:       action.Id,
		Method:   action.Method,
		callback: callback,
	}
	go handleAction(action, result)
}

// Starts the TUN listener bound to the given file descriptor from Android
// VpnService.Builder. `device` becomes the interface label inside mihomo logs
// and metrics. `stack` is "system" | "gvisor" | "mixed" | "mips". `address` is a
// comma-separated CIDR list (IPv4/IPv6). `dns` is a comma-separated host list
// hijacked to port 53. `mtu` is the tun MTU (<=0 falls back to the default).
// The TUN is refused while no config is applied. Returns "" once the TUN
// runs, otherwise why it does not; fd is then closed. The caller frees the
// returned C string via free_string.
//
//export startTUN
func startTUN(callback unsafe.Pointer, fd C.int, deviceChar, stackChar, addressChar, dnsChar *C.char, mtu C.int) *C.char {
	err := handleStartTun(callback, int(fd), takeCString(deviceChar), takeCString(stackChar), takeCString(addressChar), takeCString(dnsChar), int(mtu))
	if err != nil {
		return C.CString(err.Error())
	}
	if !isRunning.Load() {
		handleStartListener()
	} else {
		handleResetConnections()
	}
	return C.CString("")
}

//export quickSetup
func quickSetup(callback unsafe.Pointer, initParamsChar *C.char, setupParamsChar *C.char) {
	go func() {
		defer releaseObject(callback)
		initParamsString := takeCString(initParamsChar)
		setupParamsString := takeCString(setupParamsChar)
		if message := staleSetup(setupParamsString); message != "" {
			invokeResult(callback, message)
			return
		}
		if !handleInitClash(initParamsString) {
			invokeResult(callback, "init failed")
			return
		}
		// updateListeners inside applyConfig gates on isRunning, so set it
		// before handleSetupConfig. On failure the running config, if any,
		// still runs, so restore what it was rather than stop the listeners.
		wasRunning := isRunning.Swap(true)
		message := handleSetupConfig([]byte(setupParamsString))
		if message != "" {
			isRunning.Store(wasRunning)
		}
		invokeResult(callback, message)
	}()
}

//export setEventListener
func setEventListener(listener unsafe.Pointer) {
	eventListenerMu.Lock()
	old := eventListener
	eventListener = listener
	eventListenerMu.Unlock()
	if old != nil {
		releaseObject(old)
	}
}

// getTraffic returns a C string the caller must free via free_string.
//
//export getTraffic
func getTraffic() *C.char {
	return C.CString(handleGetTraffic())
}

// getTotalTraffic returns a C string the caller must free via free_string.
//
//export getTotalTraffic
func getTotalTraffic() *C.char {
	return C.CString(handleGetTotalTraffic())
}

func sendMessage(message Message) {
	eventListenerMu.RLock()
	defer eventListenerMu.RUnlock()
	if eventListener == nil {
		return
	}
	result := ActionResult{
		Method:   messageMethod,
		callback: eventListener,
		Data:     message,
	}
	result.send()
}

//export stopTun
func stopTun() {
	handleStopTun()
	if isRunning.Load() {
		handleStopListener()
	}
}

//export suspend
func suspend(suspended bool) {
	handleSuspend(suspended)
}

//export forceGC
func forceGC() {
	handleForceGC()
}

//export updateDns
func updateDns(s *C.char) {
	handleUpdateDns(takeCString(s))
}

// Returns an integer identifying the JNI/bridge API surface. Bumped on
// breaking changes. Consumers can check at runtime to detect mismatched
// libclash.so + Kotlin stub pairings.
//
//export bridgeABI
func bridgeABI() C.int {
	return 4
}
