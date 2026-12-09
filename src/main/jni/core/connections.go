//go:build android && cgo

package main

import (
	"context"
	"encoding/json"
	"slices"
	"sync"
	"time"

	"github.com/metacubex/mihomo/tunnel/statistic"
)

const connectionsTickInterval = time.Second

var (
	connectionsMu     sync.Mutex
	connectionsCancel context.CancelFunc
	connectionsDone   chan struct{}
)

// limitedSnapshot adds the number of open connections to a snapshot cut to
// a limit, so a consumer can tell how many it was not sent.
type limitedSnapshot struct {
	*statistic.Snapshot
	ConnectionsTotal int `json:"connectionsTotal"`
}

// connectionsJSON encodes the connection snapshot. limit <= 0 sends every
// connection in mihomo's shape, as before; a positive limit keeps the most
// recently started ones and adds connectionsTotal.
func connectionsJSON(limit int) []byte {
	snapshot := statistic.DefaultManager.Snapshot()
	var data []byte
	if limit > 0 && len(snapshot.Connections) > limit {
		total := len(snapshot.Connections)
		slices.SortFunc(snapshot.Connections, func(a, b *statistic.TrackerInfo) int {
			return b.Start.Compare(a.Start)
		})
		snapshot.Connections = snapshot.Connections[:limit]
		data, _ = json.Marshal(limitedSnapshot{Snapshot: snapshot, ConnectionsTotal: total})
	} else if limit > 0 {
		data, _ = json.Marshal(limitedSnapshot{Snapshot: snapshot, ConnectionsTotal: len(snapshot.Connections)})
	} else {
		data, _ = json.Marshal(snapshot)
	}
	return data
}

func handleGetConnections(limit int) string {
	return string(connectionsJSON(limit))
}

// parseConnectionsParams reads the optional {"limit":N} of a connections
// action; no data, as older consumers send, means no limit.
func parseConnectionsParams(data any) (int, error) {
	s, _ := data.(string)
	if s == "" {
		return 0, nil
	}
	var params ConnectionsParams
	if err := json.Unmarshal([]byte(s), &params); err != nil {
		return 0, err
	}
	return params.Limit, nil
}

func handleGetDnsQueries() string {
	data, _ := json.Marshal(dnsQueries.Snapshot())
	return string(data)
}

func handleSubscribeConnections(limit int) {
	connectionsMu.Lock()
	defer connectionsMu.Unlock()
	// Wait for the previous ticker goroutine to fully exit before starting a
	// new one; otherwise two tickers can both emit on the same tick during a
	// re-subscribe race.
	if connectionsCancel != nil {
		connectionsCancel()
		<-connectionsDone
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	connectionsCancel = cancel
	connectionsDone = done
	go func() {
		defer close(done)
		ticker := time.NewTicker(connectionsTickInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				sendMessage(Message{
					Type: ConnectionsMessage,
					Data: json.RawMessage(connectionsJSON(limit)),
				})
			}
		}
	}()
}

func handleUnsubscribeConnections() {
	connectionsMu.Lock()
	defer connectionsMu.Unlock()
	if connectionsCancel != nil {
		connectionsCancel()
		<-connectionsDone
		connectionsCancel = nil
		connectionsDone = nil
	}
}

func handleCloseConnection(id string) bool {
	tracker := statistic.DefaultManager.Get(id)
	if tracker == nil {
		return false
	}
	_ = tracker.Close()
	return true
}

func handleCloseAllConnections() bool {
	statistic.DefaultManager.Range(func(t statistic.Tracker) bool {
		_ = t.Close()
		return true
	})
	return true
}
