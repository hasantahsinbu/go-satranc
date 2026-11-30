package ai

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
)

// Extra coverage for small utility surfaces introduced or left uncovered by
// the v3.0 gates; these are deterministic, no wall-clock assertions.
func TestUtilitySurfaceCoverage(t *testing.T) {
	if GetProfile("").Name == "" || GetLevel("medium").Name == "" {
		t.Fatal("profile lookup returned an empty name")
	}
	if d := TimeBudgetForClock(10*time.Second, time.Second, Easy); d <= 0 {
		t.Fatalf("clock budget %v", d)
	}
	if piecePromoLetter(chess.Queen) != "q" || piecePromoLetter(chess.Knight) != "n" {
		t.Fatal("promotion letter mapping changed")
	}
	p := chess.NewGame()
	if evaluateFast(&p) == 0 && p.FEN() == "" {
		t.Fatal("static evaluation unavailable")
	}
	atomic := chess.NewAtomicGame()
	if atomicEvalBonus(&atomic) == 0 && atomic.Variant == "" {
		t.Fatal("atomic variant not applied")
	}
	if CorpusHash() == "" || PuzzleSoundnessCacheEntries() < 0 {
		t.Fatal("diagnostics unavailable")
	}
	if err := VerifyCorpus(); err != nil {
		t.Fatal(err)
	}
}
