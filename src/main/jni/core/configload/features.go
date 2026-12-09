package configload

import (
	"fmt"
	"strings"

	"github.com/metacubex/mihomo/config"
	"github.com/metacubex/mihomo/constant/features"
)

// unsupported refuses a proxy this build cannot dial, naming it, instead
// of a profile that loads and fails on every connection. With the
// no_fake_tcp tag, Hysteria's faketcp transport is compiled out.
//
// Proxies inside providers are parsed by mihomo when the provider loads
// and are not seen here; theirs fails on connect.
func unsupported(raw *config.RawConfig, noFakeTCP bool) error {
	if !noFakeTCP {
		return nil
	}
	for _, p := range raw.Proxy {
		if !strings.EqualFold(str(p["type"]), "hysteria") {
			continue
		}
		// mihomo's NewHysteria lets obfs-protocol override protocol.
		transport := str(p["protocol"])
		if obfs := str(p["obfs-protocol"]); obfs != "" {
			transport = obfs
		}
		if strings.EqualFold(transport, "faketcp") {
			return fmt.Errorf("proxy %q uses Hysteria faketcp, which this build leaves out (it needs root); use udp or wechat-video", str(p["name"]))
		}
	}
	return nil
}

var noFakeTCP = features.NoFakeTCP
