package connpage

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/metacubex/mihomo/tunnel/statistic"
)

func TestParse(t *testing.T) {
	cases := []struct {
		data any
		want Params
		ok   bool
	}{
		{nil, Params{}, true},
		{"", Params{}, true},
		{`{"limit":50,"offset":100}`, Params{50, 100}, true},
		{map[string]any{"limit": float64(20)}, Params{Limit: 20}, true},
		{float64(30), Params{Limit: 30}, true},
		{json.Number("40"), Params{Limit: 40}, true},
		{`{"limit":-1}`, Params{}, false},
		{`not json`, Params{}, false},
		{true, Params{}, false},
	}
	for _, c := range cases {
		got, err := Parse(c.data)
		if (err == nil) != c.ok || (c.ok && got != c.want) {
			t.Errorf("Parse(%#v) = %+v, %v; want %+v ok=%v", c.data, got, err, c.want, c.ok)
		}
	}
}

func snapshot(n int) *statistic.Snapshot {
	s := &statistic.Snapshot{}
	base := time.Unix(1_700_000_000, 0)
	for i := range n {
		s.Connections = append(s.Connections, &statistic.TrackerInfo{Start: base.Add(time.Duration(i) * time.Second), Rule: string(rune('a' + i))})
	}
	return s
}

func TestEncodePages(t *testing.T) {
	var full struct {
		Connections []json.RawMessage `json:"connections"`
		Total       *int              `json:"connectionsTotal"`
	}
	if err := json.Unmarshal(Encode(snapshot(5), Params{}), &full); err != nil {
		t.Fatal(err)
	}
	if len(full.Connections) != 5 || full.Total != nil {
		t.Fatalf("no limit: %d connections, total %v; want all, no total", len(full.Connections), full.Total)
	}

	var page struct {
		Connections []struct {
			Rule string `json:"rule"`
		} `json:"connections"`
		Total  int `json:"connectionsTotal"`
		Offset int `json:"offset"`
	}
	if err := json.Unmarshal(Encode(snapshot(5), Params{Limit: 2, Offset: 1}), &page); err != nil {
		t.Fatal(err)
	}
	// Newest first: e d c b a; offset 1, limit 2 → d c.
	if page.Total != 5 || page.Offset != 1 || len(page.Connections) != 2 ||
		page.Connections[0].Rule != "d" || page.Connections[1].Rule != "c" {
		t.Fatalf("page = %+v", page)
	}
	if err := json.Unmarshal(Encode(snapshot(3), Params{Limit: 2, Offset: 10}), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Connections) != 0 || page.Offset != 3 || page.Total != 3 {
		t.Fatalf("past the end = %+v", page)
	}
}
