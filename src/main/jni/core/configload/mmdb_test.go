package configload

// countryMMDB is a minimal sing-geoip MaxMind DB answering "cn" for every
// IPv4 address (one tree node, both halves to the same record).
func countryMMDB() []byte {
	const nodeCount = 1
	record := []byte{2<<5 | 2, 'c', 'n'}
	ptr := uint32(nodeCount + 16)
	out := []byte{byte(ptr >> 16), byte(ptr >> 8), byte(ptr), byte(ptr >> 16), byte(ptr >> 8), byte(ptr)}
	out = append(out, make([]byte, 16)...)
	out = append(out, record...)
	out = append(out, "\xAB\xCD\xEFMaxMind.com"...)
	str := func(s string) []byte { return append([]byte{byte(2<<5 | len(s))}, s...) }
	u16 := func(v byte) []byte { return []byte{5<<5 | 1, v} }
	out = append(out, 7<<5|5)
	for _, kv := range [][2][]byte{
		{str("binary_format_major_version"), u16(2)},
		{str("database_type"), str("sing-geoip")},
		{str("ip_version"), u16(4)},
		{str("node_count"), {6<<5 | 1, nodeCount}},
		{str("record_size"), u16(24)},
	} {
		out = append(out, kv[0]...)
		out = append(out, kv[1]...)
	}
	return out
}
