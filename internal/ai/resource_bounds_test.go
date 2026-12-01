package ai

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"go-satranc/internal/chess"
)

func TestTTMemorySizingBoundaries(t *testing.T) {
	originalShards, originalBits := TTConfig()
	defer func() { _ = ConfigureTT(originalShards, originalBits) }()

	for _, mb := range []int{1, 16, 128} {
		if err := ConfigureTTMemoryMB(mb); err != nil {
			t.Fatalf("ConfigureTTMemoryMB(%d): %v", mb, err)
		}
		shards, bits := TTConfig()
		entries := uint64(1) << bits
		if entries&(entries-1) != 0 || bits < ttMinBits || bits > ttMaxBits {
			t.Fatalf("mb=%d: non-power-of-two entries (%d bits)", mb, bits)
		}
		used := TTMemoryBytes()
		if used == 0 || used > uint64(mb)*1024*1024 {
			t.Fatalf("mb=%d: table uses %d bytes", mb, used)
		}
		if shards&(shards-1) != 0 || shards < 1 || shards > 64 {
			t.Fatalf("mb=%d: invalid shard count %d", mb, shards)
		}
		// Boundary keys must never index out of range: clear/resize are safe.
		ClearTT()
		key := uint64(1<<64 - 1)
		TTStoreGen(ttEntry{key: key, depth: 4, score: 123, flag: ttExact, move: chess.Move{From: 4, To: 12}}, atomic.LoadUint32(&ttGen))
		_, _, found, _ := TTProbeGen(key, 4, -INF, INF, 0, atomic.LoadUint32(&ttGen))
		if !found {
			t.Fatalf("mb=%d: boundary key not retrievable", mb)
		}
	}
}

func TestSearchConcurrencyBoundedAndCancellable(t *testing.T) {
	original := SearchConcurrency()
	defer SetSearchConcurrency(original)
	SetSearchConcurrency(2)

	pos, err := chess.FromFEN("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	cancel := make(chan struct{})
	var wg sync.WaitGroup
	var peak int32
	stop := make(chan struct{})
	go func() {
		ticker := time.NewTicker(time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				inUse := int32(SearchSlotsInUse())
				for {
					old := atomic.LoadInt32(&peak)
					if inUse <= old || atomic.CompareAndSwapInt32(&peak, old, inUse) {
						break
					}
				}
			case <-stop:
				return
			}
		}
	}()
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			SearchDetailedWithHistory(pos, Levels[6], time.Now().Add(300*time.Millisecond), cancel, nil)
		}()
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(8 * time.Second):
		close(cancel)
		t.Fatal("bounded searches did not complete")
	}
	close(stop)
	if got := atomic.LoadInt32(&peak); got > 2 {
		t.Fatalf("peak concurrent searches = %d, want <= 2", got)
	}

	// Cancellation while waiting for a slot must return promptly with a legal
	// move rather than leaking a goroutine or blocking forever.
	searchSemaphore <- struct{}{}
	searchSemaphore <- struct{}{}
	closed := make(chan struct{})
	close(closed)
	start := time.Now()
	res := SearchDetailedWithHistory(pos, Levels[9], time.Now().Add(2*time.Second), closed, nil)
	if time.Since(start) > 250*time.Millisecond {
		t.Fatal("cancelled search waited for a slot")
	}
	legal := chess.GenerateLegalMoves(&pos)
	if len(legal) == 0 || !containsMoveForTest(legal, res.Move) {
		t.Fatalf("cancelled search returned illegal fallback %v", res.Move)
	}
	<-searchSemaphore
	<-searchSemaphore
}

func containsMoveForTest(moves []chess.Move, m chess.Move) bool {
	for _, candidate := range moves {
		if candidate == m {
			return true
		}
	}
	return false
}

func BenchmarkBoundedSearch(b *testing.B) {
	pos, _ := chess.FromFEN("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1")
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		SearchDetailedWithHistory(pos, Levels[0], time.Now().Add(30*time.Millisecond), nil, nil)
	}
	_ = unsafe.Sizeof(ttEntry{})
}
