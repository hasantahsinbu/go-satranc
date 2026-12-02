package matchmaking

import (
	"sync"
	"testing"
	"time"
)

func TestAuditQueuePrefersOldestEligiblePair(t *testing.T) {
	q := NewQueue()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for _, p := range []Player{
		player("new-a", "standard", "3+0", 1500, now),
		player("new-b", "standard", "3+0", 1500, now),
		player("old-a", "standard", "3+0", 1500, now.Add(-time.Minute)),
		player("old-b", "standard", "3+0", 1500, now.Add(-time.Minute)),
	} {
		q.Add(p)
	}
	match, ok := q.Find(now)
	if !ok {
		t.Fatal("no eligible pair")
	}
	ids := map[string]bool{match.A.ID: true, match.B.ID: true}
	if !ids["old-a"] || !ids["old-b"] {
		t.Fatalf("newer pair starved older waiters: %+v", match)
	}
}

func TestAuditQueueAtomicDuplicateJoinAndExpiry(t *testing.T) {
	q := NewQueue()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	p := player("same", "standard", "3+0", 1500, now)
	const workers = 32
	var wg sync.WaitGroup
	wins := make(chan bool, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			wins <- q.AddIfAbsent(p)
		}()
	}
	wg.Wait()
	close(wins)
	added := 0
	for win := range wins {
		if win {
			added++
		}
	}
	if added != 1 || q.Len() != 1 {
		t.Fatalf("concurrent duplicate joins won %d times, queue len %d", added, q.Len())
	}
	if removed := q.SweepExpired(now.Add(14*time.Minute), 15*time.Minute); removed != 0 {
		t.Fatalf("fresh entry expired early: %d", removed)
	}
	if removed := q.SweepExpired(now.Add(15*time.Minute), 15*time.Minute); removed != 1 || q.Len() != 0 {
		t.Fatalf("stale entry was not expired: removed=%d len=%d", removed, q.Len())
	}
}
