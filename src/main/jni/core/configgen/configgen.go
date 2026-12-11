// Package configgen keeps a config apply that arrives late from replacing a
// newer one. A front end numbers every config it hands the core with a
// rising generation; the core runs one only if it is newer than what it
// runs, and a fence lets the front end settle an apply whose answer it
// lost: after the fence, that apply either already ran or never will.
//
// Generation 0 is a front end that does not number its configs: it applies
// as before and is never refused.
package configgen

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"
)

// Gate holds the generation the core runs and the fence. Its lock is held
// for the whole apply, so a fence answers only once a running apply ended.
type Gate struct {
	mu      sync.Mutex
	applied int64 // the config the core runs; 0 for none or unnumbered
	fence   int64 // numbered applies below it are refused
}

// StaleError refuses an apply older than what runs or than the fence.
// Its message starts with "stale generation ", so a front end that reads
// only the reply text can tell it from a config that failed.
type StaleError struct {
	Generation int64
	Bound      int64 // the generation applied, or the fence
	Fenced     bool
}

func (e *StaleError) Error() string {
	if e.Fenced {
		return fmt.Sprintf("stale generation %d < %d (fenced)", e.Generation, e.Bound)
	}
	return fmt.Sprintf("stale generation %d ≤ %d", e.Generation, e.Bound)
}

// check is the rule; callers hold mu.
func (g *Gate) check(gen int64) error {
	switch {
	case gen < 0:
		return fmt.Errorf("invalid generation %d", gen)
	case gen == 0:
		return nil
	case gen < g.fence:
		return &StaleError{Generation: gen, Bound: g.fence, Fenced: true}
	case g.applied > 0 && gen <= g.applied:
		return &StaleError{Generation: gen, Bound: g.applied}
	}
	return nil
}

// Apply runs apply only if gen may replace what runs, and records gen once
// it succeeded. A refused apply never runs; a failed one records nothing,
// so the same generation can be sent again. An unnumbered apply (0)
// records 0: the core no longer knows which numbered config it runs.
func (g *Gate) Apply(gen int64, apply func() error) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := g.check(gen); err != nil {
		return err
	}
	if err := apply(); err != nil {
		return err
	}
	g.applied = gen
	return nil
}

// Check tells whether gen would be refused now, for a caller that wants to
// skip work before an apply; only Apply decides.
func (g *Gate) Check(gen int64) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.check(gen)
}

// Fence refuses every numbered apply below gen from now on and answers the
// generation the core runs. A fence only rises; 0 just reads.
func (g *Gate) Fence(gen int64) (applied int64, err error) {
	if gen < 0 {
		return 0, fmt.Errorf("invalid generation %d", gen)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.fence = max(g.fence, gen)
	return g.applied, nil
}

// Applied is the generation the core runs, 0 for none or unnumbered.
func (g *Gate) Applied() int64 {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.applied
}

// FenceReply is fenceConfig's answer.
type FenceReply struct {
	Applied int64 `json:"applied"`
}

// ParseFence reads fenceConfig's data, {"generation": G} as a JSON string
// or object. An object arrives with its number as a float64, exact up to
// 2^53.
func ParseFence(data any) (int64, error) {
	var buf []byte
	switch v := data.(type) {
	case string:
		buf = []byte(v)
	case map[string]any:
		buf, _ = json.Marshal(v)
	default:
		return 0, fmt.Errorf("fence params: unsupported %T", data)
	}
	var p struct {
		Generation *int64 `json:"generation"`
	}
	if err := json.Unmarshal(buf, &p); err != nil {
		return 0, fmt.Errorf("fence params: %w", err)
	}
	if p.Generation == nil {
		return 0, errors.New("fence params: no generation")
	}
	if *p.Generation < 0 {
		return 0, fmt.Errorf("fence params: invalid generation %d", *p.Generation)
	}
	return *p.Generation, nil
}
