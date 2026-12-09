//go:build android && cgo

// Package tun builds a sing-tun listener over the file descriptor supplied by
// Android's VpnService.Builder. Adapted from MetaCubeX/ClashMetaForAndroid
// (GPL-3.0). AutoRoute is forced false because the actual route is configured
// by VpnService.Builder, not mihomo.
package tun

import (
	"io"
	"net"
	"net/netip"
	"strings"

	"github.com/metacubex/mihomo/constant"
	LC "github.com/metacubex/mihomo/listener/config"
	"github.com/metacubex/mihomo/listener/sing_tun"
	"github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/tunnel"
	"golang.org/x/sys/unix"
)

// Fallback tun MTU when the caller passes mtu <= 0. Builder caps at 65535.
const tunMTU = 9000

// Start builds a sing_tun listener from the address/dns/stack inputs supplied
// by the Android VpnService.Builder side. Caller chooses the device name —
// it surfaces as the interface label inside mihomo logs and metrics. Returns
// an io.Closer so consumers do not have to import sing_tun directly.
//
// Start owns fd from the call on: on success the listener holds it, on any
// error it is closed, so the caller never has to.
func Start(fd int, device, stack, address, dns string, mtu int) (io.Closer, error) {
	listener, err := start(fd, device, stack, address, dns, mtu)
	if err != nil {
		_ = unix.Close(fd)
		return nil, err
	}
	return listener, nil
}

// start hands sing-tun a duplicate of fd, so whether or not sing-tun closed
// what it was given on a failure, the caller's fd is still its own to
// close. A duplicate left open is closed only while it is still the same
// file as fd, never a descriptor reused by someone else.
func start(fd int, device, stack, address, dns string, mtu int) (io.Closer, error) {
	var prefix4 []netip.Prefix
	var prefix6 []netip.Prefix
	tunStack, ok := constant.StackTypeMapping[strings.ToLower(stack)]
	if !ok {
		tunStack = constant.TunSystem
	}
	for _, a := range strings.Split(address, ",") {
		a = strings.TrimSpace(a)
		if len(a) == 0 {
			continue
		}
		prefix, err := netip.ParsePrefix(a)
		if err != nil {
			return nil, err
		}
		if prefix.Addr().Is4() {
			prefix4 = append(prefix4, prefix)
		} else {
			prefix6 = append(prefix6, prefix)
		}
	}

	var dnsHijack []string
	for _, d := range strings.Split(dns, ",") {
		d = strings.TrimSpace(d)
		if len(d) == 0 {
			continue
		}
		dnsHijack = append(dnsHijack, net.JoinHostPort(d, "53"))
	}

	eff := mtu
	if eff <= 0 {
		eff = tunMTU
	}
	mtu32 := uint32(eff) //nolint:gosec // G115: eff is guarded > 0 and a small MTU
	options := LC.Tun{
		Enable:              true,
		Device:              device,
		Stack:               tunStack,
		DNSHijack:           dnsHijack,
		AutoRoute:           false,
		AutoDetectInterface: false,
		Inet4Address:        prefix4,
		Inet6Address:        prefix6,
		MTU:                 mtu32,
	}

	dup, err := unix.Dup(fd)
	if err != nil {
		return nil, err
	}
	options.FileDescriptor = dup
	listener, err := sing_tun.New(options, tunnel.Tunnel)
	if err != nil {
		if sameFile(dup, fd) {
			_ = unix.Close(dup)
		}
		return nil, err
	}
	_ = unix.Close(fd)
	log.Infoln("TUN started: device=%s addresses=%s stack=%s", device, address, tunStack)
	return listener, nil
}

func sameFile(a, b int) bool {
	var sa, sb unix.Stat_t
	if unix.Fstat(a, &sa) != nil || unix.Fstat(b, &sb) != nil {
		return false
	}
	return sa.Dev == sb.Dev && sa.Ino == sb.Ino
}
