package matchmaking

import (
	"fmt"
	"math"
	"math/rand"
	"sync"
	"testing"
	"time"
)

// TestMinipro6RangeGrowsBeyondCapNoStarvation: a 1600-point gap exceeds the
// old 1500 cap, so the pair could NEVER match however long they waited (then
// silently expired by the service TTL). The range must keep growing with
// wait time so a long-waiting outlier eventually matches (§4 starvation).
func TestMinipro6RangeGrowsBeyondCapNoStarvation(t *testing.T) {
	q := NewQueue()
	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	q.Add(player("low", "standard", "3+0", 900, t0))
	q.Add(player("high", "standard", "3+0", 2500, t0))
	if _, ok := q.Find(t0.Add(140 * time.Second)); ok {
		t.Fatal("1600 gap matched at 140s (range 1500) too early")
	}
	if q.RangeFor(24*time.Hour) <= maxRangeForTest {
		t.Fatalf("RangeFor(24h)=%f still capped at %f", q.RangeFor(24*time.Hour), maxRangeForTest)
	}
	m, ok := q.Find(t0.Add(150 * time.Second))
	if !ok {
		t.Fatal("1600-gap pair starved: range stops growing before their gap")
	}
	if m.RatingGap != 1600 {
		t.Fatalf("unexpected pair %+v", m)
	}
}

const maxRangeForTest = 1500.0

// TestMinipro6FindForRestrictsToCaller: FindFor only pairs involving the
// caller and leaves the queue untouched when the caller cannot be paired.
func TestMinipro6FindForRestrictsToCaller(t *testing.T) {
	q := NewQueue()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for _, id := range []string{"a", "b", "c"} {
		q.Add(player(id, "standard", "3+0", 1500, now))
	}
	if _, ok := q.FindFor(now, "ghost"); ok {
		t.Fatal("FindFor matched a non-queued ghost")
	}
	if q.Len() != 3 {
		t.Fatalf("ghost FindFor consumed the queue: len=%d want 3", q.Len())
	}
	if _, ok := q.FindFor(now, ""); ok {
		t.Fatal("FindFor with empty id matched")
	}
	m, ok := q.FindFor(now, "c")
	if !ok || (m.A.ID != "c" && m.B.ID != "c") {
		t.Fatalf("FindFor(c) = %+v ok=%v, want a pair involving c", m, ok)
	}
	if q.Len() != 1 {
		t.Fatalf("queue len after FindFor(c) = %d, want 1 leftover", q.Len())
	}
}

// TestMinipro6CancelVsMatchRace races Remove (cancel) against Find. For
// every player exactly one outcome may win: either the cancel removed them
// (they must never be matched) or Find matched them (a later Remove reports
// false). Nobody is matched twice and nobody vanishes unaccounted (§4).
func TestMinipro6CancelVsMatchRace(t *testing.T) {
	if testing.Short() {
		t.Skip("MINIPRO-6 stress: skipped under -short")
	}
	q := NewQueue()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	const players = 200
	for i := 0; i < players; i++ {
		q.Add(player(fmt.Sprintf("p%d", i), "standard", "3+0", 1500, now))
	}
	var mu sync.Mutex
	matched := map[string]int{}
	removed := map[string]bool{}
	var wg sync.WaitGroup
	start := make(chan struct{})
	// 4 finders drain pairs.
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for {
				m, ok := q.Find(now)
				if !ok {
					return
				}
				mu.Lock()
				matched[m.A.ID]++
				matched[m.B.ID]++
				mu.Unlock()
			}
		}()
	}
	// 8 removers, each owns a disjoint slice of the ids (one attempt each).
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			<-start
			for i := w; i < players; i += 8 {
				id := fmt.Sprintf("p%d", i)
				if q.Remove(id) {
					mu.Lock()
					removed[id] = true
					mu.Unlock()
				}
			}
		}(w)
	}
	close(start)
	wg.Wait()
	for id, n := range matched {
		if n != 1 {
			t.Fatalf("player %s matched %d times, want at most 1", id, n)
		}
		if removed[id] {
			t.Fatalf("player %s was both cancelled and matched", id)
		}
	}
	if got := len(matched) + len(removed) + q.Len(); got != players {
		t.Fatalf("accounting: matched=%d removed=%d queued=%d sum=%d want %d",
			len(matched), len(removed), q.Len(), got, players)
	}
}

// TestMinipro6SimulationFairness simulates 10,000 pairings on a phone-fast
// batch drain and asserts the queue-level invariants of §4: same variant +
// time control only, never self-matched, rating gap inside both players'
// wait-expanded ranges, every queued player matched exactly once. It also
// records the ordering statistic relevant to colour assignment: Find
// always returns A as the earlier-enqueued player (the queue carries no
// colour at all — see the MINIPRO-6 report).
func TestMinipro6SimulationFairness(t *testing.T) {
	rng := rand.New(rand.NewSource(20261211))
	variants := []string{"standard", "chess960", "atomic"}
	controls := []string{"1+0", "3+0", "10+0"}
	const batches = 1000
	const pairsPerBatch = 10
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	seen := map[string]int{}
	matches, aEarlier, aTie := 0, 0, 0
	gapSum, gapMax := 0.0, 0.0
	for b := 0; b < batches; b++ {
		q := NewQueue()
		for p := 0; p < pairsPerBatch; p++ {
			v := variants[rng.Intn(len(variants))]
			c := controls[rng.Intn(len(controls))]
			ra := 900 + rng.Float64()*1200
			rb := ra + (rng.Float64()*180 - 90)
			waitA := time.Duration(rng.Intn(121)) * time.Second
			waitB := time.Duration(rng.Intn(121)) * time.Second
			q.Add(player(fmt.Sprintf("b%d-p%d-a", b, p), v, c, ra, base.Add(-waitA)))
			q.Add(player(fmt.Sprintf("b%d-p%d-b", b, p), v, c, rb, base.Add(-waitB)))
		}
		now := base.Add(30 * time.Second) // range >= 400 for everyone: intended partners always eligible
		for steps := 0; q.Len() > 0; steps++ {
			if steps > 10000 {
				t.Fatalf("batch %d did not drain", b)
			}
			m, ok := q.Find(now)
			if !ok {
				now = now.Add(15 * time.Second) // widen ranges until leftovers can pair
				continue
			}
			if m.A.ID == m.B.ID {
				t.Fatalf("self-match: %+v", m)
			}
			if m.A.Variant != m.B.Variant || m.A.TimeControl != m.B.TimeControl {
				t.Fatalf("cross-pool match: %+v", m)
			}
			seen[m.A.ID]++
			seen[m.B.ID]++
			if seen[m.A.ID] > 1 || seen[m.B.ID] > 1 {
				t.Fatalf("player matched twice: %+v", m)
			}
			gap := math.Abs(m.A.Rating - m.B.Rating)
			if gap > q.RangeFor(now.Sub(m.A.EnqueuedAt))+1e-9 || gap > q.RangeFor(now.Sub(m.B.EnqueuedAt))+1e-9 {
				t.Fatalf("gap %f outside wait ranges: %+v", gap, m)
			}
			switch {
			case m.A.EnqueuedAt.Before(m.B.EnqueuedAt):
				aEarlier++
			case m.A.EnqueuedAt.Equal(m.B.EnqueuedAt):
				aTie++
			default:
				t.Fatalf("A enqueued after B (ordering invariant broken): %+v", m)
			}
			gapSum += gap
			if gap > gapMax {
				gapMax = gap
			}
			matches++
		}
		if q.Len() != 0 {
			t.Fatalf("batch %d left %d players unmatched", b, q.Len())
		}
	}
	want := batches * pairsPerBatch
	if matches != want {
		t.Fatalf("matches=%d want %d", matches, want)
	}
	t.Logf("simulation: matches=%d A-earlier=%d (%.2f%%) A-tie=%d meanGap=%.1f maxGap=%.1f",
		matches, aEarlier, 100*float64(aEarlier)/float64(matches), aTie, gapSum/float64(matches), gapMax)
}
