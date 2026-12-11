package matchmaking

import (
	"fmt"
	"testing"
	"time"
)

// BenchmarkMatchmaking measures Queue.FindFor against a populated queue
// (200 waiting players, one pool). Find removes the pair, so each iteration
// re-enqueues the matched pair to keep queue size constant.
func BenchmarkMatchmaking(b *testing.B) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	q := NewQueue()
	const n = 200
	for i := 0; i < n; i++ {
		q.Add(Player{
			ID: fmt.Sprintf("player-%03d", i), Variant: "standard", TimeControl: "3+2",
			Rating:     1200 + float64(i)*3,
			Deviation:  80,
			EnqueuedAt: now.Add(-time.Duration(i) * time.Second),
		})
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m, ok := q.FindFor(now, "player-000")
		if !ok {
			b.Fatal("no match found")
		}
		q.Add(m.A)
		q.Add(m.B)
	}
}
