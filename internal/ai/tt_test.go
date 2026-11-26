package ai

import (
	"testing"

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
	key := uint64(0xBEEF1234)
	TTStore(ttEntry{key: key, depth: 3, score: 99, flag: ttExact})
	if _, _, ok, found := TTProbe(key, 3, -INF, INF, 0); !found || !ok {
		t.Fatal("expected hit before new search")
	}
	StartSearch()
	if _, _, _, found := TTProbe(key, 3, -INF, INF, 0); found {
		t.Fatal("entry from previous generation must not be visible")
	}
	TTStore(ttEntry{key: key, depth: 3, score: 7, flag: ttExact})
	if _, score, ok, found := TTProbe(key, 3, -INF, INF, 0); !found || !ok || score != 7 {
		t.Fatalf("new-generation entry mismatch: score=%d ok=%v found=%v", score, ok, found)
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
