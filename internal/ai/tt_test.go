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
	// Each shard is a fixed-size array, so fill cannot exceed shards*shardSize.
	if TTFill() > ttShards*ttShardSize {
		t.Fatalf("TT grew beyond bound: %d", TTFill())
	}
}
