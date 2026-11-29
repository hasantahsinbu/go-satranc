package ai

import (
	"sync"
	"testing"
	"unsafe"

	"go-satranc/internal/chess"
)

func TestTTStoreProbe(t *testing.T) {
	ClearTT()
	key := uint64(0xC0FFEE)
	mv := chess.Move{From: chess.ParseSquare("e2"), To: chess.ParseSquare("e4")}
	TTStore(ttEntry{key: key, depth: 6, score: 42, flag: ttExact, move: mv})
	got, score, ok, found := TTProbe(key, 6, -INF, INF, 0)
	if !found || !ok {
		t.Fatalf("expected TT hit: found=%v ok=%v", found, ok)
	}
	if score != 42 || got != mv {
		t.Fatalf("TT mismatch: score=%d move=%v", score, got)
	}
	if _, _, _, found := TTProbe(key^1, 6, -INF, INF, 0); found {
		t.Fatal("unexpected hit for wrong key")
	}
	if TTFill() == 0 {
		t.Fatal("TT fill counter should be nonzero")
	}
}

func TestTTClearGeneration(t *testing.T) {
	ClearTT()
	gen := TTGeneration()
	TTStore(ttEntry{key: 7, depth: 1, score: 1, flag: ttExact})
	ClearTT()
	if TTGeneration() <= gen {
		t.Fatalf("generation did not advance: %d -> %d", gen, TTGeneration())
	}
	if _, _, _, found := TTProbe(7, 1, -INF, INF, 0); found {
		t.Fatal("TT should be empty after ClearTT")
	}
}

func TestTTBoundedMemory(t *testing.T) {
	ClearTT()
	for i := uint64(0); i < 20000; i++ {
		TTStore(ttEntry{key: i, depth: 1, score: 1, flag: ttExact})
	}
	// Each shard is a fixed-size array; occupancy counts one slot per live key.
	if TTFill() != 20000 {
		t.Fatalf("TT occupancy mismatch: got %d want 20000", TTFill())
	}
	if TTFill() > ttShards*ttShardSize {
		t.Fatalf("TT grew beyond bound: %d", TTFill())
	}
}

func TestTTGenerationIsolatesSearches(t *testing.T) {
	ClearTT()
	genA := NewTTSearch()
	genB := NewTTSearch()
	if genA == genB {
		t.Fatal("two searches received the same TT generation token")
	}
	keyA := uint64(0x10000)
	keyB := uint64(0x30000) // different slot: same-slot writes are a physical collision, not a generation invalidation
	TTStoreGen(ttEntry{key: keyA, depth: 3, score: 99, flag: ttExact}, genA)
	if _, score, ok, found := TTProbeGen(keyA, 3, -INF, INF, 0, genA); !found || !ok || score != 99 {
		t.Fatalf("search A cannot see its own entry: %d %v %v", score, ok, found)
	}
	if _, _, _, found := TTProbeGen(keyA, 3, -INF, INF, 0, genB); found {
		t.Fatal("search B saw an entry from search A")
	}
	TTStoreGen(ttEntry{key: keyB, depth: 3, score: 7, flag: ttExact}, genB)
	if _, score, ok, found := TTProbeGen(keyB, 3, -INF, INF, 0, genB); !found || !ok || score != 7 {
		t.Fatalf("search B entry mismatch: score=%d ok=%v found=%v", score, ok, found)
	}
	if _, _, _, found := TTProbeGen(keyB, 3, -INF, INF, 0, genA); found {
		t.Fatal("search A saw an entry from search B")
	}
	if _, score, ok, found := TTProbeGen(keyA, 3, -INF, INF, 0, genA); !found || !ok || score != 99 {
		t.Fatalf("search A was invalidated by search B: %d %v %v", score, ok, found)
	}
}

// TestConcurrentTT runs two independent searches in parallel and asserts each
// keeps a nonzero hit count on its own keys. Under CI -race this also checks
// that sharded TT access is synchronised.
func TestConcurrentTT(t *testing.T) {
	ClearTT()
	const iterations = 200
	var wg sync.WaitGroup
	results := make([]int, 2)
	errs := make([]string, 2)
	for search := 0; search < 2; search++ {
		wg.Add(1)
		go func(search int) {
			defer wg.Done()
			gen := NewTTSearch()
			base := uint64(0x10000 + search*0x20000) // non-overlapping slot range
			hits := 0
			for i := 0; i < iterations; i++ {
				key := base + uint64(i)
				TTStoreGen(ttEntry{key: key, depth: 3, score: int32(i + 1), flag: ttExact}, gen)
				if _, score, ok, found := TTProbeGen(key, 3, -INF, INF, 0, gen); found && ok && score == i+1 {
					hits++
				}
			}
			results[search] = hits
			// The sibling's generation must not be visible here.
			if _, _, _, found := TTProbeGen(base, 3, -INF, INF, 0, gen^0xFFFFFFFF); found {
				errs[search] = "foreign generation was visible"
			}
		}(search)
	}
	wg.Wait()
	for i, hits := range results {
		if errs[i] != "" {
			t.Fatalf("search %d: %s", i, errs[i])
		}
		if hits == 0 {
			t.Fatalf("search %d had no TT hits; a concurrent search invalidated it", i)
		}
	}
}

// TestTTDepthPreferredReplacement verifies a shallow entry cannot evict a deep
// one in the same generation, even at the same slot.
func TestTTDepthPreferredReplacement(t *testing.T) {
	ClearTT()
	gen := NewTTSearch()
	key := uint64(0xDA7A)
	TTStoreGen(ttEntry{key: key, depth: 6, score: 99, flag: ttExact}, gen)
	TTStoreGen(ttEntry{key: key, depth: 1, score: 7, flag: ttExact}, gen)
	if _, score, ok, found := TTProbeGen(key, 6, -INF, INF, 0, gen); !found || !ok || score != 99 {
		t.Fatalf("deep entry was evicted by a shallow one: %d %v %v", score, ok, found)
	}
	// A deeper entry may replace a shallower one.
	TTStoreGen(ttEntry{key: key, depth: 8, score: 123, flag: ttExact}, gen)
	if _, score, ok, found := TTProbeGen(key, 8, -INF, INF, 0, gen); !found || !ok || score != 123 {
		t.Fatalf("deeper entry did not replace shallow one: %d %v %v", score, ok, found)
	}
}

// TestTTOccupancyAccounting checks that replacing an occupied slot does not
// inflate fill counts and that the incremental and walked counters agree.
func TestTTOccupancyAccounting(t *testing.T) {
	ClearTT()
	gen := NewTTSearch()
	if TTFill() != 0 || TTTotalFill() != 0 {
		t.Fatalf("TT not empty after clear: %d / %d", TTFill(), TTTotalFill())
	}
	TTStoreGen(ttEntry{key: 11, depth: 1, score: 1, flag: ttExact}, gen)
	if TTFill() != 1 {
		t.Fatalf("fill after one store = %d, want 1", TTFill())
	}
	TTStoreGen(ttEntry{key: 11, depth: 4, score: 2, flag: ttExact}, gen)
	if TTFill() != 1 {
		t.Fatalf("replacement inflated occupancy: %d, want 1", TTFill())
	}
	TTStoreGen(ttEntry{key: 12, depth: 1, score: 3, flag: ttExact}, gen)
	if TTFill() != 2 || TTTotalFill() != 2 {
		t.Fatalf("occupancy mismatch: walked=%d incremental=%d, want 2", TTFill(), TTTotalFill())
	}
}

// TestTTConfigurableSize verifies the sizing policy: the table can be resized
// with a bounded number of bits, the byte count is reported exactly, and
// store/probe still work after resizing.
func TestTTConfigurableSize(t *testing.T) {
	defer func() {
		if err := ConfigureTT(ttShards, ttShardBits); err != nil {
			t.Fatal(err)
		}
	}()
	if err := ConfigureTT(4, 12); err != nil {
		t.Fatal(err)
	}
	shards, bits := TTConfig()
	if shards != 4 || bits != 12 {
		t.Fatalf("config = %d/%d, want 4/12", shards, bits)
	}
	wantBytes := uint64(4) * 4096 * uint64(unsafe.Sizeof(ttEntry{}))
	if got := TTMemoryBytes(); got != wantBytes {
		t.Fatalf("memory = %d, want %d", got, wantBytes)
	}
	gen := NewTTSearch()
	TTStoreGen(ttEntry{key: 0x77, depth: 3, score: 55, flag: ttExact}, gen)
	if _, score, ok, found := TTProbeGen(0x77, 3, -INF, INF, 0, gen); !found || !ok || score != 55 {
		t.Fatalf("store/probe after resize: %d %v %v", score, ok, found)
	}
	if err := ConfigureTT(3, 12); err == nil {
		t.Fatal("non-power-of-two shard count was accepted")
	}
	if err := ConfigureTT(4, 32); err == nil {
		t.Fatal("out-of-range bit count was accepted")
	}
}

func TestTTRuleStateSeparatesDrawContexts(t *testing.T) {
	ClearTT()
	hash := uint64(0xABCDEF0123456789)
	entry := ttEntry{key: RuleAwareKey(hash, 10, 0), depth: 4, score: 42, flag: ttExact}
	TTStore(entry)
	if _, score, ok, found := TTProbe(RuleAwareKey(hash, 10, 0), 4, -INF, INF, 0); !found || !ok || score != 42 {
		t.Fatalf("same-rule probe failed: score=%d ok=%v found=%v", score, ok, found)
	}
	if _, _, _, found := TTProbe(RuleAwareKey(hash, 11, 0), 4, -INF, INF, 0); found {
		t.Fatal("entry reused across different halfmove clocks")
	}
	if _, _, _, found := TTProbe(RuleAwareKey(hash, 10, 1), 4, -INF, INF, 0); found {
		t.Fatal("entry reused across different repetition counts")
	}
}
