package inbounds

import (
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	_ "github.com/metacubex/mihomo/hub/executor" // the parser links to it
)

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port
}

func open(port int) bool {
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), time.Second)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

func parse(t *testing.T, body string) *config.Config {
	t.Helper()
	C.SetHomeDir(t.TempDir())
	cfg, err := config.Parse([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// Every kind of port a profile opens, so a new one of mihomo's that Close
// forgets shows here.
func everyPort(t *testing.T) (*config.Config, map[string]int) {
	t.Helper()
	ports := map[string]int{}
	for _, name := range []string{"port", "socks-port", "mixed-port", "ss", "vmess", "listener", "tunnel"} {
		ports[name] = freePort(t)
	}
	return parse(t, fmt.Sprintf(`
port: %d
socks-port: %d
mixed-port: %d
ss-config: ss://AEAD_CHACHA20_POLY1305:password@127.0.0.1:%d
vmess-config: vmess://1:9d0cb9d0-964f-4ef6-897d-6c6b3ccf9e68@127.0.0.1:%d
listeners:
  - {name: extra, type: mixed, listen: 127.0.0.1, port: %d}
tunnels:
  - {network: [tcp], address: '127.0.0.1:%d', target: 'example.invalid:80', proxy: DIRECT}
rules: ['MATCH,DIRECT']
`, ports["port"], ports["socks-port"], ports["mixed-port"], ports["ss"], ports["vmess"], ports["listener"], ports["tunnel"])), ports
}

func expect(t *testing.T, ports map[string]int, want bool) {
	t.Helper()
	for name, port := range ports {
		if got := open(port); got != want {
			t.Errorf("%s: open = %v, want %v", name, got, want)
		}
	}
}

func TestCloseClosesEveryPortAndOpenBringsThemBack(t *testing.T) {
	cfg, ports := everyPort(t)
	t.Cleanup(Close)
	Open(cfg)
	expect(t, ports, true)
	Open(cfg)
	expect(t, ports, true)
	Close()
	expect(t, ports, false)
	Close()
	Open(cfg)
	expect(t, ports, true)
}

func TestAClosedPortIsFreeForAnotherProgram(t *testing.T) {
	port := freePort(t)
	t.Cleanup(Close)
	Open(parse(t, fmt.Sprintf("mixed-port: %d\n", port)))
	Close()
	tcp, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	_ = tcp.Close()
	udp, err := net.ListenPacket("udp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	_ = udp.Close()
}

func TestWithoutAsksForNoPortAndLeavesTheConfig(t *testing.T) {
	cfg, ports := everyPort(t)
	t.Cleanup(Close)
	closed := Without(cfg)
	Open(closed)
	expect(t, ports, false)
	if len(closed.Rules) != len(cfg.Rules) || closed.General.Mode != cfg.General.Mode {
		t.Error("more than the ports went")
	}
	Open(cfg)
	expect(t, ports, true)
}
