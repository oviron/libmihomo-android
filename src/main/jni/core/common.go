//go:build android && cgo

package main

import (
	b "bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/inbound"
	"github.com/metacubex/mihomo/component/dialer"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/listener"
	"github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/tunnel"

	"github.com/oviron/libmihomo-android/configgen"
	"github.com/oviron/libmihomo-android/configload"
	"github.com/oviron/libmihomo-android/dnsquery"
	"github.com/oviron/libmihomo-android/geodb"
)

// Mihomo profile filename inside the consumer-supplied home directory.
const configFileName = "config.yaml"

// Package-level state shared across goroutines: cgo-export entrypoints and
// the action goroutine all read/write these without holding runLock, so they
// must be atomic.
var (
	currentConfig     *config.Config
	geoInUse          geodb.Use // what currentConfig reads from the geo databases; under runLock
	version           atomic.Int32
	isRunning         atomic.Bool
	isInit            atomic.Bool
	runLock           sync.Mutex
	proxyGroupOrder   []string
	groupExpected     map[string]string
	proxyGroupOrderMu sync.RWMutex
	dnsQueries        = dnsquery.NewLog(500)
	// configGen refuses a late apply; every use holds runLock, so a fence
	// waits for the apply that runs.
	configGen configgen.Gate
)

func updateListeners() {
	if !isRunning.Load() {
		return
	}
	if currentConfig == nil {
		return
	}
	listeners := currentConfig.Listeners
	general := currentConfig.General
	listener.PatchInboundListeners(listeners, tunnel.Tunnel, true)

	allowLan := general.AllowLan
	listener.SetAllowLan(allowLan)
	inbound.SetSkipAuthPrefixes(general.SkipAuthPrefixes)
	inbound.SetAllowedIPs(general.LanAllowedIPs)
	inbound.SetDisAllowedIPs(general.LanDisAllowedIPs)

	bindAddress := general.BindAddress
	listener.SetBindAddress(bindAddress)
	listener.ReCreateHTTP(general.Port, tunnel.Tunnel)
	listener.ReCreateSocks(general.SocksPort, tunnel.Tunnel)
	listener.ReCreateRedir(general.RedirPort, tunnel.Tunnel)
	listener.ReCreateTProxy(general.TProxyPort, tunnel.Tunnel)
	listener.ReCreateMixed(general.MixedPort, tunnel.Tunnel)
	listener.ReCreateShadowSocks(general.ShadowSocksConfig, tunnel.Tunnel)
	listener.ReCreateVmess(general.VmessConfig, tunnel.Tunnel)
	listener.ReCreateTuic(general.TuicServer, tunnel.Tunnel)
}

func defaultSetupParams() *SetupParams {
	return &SetupParams{
		SelectedMap: map[string]string{},
	}
}

func readFile(path string) ([]byte, error) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil, err
	}
	data, err := os.ReadFile(path) // #nosec G304 -- path supplied by consumer, runs in app sandbox
	if err != nil {
		return nil, err
	}

	return data, err
}

// updateConfig changes what runs, so it is numbered like a full apply;
// a stale one changes nothing.
func updateConfig(params *UpdateParams) error {
	runLock.Lock()
	defer runLock.Unlock()
	return configGen.Apply(params.Generation, func() error {
		patchGeneral(params)
		return nil
	})
}

func patchGeneral(params *UpdateParams) {
	general := currentConfig.General
	if params.MixedPort != nil {
		general.MixedPort = *params.MixedPort
	}
	if params.Sniffing != nil {
		general.Sniffing = *params.Sniffing
		tunnel.SetSniffing(general.Sniffing)
	}
	if params.FindProcessMode != nil {
		general.FindProcessMode = *params.FindProcessMode
		tunnel.SetFindProcessMode(general.FindProcessMode)
	}
	if params.TCPConcurrent != nil {
		general.TCPConcurrent = *params.TCPConcurrent
		dialer.SetTcpConcurrent(general.TCPConcurrent)
	}
	if params.Interface != nil {
		general.Interface = *params.Interface
		dialer.DefaultInterface.Store(general.Interface)
	}
	if params.UnifiedDelay != nil {
		general.UnifiedDelay = *params.UnifiedDelay
		adapter.UnifiedDelay.Store(general.UnifiedDelay)
	}
	if params.Mode != nil {
		general.Mode = *params.Mode
		tunnel.SetMode(general.Mode)
	}
	if params.LogLevel != nil {
		general.LogLevel = *params.LogLevel
		log.SetLevel(general.LogLevel)
	}
	if params.IPv6 != nil {
		general.IPv6 = *params.IPv6
		resolver.DisableIPv6 = !general.IPv6
	}
	if params.AllowLan != nil {
		general.AllowLan = *params.AllowLan
		listener.SetAllowLan(general.AllowLan)
	}
	if params.Tun != nil {
		general.Tun.Enable = params.Tun.Enable
		if params.Tun.AutoRoute != nil {
			general.Tun.AutoRoute = *params.Tun.AutoRoute
		}
		if params.Tun.Device != nil {
			general.Tun.Device = *params.Tun.Device
		}
		if params.Tun.RouteAddress != nil {
			general.Tun.RouteAddress = *params.Tun.RouteAddress
		}
		if params.Tun.DNSHijack != nil {
			general.Tun.DNSHijack = *params.Tun.DNSHijack
		}
		if params.Tun.Stack != nil {
			general.Tun.Stack = *params.Tun.Stack
		}
	}

	updateListeners()
}

// applyConfig applies config.yaml through configload.Apply, which parses
// it without touching the running tunnel, fetches the providers it lacks
// and sets the selections before mihomo runs it. On any error what runs
// stays as it was: the live config, its listeners, the group order and the
// geo databases kept up to date. With nothing applied yet (a cold start),
// nothing is applied, so the caller sees the error and starts no tunnel
// (startTUN refuses one without a config). Falling back to mihomo's default
// config instead would route a running tunnel DIRECT. A numbered config no
// newer than what runs, or below the fence, is refused before it is read.
func applyConfig(params *SetupParams) error {
	runLock.Lock()
	defer runLock.Unlock()
	err := configGen.Apply(params.Generation, func() error {
		configPath := filepath.Join(C.Path.HomeDir(), configFileName)
		profile, err := configload.Apply(configPath, params.SelectedMap)
		if err != nil {
			return err
		}
		currentConfig = profile.Config
		geoInUse = profile.Geo
		publishProxyGroupOrder(profile.GroupOrder, profile.GroupExpected)
		startGeoUpdater()
		dnsquery.Install(dnsQueries)
		return nil
	})
	if err != nil {
		log.Errorln("[Config] %s not applied, keeping the running config: %v", configFileName, err)
	}
	return err
}

// Keep last good order on empty: UI falls back to alphabetical otherwise.
func publishProxyGroupOrder(order []string, expected map[string]string) {
	if len(order) == 0 {
		return
	}
	proxyGroupOrderMu.Lock()
	proxyGroupOrder = order
	groupExpected = expected
	proxyGroupOrderMu.Unlock()
}

// expectedStatusOf comes from the config: a select group's JSON leaves it out.
func expectedStatusOf(group string) string {
	proxyGroupOrderMu.RLock()
	defer proxyGroupOrderMu.RUnlock()
	return groupExpected[group]
}

func queryProxyGroupOrder() string {
	proxyGroupOrderMu.RLock()
	defer proxyGroupOrderMu.RUnlock()
	data, _ := json.Marshal(proxyGroupOrder)
	return string(data)
}

// UnmarshalJson decodes with UseNumber so large integers from Dart (timeout
// in ms, ports, etc.) keep precision instead of being converted to float64.
func UnmarshalJson(data []byte, v any) error {
	decoder := json.NewDecoder(b.NewReader(data))
	decoder.UseNumber()
	return decoder.Decode(v)
}
