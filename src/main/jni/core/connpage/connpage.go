// Package connpage cuts mihomo's connection snapshot into pages, so a
// consumer with thousands of open connections asks for the part it shows.
package connpage

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/metacubex/mihomo/tunnel/statistic"
)

// Params are the optional paging parameters of getConnections and
// subscribeConnections. Limit <= 0 means every connection, the full
// snapshot older consumers get.
type Params struct {
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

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
		p.Limit = int(v)
	case json.Number:
		n, err := v.Int64()
		if err != nil {
			return p, fmt.Errorf("connections params: %w", err)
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
	if p.Limit < 0 || p.Offset < 0 {
		return p, fmt.Errorf("connections params: negative limit or offset")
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
// page of p.Limit connections from p.Offset, most recently started first.
// snapshot.Connections is reordered and cut.
func Encode(snapshot *statistic.Snapshot, p Params) []byte {
	if p.Limit <= 0 {
		data, _ := json.Marshal(snapshot)
		return data
	}
	total := len(snapshot.Connections)
	slices.SortFunc(snapshot.Connections, func(a, b *statistic.TrackerInfo) int {
		return b.Start.Compare(a.Start)
	})
	start := min(p.Offset, total)
	end := min(start+p.Limit, total)
	snapshot.Connections = snapshot.Connections[start:end]
	data, _ := json.Marshal(Page{Snapshot: snapshot, ConnectionsTotal: total, Offset: start})
	return data
}
