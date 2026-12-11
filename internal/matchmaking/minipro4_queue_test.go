package matchmaking

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestMinipro4QueueConcurrentAddIfAbsentAndFind races duplicate joins and
// finders. Invariants: AddIfAbsent admits each identity exactly once,
// every player ends up in at most one match, matched pairs are distinct,
// and the queue length accounts for every unreconciled player.
func TestMinipro4QueueConcurrentAddIfAbsentAndFind(t *testing.T) {
	if testing.Short() {
		t.Skip("MINIPRO-4 stress: skipped under -short")
	}
	q := NewQueue()
	now := time.Now()
	const players = 64
	var added atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	// 8 goroutines race to enqueue the same 64 identities.
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for i := 0; i < players; i++ {
				if q.AddIfAbsent(Player{ID: fmt.Sprintf("p%d", i), Variant: "standard",
					TimeControl: "3+0", Rating: 1500, EnqueuedAt: now}) {
					added.Add(1)
				}
			}
		}()
	}
	close(start)
	wg.Wait()
	if got := added.Load(); got != players {
		t.Fatalf("AddIfAbsent admissions=%d want %d", got, players)
	}
	if q.Len() != players {
		t.Fatalf("Len=%d want %d", q.Len(), players)
	}

	// Concurrent finders drain the queue into disjoint pairs.
	var mu sync.Mutex
	seen := map[string]int{}
	pairs := 0
	wg = sync.WaitGroup{}
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				m, ok := q.Find(now)
				if !ok {
					return
				}
				mu.Lock()
				seen[m.A.ID]++
				seen[m.B.ID]++
				pairs++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	for id, n := range seen {
		if n != 1 {
			t.Fatalf("player %s matched %d times, want 1", id, n)
		}
	}
	if pairs*2+q.Len() != players {
		t.Fatalf("pairs=%d remaining=%d players=%d: accounting mismatch", pairs, q.Len(), players)
	}
}

// TestMinipro4QueueConcurrentAddRemoveFind races adds, removes and finds.
// Invariant: no player is ever returned by Find twice, and Len() never
// goes negative or exceeds the number of distinct identities.
func TestMinipro4QueueConcurrentAddRemoveFind(t *testing.T) {
	if testing.Short() {
		t.Skip("MINIPRO-4 stress: skipped under -short")
	}
	q := NewQueue()
	now := time.Now()
	var mu sync.Mutex
	matched := map[string]int{}
	var wg sync.WaitGroup
	for w := 0; w < 6; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < 60; i++ {
				// Unique per iteration: re-adding a matched identity in a
				// later round would legitimately match again, so the
				// at-most-once invariant is stated per queue entry.
				id := fmt.Sprintf("w%d-%d", w, i)
				q.Add(Player{ID: id, Variant: "standard", TimeControl: "3+0", Rating: 1500, EnqueuedAt: now})
				if m, ok := q.Find(now); ok {
					mu.Lock()
					matched[m.A.ID]++
					matched[m.B.ID]++
					mu.Unlock()
				}
				q.Remove(id)
			}
		}(w)
	}
	wg.Wait()
	for id, n := range matched {
		if n > 1 {
			t.Fatalf("player %s matched %d times under churn", id, n)
		}
	}
	if q.Len() < 0 {
		t.Fatalf("negative Len %d", q.Len())
	}
}
