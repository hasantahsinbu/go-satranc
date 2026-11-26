package matchmaking

import (
	"math"
	"math/rand"
	"testing"
	"time"
)

func player(id, variant, control string, rating float64, at time.Time) Player {
	return Player{ID: id, Variant: variant, TimeControl: control, Rating: rating, EnqueuedAt: at}
}

func TestQueueMatchesOnlySameVariantAndTimeControl(t *testing.T) {
	q := NewQueue()
	now := time.Now()
	q.Add(player("a", "standard", "3+0", 1500, now))
	q.Add(player("b", "atomic", "3+0", 1500, now))
	q.Add(player("c", "standard", "1+0", 1500, now))
	q.Add(player("d", "standard", "3+0", 1500, now))
	match, ok := q.Find(now)
	if !ok {
		t.Fatal("eligible pair not matched")
	}
	if (match.A.ID != "a" && match.A.ID != "d") || (match.B.ID != "a" && match.B.ID != "d") || match.A.ID == match.B.ID {
		t.Fatalf("wrong pair: %+v", match)
	}
	if q.Len() != 2 {
		t.Fatalf("queue length %d, want 2", q.Len())
	}
}

func TestQueueRatingRangeExpandsWithWait(t *testing.T) {
	q := NewQueue()
	now := time.Now()
	q.Add(player("a", "standard", "3+0", 1500, now))
	q.Add(player("b", "standard", "3+0", 1800, now))
	if _, ok := q.Find(now); ok {
		t.Fatal("300-point gap matched before range expansion")
	}
	if _, ok := q.Find(now.Add(5 * time.Second)); ok {
		t.Fatal("gap matched too early")
	}
	match, ok := q.Find(now.Add(30 * time.Second))
	if !ok || match.RatingGap != 300 {
		t.Fatalf("expanded match: %+v %v", match, ok)
	}
}

func TestQueueRemoveAndDuplicateJoin(t *testing.T) {
	q := NewQueue()
	now := time.Now()
	q.Add(player("a", "standard", "3+0", 1500, now))
	q.Add(player("a", "standard", "3+0", 1500, now))
	if q.Len() != 1 {
		t.Fatalf("duplicate player queued twice: %d", q.Len())
	}
	if !q.Remove("a") || q.Len() != 0 {
		t.Fatal("remove failed")
	}
	if q.Remove("a") {
		t.Fatal("second remove should be false")
	}
}

func TestQueueSimulationPairsFairly(t *testing.T) {
	q := NewQueue()
	rng := rand.New(rand.NewSource(42))
	variants := []string{"standard", "chess960", "threecheck", "koth", "atomic"}
	controls := []string{"1+0", "3+0", "3+2", "10+0"}
	start := time.Now()
	for i := 0; i < 120; i++ {
		p := player(
			"p"+string(rune('A'+i/26))+string(rune('A'+i%26)),
			variants[rng.Intn(len(variants))], controls[rng.Intn(len(controls))],
			900+rng.Float64()*1200, start.Add(time.Duration(i)*time.Second))
		q.Add(p)
	}
	seen := map[string]int{}
	matched := 0
	for step := 0; step < 200; step++ {
		now := start.Add(time.Duration(step) * time.Second)
		match, ok := q.Find(now)
		if !ok {
			continue
		}
		if match.A.Variant != match.B.Variant || match.A.TimeControl != match.B.TimeControl {
			t.Fatalf("cross-pool match: %+v", match)
		}
		if match.A.ID == match.B.ID || seen[pairKey(match.A.ID, match.B.ID)] > 0 {
			t.Fatalf("duplicate or self match: %+v", match)
		}
		seen[pairKey(match.A.ID, match.B.ID)]++
		gap := math.Abs(match.A.Rating - match.B.Rating)
		allowedA := q.RangeFor(now.Sub(match.A.EnqueuedAt))
		allowedB := q.RangeFor(now.Sub(match.B.EnqueuedAt))
		if gap > allowedA+1e-9 || gap > allowedB+1e-9 {
			t.Fatalf("gap %.1f exceeds ranges %.1f/%.1f", gap, allowedA, allowedB)
		}
		q.Remove(match.A.ID)
		q.Remove(match.B.ID)
		matched++
	}
	if matched < 45 {
		t.Fatalf("only %d matches from 120 queued players", matched)
	}
}

func pairKey(a, b string) string {
	if a < b {
		return a + "|" + b
	}
	return b + "|" + a
}
