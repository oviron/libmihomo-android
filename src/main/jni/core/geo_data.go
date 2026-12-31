//go:build android && cgo

package main

import (
	"github.com/metacubex/mihomo/adapter/provider"
	cp "github.com/metacubex/mihomo/constant/provider"
	"github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/tunnel"

	"github.com/flint-proxy/libmihomo-android/geodb"
)

// These handlers run inside the per-action goroutine spawned by invokeAction
// so they do not need their own goroutine wrappers.

func handleSideLoadExternalProvider(providerName string, data []byte, fn func(value string)) {
	runLock.Lock()
	defer runLock.Unlock()
	p, ok := tunnel.Providers()[providerName]
	if !ok || p.VehicleType() == cp.Compatible {
		fn("external provider is not exist")
		return
	}
	psp, ok := p.(*provider.ProxySetProvider)
	if !ok {
		fn("not a proxy provider")
		return
	}
	if _, _, err := psp.SideUpdate(data); err != nil {
		fn(err.Error())
		return
	}
	fn("")
}

// handleUpdateGeoData replaces one database through geodb, which validates
// the download and never opens a missing or damaged file through mihomo.
func handleUpdateGeoData(geoType string, fn func(value string)) {
	runLock.Lock()
	use := geoInUse
	runLock.Unlock()
	if _, err := geodb.Update(geodb.Kind(geoType), use); err != nil {
		log.Warnln("[GEO] update %s failed: %v", geoType, err)
		fn(err.Error())
		return
	}
	fn("")
}

// handleGetCountryCode looks the IP up through geodb's own MMDB reader,
// never mihomo's global one: a missing or damaged MMDB is an error for the
// caller, not an exit of the process.
func handleGetCountryCode(ip string) (string, error) {
	code, err := geodb.CountryCode(ip)
	if err != nil {
		log.Warnln("[GEO] country code lookup failed: %v", err)
	}
	return code, err
}
