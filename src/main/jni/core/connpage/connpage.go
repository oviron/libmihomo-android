// Package connpage cuts mihomo's connection snapshot into pages, so a
// consumer with thousands of open connections asks for the part it shows.
// Each call pages a fresh snapshot: connections that open or close between
// two calls move the pages, so a page is consistent only within itself.
package connpage

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/metacubex/mihomo/tunnel/statistic"
)

// Params are the optional paging parameters of getConnections and
// subscribeConnections. Limit 0 means every connection, the full snapshot
// older consumers get. Both are 0..MaxParam.
type Params struct {
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

// MaxParam bounds limit and offset, far above any connection count and
// within int on 32-bit ABIs.
const MaxParam = math.MaxInt32

// Parse reads Params from action data: nothing (older consumers), a JSON
// string or object {"limit":N,"offset":M}, or a bare number as the limit.
func Parse(data any) (Params, error) {
	var p Params
	switch v := data.(type) {
	case nil:
		return p, nil
	case string:
		if v == "" {
			return p, nil
		}
		if err := json.Unmarshal([]byte(v), &p); err != nil {
			return p, fmt.Errorf("connections params: %w", err)
		}
	case float64:
		if v != math.Trunc(v) || v < 0 || v > MaxParam {
			return p, fmt.Errorf("connections params: limit %v is not an integer in 0..%d", v, MaxParam)
		}
		p.Limit = int(v)
	case json.Number:
		n, err := v.Int64()
		if err != nil || n < 0 || n > MaxParam {
			return p, fmt.Errorf("connections params: limit %s is not an integer in 0..%d", v, MaxParam)
		}
		p.Limit = int(n)
	case map[string]any:
		buf, _ := json.Marshal(v)
		if err := json.Unmarshal(buf, &p); err != nil {
			return p, fmt.Errorf("connections params: %w", err)
		}
	default:
		return p, fmt.Errorf("connections params: unsupported %T", data)
	}
	if p.Limit < 0 || p.Offset < 0 || p.Limit > MaxParam || p.Offset > MaxParam {
		return Params{}, fmt.Errorf("connections params: limit and offset must be in 0..%d", MaxParam)
	}
	return p, nil
}

// Page is a snapshot cut to one page. ConnectionsTotal tells a consumer
// how many there are in all; Offset where this page starts.
type Page struct {
	*statistic.Snapshot
	ConnectionsTotal int `json:"connectionsTotal"`
	Offset           int `json:"offset"`
}

// Encode encodes snapshot as before when p has no limit; otherwise the
// page of up to p.Limit connections from p.Offset, most recently started
// first, ties broken by ID so equal start times keep one order.
// snapshot.Connections is reordered and cut.
func Encode(snapshot *statistic.Snapshot, p Params) []byte {
	if p.Limit <= 0 {
		data, _ := json.Marshal(snapshot)
		return data
	}
	total := len(snapshot.Connections)
	slices.SortFunc(snapshot.Connections, func(a, b *statistic.TrackerInfo) int {
		if c := b.Start.Compare(a.Start); c != 0 {
			return c
		}
		return strings.Compare(a.UUID.String(), b.UUID.String())
	})
	start := min(p.Offset, total)
	n := min(p.Limit, total-start) // never start+limit: it can overflow
	snapshot.Connections = snapshot.Connections[start : start+n]
	data, _ := json.Marshal(Page{Snapshot: snapshot, ConnectionsTotal: total, Offset: start})
	return data
}
