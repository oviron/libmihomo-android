package geodb

import (
	"bytes"
	"encoding/binary"
	"sort"
)

// testMMDB builds an IPv4 MaxMind DB with one tree node: 0.0.0.0/1 (where
// 8.8.8.8 and 1.1.1.1 are) maps to low, 128.0.0.0/1 to high.
func testMMDB(databaseType string, low, high []byte) []byte {
	const nodeCount = 1
	var tree [6]byte
	put24 := func(b []byte, v uint32) { b[0], b[1], b[2] = byte(v>>16), byte(v>>8), byte(v) }
	put24(tree[0:3], nodeCount+16+0)
	put24(tree[3:6], nodeCount+16+uint32(len(low)))

	var out bytes.Buffer
	out.Write(tree[:])
	out.Write(make([]byte, 16))
	out.Write(low)
	out.Write(high)
	out.WriteString("\xAB\xCD\xEFMaxMind.com")
	out.Write(encMap(map[string][]byte{
		"node_count":                  encUint(6, nodeCount),
		"record_size":                 encUint(5, 24),
		"ip_version":                  encUint(5, 4),
		"database_type":               encString(databaseType),
		"binary_format_major_version": encUint(5, 2),
		"binary_format_minor_version": encUint(5, 0),
	}))
	return out.Bytes()
}

func encString(s string) []byte {
	if len(s) < 29 {
		return append([]byte{byte(2<<5 | len(s))}, s...)
	}
	return append([]byte{2<<5 | 29, byte(len(s) - 29)}, s...) // up to 284 bytes
}

// encUint encodes a uint16 (typ 5) or uint32 (typ 6) in as few bytes as it needs.
func encUint(typ byte, v uint32) []byte {
	var buf [4]byte
	binary.BigEndian.PutUint32(buf[:], v)
	b := bytes.TrimLeft(buf[:], "\x00")
	return append([]byte{typ<<5 | byte(len(b))}, b...)
}

func encMap(m map[string][]byte) []byte {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := []byte{byte(7<<5 | len(m))}
	for _, k := range keys {
		out = append(out, encString(k)...)
		out = append(out, m[k]...)
	}
	return out
}

// singDB is a sing-geoip database answering code for 8.8.8.8.
func singDB(code string) []byte {
	return testMMDB("sing-geoip", encString(code), encString("cn"))
}
