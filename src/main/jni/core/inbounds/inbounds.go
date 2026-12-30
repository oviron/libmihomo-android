// Package inbounds opens and closes every port a config serves a proxy on: a
// stopped core serves nobody, and mihomo itself closes only the TUN
// (listener.Cleanup). dns.listen is no such port: the resolver answers on it
// as long as a config is in force, in Concord too. Callers serialize it with every other change of the
// running config.
package inbounds

import (
	"github.com/metacubex/mihomo/adapter/inbound"
	"github.com/metacubex/mihomo/config"
	LC "github.com/metacubex/mihomo/listener/config"

	"github.com/metacubex/mihomo/listener"
	"github.com/metacubex/mihomo/tunnel"
)

// Open opens what cfg asks for, moves what another config left elsewhere and
// closes the rest, as mihomo does when it applies a config.
func Open(cfg *config.Config) {
	general := cfg.General
	listener.SetAllowLan(general.AllowLan)
	inbound.SetSkipAuthPrefixes(general.SkipAuthPrefixes)
	inbound.SetAllowedIPs(general.LanAllowedIPs)
	inbound.SetDisAllowedIPs(general.LanDisAllowedIPs)
	listener.SetBindAddress(general.BindAddress)
	listener.PatchInboundListeners(cfg.Listeners, tunnel.Tunnel, true)
	recreate(general.Inbound)
	listener.PatchTunnel(cfg.Tunnels, tunnel.Tunnel)
}

// Close closes every port. Connections already open go on.
func Close() {
	listener.PatchInboundListeners(nil, tunnel.Tunnel, true)
	recreate(config.Inbound{})
	listener.PatchTunnel(nil, tunnel.Tunnel)
}

func recreate(in config.Inbound) {
	listener.ReCreateHTTP(in.Port, tunnel.Tunnel)
	listener.ReCreateSocks(in.SocksPort, tunnel.Tunnel)
	listener.ReCreateRedir(in.RedirPort, tunnel.Tunnel)
	listener.ReCreateTProxy(in.TProxyPort, tunnel.Tunnel)
	listener.ReCreateMixed(in.MixedPort, tunnel.Tunnel)
	listener.ReCreateShadowSocks(in.ShadowSocksConfig, tunnel.Tunnel)
	listener.ReCreateVmess(in.VmessConfig, tunnel.Tunnel)
	listener.ReCreateTuic(in.TuicServer, tunnel.Tunnel)
}

// Without is cfg asking for no port; cfg itself stays as it is, for the start
// that opens them.
func Without(cfg *config.Config) *config.Config {
	closed, general := *cfg, *cfg.General
	general.Port, general.SocksPort, general.MixedPort = 0, 0, 0
	general.RedirPort, general.TProxyPort = 0, 0
	general.ShadowSocksConfig, general.VmessConfig = "", ""
	general.TuicServer = LC.TuicServer{}
	closed.General, closed.Listeners, closed.Tunnels = &general, nil, nil
	return &closed
}
