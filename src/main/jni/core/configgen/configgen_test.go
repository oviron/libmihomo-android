package configgen

import (
	"errors"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var errParse = errors.New("parse failed")

func apply(g *Gate, gen int64) error {
	return g.Apply(gen, func() error { return nil })
}

func wantStale(t *testing.T, err error, msg string) {
	t.Helper()
	var stale *StaleError
	if !errors.As(err, &stale) {
		t.Fatalf("got %v, want a StaleError", err)
	}
	if err.Error() != msg {
		t.Fatalf("got %q, want %q", err.Error(), msg)
	}
}

func TestApplyRecordsAndRefusesOlder(t *testing.T) {
	var g Gate
	if err := apply(&g, 3); err != nil {
		t.Fatal(err)
	}
	if got := g.Applied(); got != 3 {
		t.Fatalf("applied %d, want 3", got)
	}
	wantStale(t, apply(&g, 3), "stale generation 3 ≤ 3")
	wantStale(t, apply(&g, 2), "stale generation 2 ≤ 3")
	if err := apply(&g, 7); err != nil {
		t.Fatal(err)
	}
	if got := g.Applied(); got != 7 {
		t.Fatalf("applied %d, want 7", got)
	}
}

func TestRefusalDoesNotRunTheApply(t *testing.T) {
	var g Gate
	_ = apply(&g, 5)
	ran := false
	err := g.Apply(4, func() error { ran = true; return nil })
	if err == nil || ran {
		t.Fatalf("err %v, ran %v: a stale apply must not run", err, ran)
	}
	if got := g.Applied(); got != 5 {
		t.Fatalf("applied %d, want 5", got)
	}
}

func TestFailedApplyRecordsNothing(t *testing.T) {
	var g Gate
	_ = apply(&g, 2)
	if err := g.Apply(5, func() error { return errParse }); !errors.Is(err, errParse) {
		t.Fatalf("got %v, want the apply's own error", err)
	}
	if got := g.Applied(); got != 2 {
		t.Fatalf("applied %d after a failed apply, want 2", got)
	}
	if err := apply(&g, 5); err != nil {
		t.Fatalf("the same generation after a failure: %v", err)
	}
}

func TestLegacyApplies(t *testing.T) {
	var g Gate
	if err := apply(&g, 0); err != nil {
		t.Fatal(err)
	}
	_ = apply(&g, 4)
	if _, err := g.Fence(9); err != nil {
		t.Fatal(err)
	}
	if err := apply(&g, 0); err != nil {
		t.Fatalf("legacy apply after a fence: %v", err)
	}
	if got := g.Applied(); got != 0 {
		t.Fatalf("applied %d after a legacy apply, want 0", got)
	}
	// The fence outlives a legacy apply.
	wantStale(t, apply(&g, 8), "stale generation 8 < 9 (fenced)")
	if err := apply(&g, 9); err != nil {
		t.Fatal(err)
	}
}

func TestNegativeGeneration(t *testing.T) {
	var g Gate
	if err := apply(&g, -1); err == nil {
		t.Fatal("apply -1 accepted")
	}
	if _, err := g.Fence(-1); err == nil {
		t.Fatal("fence -1 accepted")
	}
	if err := g.Check(-1); err == nil {
		t.Fatal("check -1 accepted")
	}
}

func TestFence(t *testing.T) {
	var g Gate
	applied, err := g.Fence(0)
	if err != nil || applied != 0 {
		t.Fatalf("fence 0 on a new gate: %d, %v", applied, err)
	}
	_ = apply(&g, 3)
	if applied, _ = g.Fence(5); applied != 3 {
		t.Fatalf("fence answered %d, want 3", applied)
	}
	wantStale(t, apply(&g, 4), "stale generation 4 < 5 (fenced)")
	if err := g.Check(4); err == nil {
		t.Fatal("check passed a fenced generation")
	}
	// A fence only rises.
	if applied, _ = g.Fence(2); applied != 3 {
		t.Fatalf("fence answered %d, want 3", applied)
	}
	wantStale(t, apply(&g, 4), "stale generation 4 < 5 (fenced)")
	if err := g.Check(5); err != nil {
		t.Fatalf("check refused the fenced generation itself: %v", err)
	}
	if err := apply(&g, 5); err != nil {
		t.Fatalf("the fenced generation itself: %v", err)
	}
}

// TestApplyRace runs applies of shuffled generations at once: they never
// overlap, the generations that land rise strictly, and the newest always
// lands whatever the order.
func TestApplyRace(t *testing.T) {
	for range 50 {
		var g Gate
		const n = 32
		gens := rand.Perm(n)
		var (
			inside atomic.Int32
			mu     sync.Mutex
			landed []int64
			wg     sync.WaitGroup
		)
		for _, p := range gens {
			gen := int64(p + 1)
			wg.Go(func() {
				_ = g.Apply(gen, func() error {
					if inside.Add(1) != 1 {
						t.Error("two applies ran at once")
					}
					defer inside.Add(-1)
					mu.Lock()
					landed = append(landed, gen)
					mu.Unlock()
					return nil
				})
			})
		}
		wg.Wait()
		for i := 1; i < len(landed); i++ {
			if landed[i] <= landed[i-1] {
				t.Fatalf("landed out of order: %v", landed)
			}
		}
		if got := g.Applied(); got != n {
			t.Fatalf("applied %d, want %d", got, n)
		}
	}
}

// TestFenceWaitsForARunningApply: a fence that arrives while an apply runs
// answers only once it ends, with the generation it left.
func TestFenceWaitsForARunningApply(t *testing.T) {
	var g Gate
	started, release := make(chan struct{}), make(chan struct{})
	done := make(chan error)
	go func() {
		done <- g.Apply(3, func() error {
			close(started)
			<-release
			return nil
		})
	}()
	<-started
	fenced := make(chan int64)
	go func() {
		applied, _ := g.Fence(4)
		fenced <- applied
	}()
	select {
	case applied := <-fenced:
		t.Fatalf("fence answered %d before the apply ended", applied)
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if applied := <-fenced; applied != 3 {
		t.Fatalf("fence answered %d, want 3", applied)
	}
}

// TestLateApplyAfterFence: an apply that reaches the gate after the fence
// meant to settle it is refused and changes nothing, so the fence's
// answer stays true.
func TestLateApplyAfterFence(t *testing.T) {
	var g Gate
	_ = apply(&g, 2)
	// Generation 3 went out and its answer was lost; the front end fences
	// at the generation it uses next.
	applied, _ := g.Fence(4)
	if applied != 2 {
		t.Fatalf("fence answered %d, want 2", applied)
	}
	ran := false
	wantStale(t, g.Apply(3, func() error { ran = true; return nil }), "stale generation 3 < 4 (fenced)")
	if ran || g.Applied() != 2 {
		t.Fatalf("a late apply changed what runs: ran %v, applied %d", ran, g.Applied())
	}
	if err := apply(&g, 4); err != nil {
		t.Fatal(err)
	}
}

// TestFenceRacesLateApply: whichever of a late apply and its fence comes
// first, the fence's answer says whether that apply runs, and it never
// lands after the fence answered.
func TestFenceRacesLateApply(t *testing.T) {
	for range 200 {
		var g Gate
		_ = apply(&g, 2)
		var wg sync.WaitGroup
		var applied int64
		var lateErr error
		wg.Go(func() { lateErr = apply(&g, 3) })
		wg.Go(func() { applied, _ = g.Fence(4) })
		wg.Wait()
		switch applied {
		case 3:
			if lateErr != nil {
				t.Fatalf("fence saw 3 but its apply failed: %v", lateErr)
			}
		case 2:
			if lateErr == nil || g.Applied() != 2 {
				t.Fatalf("fence saw 2 but 3 landed later: %v, applied %d", lateErr, g.Applied())
			}
		default:
			t.Fatalf("fence answered %d", applied)
		}
	}
}

func TestParseFence(t *testing.T) {
	for _, tc := range []struct {
		name string
		data any
		want int64
		ok   bool
	}{
		{"string", `{"generation": 12}`, 12, true},
		{"object", map[string]any{"generation": float64(12)}, 12, true},
		{"zero", `{"generation": 0}`, 0, true},
		{"missing", `{}`, 0, false},
		{"negative", `{"generation": -1}`, 0, false},
		{"fraction", `{"generation": 1.5}`, 0, false},
		{"text", `{"generation": "1"}`, 0, false},
		{"not json", `generation`, 0, false},
		{"nil", nil, 0, false},
		{"number", float64(3), 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseFence(tc.data)
			if (err == nil) != tc.ok || got != tc.want {
				t.Fatalf("ParseFence(%v) = %d, %v; want %d, ok=%v", tc.data, got, err, tc.want, tc.ok)
			}
		})
	}
}
