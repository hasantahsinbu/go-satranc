package rating

// MINIPRO-10: the package-level Service (per-variant in-memory ratings)
// had no tests and sat at 0% coverage. It is not the production path
// (server.RatingService is), but it is public API of the rating package
// and must stay correct: unknown variants start provisional, variants
// are isolated, and concurrent Records lose no update.

import (
	"sync"
	"testing"
)

func TestMinipro10ServiceGetRecordIsolation(t *testing.T) {
	s := NewService()
	if got := s.Get("standard"); got != New() {
		t.Fatalf("fresh Get = %+v, want provisional New() %+v", got, New())
	}
	win := []Outcome{{Opponent: New(), Score: 1}}
	up := s.Record("standard", win)
	want := Update(New(), win)
	if up != want {
		t.Fatalf("Record = %+v, want Update(New(),win) %+v", up, want)
	}
	if got := s.Get("standard"); got != want {
		t.Fatalf("Get after Record = %+v, want %+v", got, want)
	}
	// Variant isolation: recording in one pool must not move another.
	if got := s.Get("chess960"); got != New() {
		t.Fatalf("chess960 moved by standard record: %+v", got)
	}
	// Empty outcome list still applies one idle period (volatility
	// preserved, deviation grows) and stores the result.
	idle := s.Record("atomic", nil)
	if idle.Rating != New().Rating || idle.Deviation <= New().Deviation {
		t.Fatalf("idle Record = %+v, want same rating, larger deviation", idle)
	}
}

func TestMinipro10ServiceConcurrentRecordNoLostUpdate(t *testing.T) {
	s := NewService()
	const writers = 32
	var wg sync.WaitGroup
	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.Record("standard", []Outcome{{Opponent: New(), Score: 1}})
		}()
	}
	wg.Wait()
	// Serial reference: the same wins applied one by one.
	ref := NewService()
	for i := 0; i < writers; i++ {
		ref.Record("standard", []Outcome{{Opponent: New(), Score: 1}})
	}
	if got, want := s.Get("standard"), ref.Get("standard"); got != want {
		t.Fatalf("concurrent records = %+v, want serial %+v (lost update)", got, want)
	}
}
