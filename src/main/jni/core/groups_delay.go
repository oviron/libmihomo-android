//go:build android && cgo

package main

import (
	"encoding/json"
	"sync"

	"github.com/flint-proxy/libmihomo-android/grouptest"
	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/common/utils"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
)

// GroupDelay is one measured member, keyed the way the app keys its delays.
type GroupDelay struct {
	Name  string `json:"name"`
	URL   string `json:"url"`
	Value int    `json:"value"`
}

type groupState struct {
	TestURL string `json:"testUrl"`
	Fixed   string `json:"fixed"`
}

// handleTestGroups tests the named groups and their nested groups at once, a
// parent testing a nested group only after it re-picked, and seats each
// unpinned url-test group on its fastest member, skipping the tolerance. Each
// member's delay goes out as a GroupDelayMessage as soon as it is measured,
// and each group's as a whole once it is seated; the reply holds the groups.
func handleTestGroups(names []string, defaultURL string, timeoutMs int) string {
	// Groups live in tunnel.Proxies(); a provider node of the same name must not hide one.
	proxies := tunnel.Proxies()
	groupOf := func(name string) (outboundgroup.ProxyGroup, bool) {
		p, ok := proxies[name]
		if !ok {
			return nil, false
		}
		g, ok := p.Adapter().(outboundgroup.ProxyGroup)
		return g, ok
	}
	children := func(name string) []string {
		g, ok := groupOf(name)
		if !ok {
			return nil
		}
		var out []string
		for _, m := range g.Proxies() {
			if _, ok := groupOf(m.Name()); ok {
				out = append(out, m.Name())
			}
		}
		return out
	}

	urlOf := func(state groupState) string {
		if state.TestURL != "" {
			return state.TestURL
		}
		return defaultURL
	}
	step := func(name string) (string, string, bool) {
		g, ok := groupOf(name)
		if !ok {
			return "", "", false
		}
		return g.Now(), urlOf(stateOf(g)), true
	}

	var mu sync.Mutex
	results := []GroupDelay{}
	grouptest.Run(grouptest.Order(names, children), func(name string, await func(string)) {
		g, ok := groupOf(name)
		if !ok {
			return
		}
		state := stateOf(g)
		url := urlOf(state)
		members := g.Proxies()
		expected, _ := utils.NewUnsignedRanges[uint16](expectedStatusOf(name))
		// Each member reports the moment its test ends, so one dead member's
		// timeout holds back no other result.
		measured := grouptest.Members(members, func(m C.Proxy) int {
			await(m.Name())
			return testProxy(m, url, expected, timeoutMs)
		}, func(m C.Proxy, delay int) {
			sendMessage(Message{Type: GroupDelayMessage, Data: memberDelays(m, url, aliveDelay(m, url, delay), step)})
		})
		// The alive flag is shared with every other test of the same node and
		// URL running now, so it is read again once all are done: seating and
		// the group's final report go by it.
		memberNames := make([]string, len(members))
		delays := make(map[string]int, len(members))
		for i, m := range members {
			memberNames[i] = m.Name()
			delays[m.Name()] = measured[i]
		}
		for _, m := range members {
			if !m.AliveForTestUrl(url) {
				delays[m.Name()] = -1
			}
		}
		if ut, ok := g.(*outboundgroup.URLTest); ok {
			// The pin is read again here: the user may have pinned during the test.
			pickMu.Lock()
			if best, ok := grouptest.Fastest(memberNames, delays); ok && stateOf(g).Fixed == "" {
				grouptest.Seat(ut, best)
			}
			pickMu.Unlock()
		}
		// The whole group once more, after seating: the members first, then
		// the nodes nested groups resolve to, so a nested group's delay wins
		// over its pick's own when both are members.
		found := make([]GroupDelay, 0, 2*len(members))
		for _, m := range members {
			found = append(found, GroupDelay{Name: m.Name(), URL: url, Value: delays[m.Name()]})
		}
		for _, m := range members {
			if leaf, leafURL, ok := grouptest.Leaf(m.Name(), step); ok {
				found = append(found, GroupDelay{Name: leaf, URL: leafURL, Value: delays[m.Name()]})
			}
		}
		mu.Lock()
		results = append(results, found...)
		mu.Unlock()
		sendMessage(Message{Type: GroupDelayMessage, Data: found})
	})
	data, err := json.Marshal(results)
	if err != nil {
		return "[]"
	}
	return string(data)
}

func stateOf(g outboundgroup.ProxyGroup) groupState {
	var state groupState
	if data, err := g.MarshalJSON(); err == nil {
		_ = json.Unmarshal(data, &state)
	}
	return state
}

// aliveDelay is delay, or -1 once the node's alive flag for url is down:
// mihomo picks by that shared flag, which a reply outside expected-status
// clears, so showing and seating by it keeps us in step.
func aliveDelay(m C.Proxy, url string, delay int) int {
	if !m.AliveForTestUrl(url) {
		return -1
	}
	return delay
}

// memberDelays is one member's delay and, for a nested group, the same delay
// for the node it resolves to: that node's tile shows the group's delay, so
// the screen and the pick agree. A nested group is tested after it re-picked.
func memberDelays(m C.Proxy, url string, delay int, step func(string) (string, string, bool)) []GroupDelay {
	out := []GroupDelay{{Name: m.Name(), URL: url, Value: delay}}
	if leaf, leafURL, ok := grouptest.Leaf(m.Name(), step); ok {
		out = append(out, GroupDelay{Name: leaf, URL: leafURL, Value: delay})
	}
	return out
}
