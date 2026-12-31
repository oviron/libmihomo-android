package reply

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/flint-proxy/libmihomo-android/configload"
)

// getConfig sends mihomo's RawConfig, full of custom marshalers (ordered
// maps, prefixes, durations); the streaming encoder must give v1's bytes.
func TestEncodeRawConfigMatchesV1(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	profile := `
mode: rule
mixed-port: 7890
lan-allowed-ips: [192.168.0.0/16]
dns:
  enable: true
  nameserver: [1.1.1.1]
  nameserver-policy: {"geosite:cn": 223.5.5.5, "+.example.invalid": [8.8.8.8]}
tun: {enable: true, include-package: [org.example.app]}
proxies:
  - {name: p, type: socks5, server: proxy.example.invalid, port: 1080}
proxy-groups:
  - {name: G, type: select, proxies: [p, DIRECT]}
rules:
  - MATCH,G
`
	if err := os.WriteFile(path, []byte(profile), 0o600); err != nil {
		t.Fatal(err)
	}
	raw, err := configload.ReadRaw(path)
	if err != nil {
		t.Fatal(err)
	}
	want, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Encode("1", "getConfig", CodeSuccess, raw)
	if err != nil {
		t.Fatal(err)
	}
	var d decoded
	if err := json.Unmarshal(got.JSON, &d); err != nil {
		t.Fatal(err)
	}
	if string(d.Data) != string(want) {
		t.Fatalf("RawConfig differs from v1:\n got %.400s\nwant %.400s", d.Data, want)
	}
}
