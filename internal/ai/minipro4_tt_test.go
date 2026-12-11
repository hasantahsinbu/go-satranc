package ai

import (
	"sync"
	"testing"
	"time"

	"go-satranc/internal/chess"
)

// TestMinipro4TTConfigureRace stresses the transposition table while its
// geometry is being reconfigured. Pre-fix, shardFor/TTStoreGen read the
// ttStore slice header and ttEntryMask without synchronisation against
// ConfigureTT's writes: a torn slice header or a mask wider than the new
// shards could panic a search goroutine with an index-out-of-range. The
// table is now published through an atomic pointer so every probe/store
// observes one consistent (store, mask) pair.
func TestMinipro4TTConfigureRace(t *testing.T) {
	if testing.Short() {
		t.Skip("MINIPRO-4 stress: skipped under -short")
	}
	origShards, origBits := TTConfig()
	defer func() { _ = ConfigureTT(origShards, origBits) }()

	done := make(chan struct{})
	var wg sync.WaitGroup
	runWithWatchdog := func(fn func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fn()
		}()
	}
	// Reconfigurers flip geometry between the two shapes used in tests.
	for i := 0; i < 2; i++ {
		runWithWatchdog(func() {
			for {
				select {
				case <-done:
					return
				default:
				}
				_ = ConfigureTT(4, 12)
				_ = ConfigureTT(16, 14)
			}
		})
	}
	// Readers/writers hammer store+probe across the resize.
	for i := 0; i < 4; i++ {
		runWithWatchdog(func() {
			for n := uint64(0); ; n++ {
				select {
				case <-done:
					return
				default:
				}
				gen := NewTTSearch()
				key := 0x9E3779B97F4A7C15 * (n + 1)
				TTStoreGen(ttEntry{key: key, depth: 4, score: 123, flag: ttExact,
					move: chess.Move{From: 4, To: 12}}, gen)
				_, _, _, _ = TTProbeGen(key, 4, -1000, 1000, 0, gen)
				_ = TTFill()
				_ = TTTotalFill()
				if n%512 == 0 {
					_, _ = TTConfig()
				}
			}
		})
	}
	go func() {
		time.Sleep(300 * time.Millisecond)
		close(done)
	}()
	wgDone := make(chan struct{})
	go func() {
		wg.Wait()
		close(wgDone)
	}()
	select {
	case <-wgDone:
	case <-time.After(20 * time.Second):
		t.Fatal("TT configure stress deadlocked")
	}

	// Deterministic settled-state check: a stored entry probes back.
	if err := ConfigureTT(4, 12); err != nil {
		t.Fatal(err)
	}
	ClearTT()
	gen := NewTTSearch()
	key := uint64(0xC0FFEE)
	want := chess.Move{From: 12, To: 28}
	TTStoreGen(ttEntry{key: key, depth: 6, score: 42, flag: ttExact, move: want}, gen)
	got, score, exact, found := TTProbeGen(key, 4, -1000, 1000, 0, gen)
	if !found || !exact || got != want || score != 42 {
		t.Fatalf("settled probe: got=%v score=%d exact=%v found=%v", got, score, exact, found)
	}
}
