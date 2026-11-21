package ai

import (
	"testing"

	"go-satranc/internal/chess"
)

func TestPuzzleBankIntegrity(t *testing.T) {
	if PuzzleCount() < 40 {
		t.Fatalf("expected 40+ puzzles, got %d", PuzzleCount())
	}
	ids := map[string]bool{}
	for _, p := range Puzzles {
		if ids[p.ID] {
			t.Fatalf("duplicate puzzle id %s", p.ID)
		}
		ids[p.ID] = true
		if err := chess.ValidateFEN(p.FEN); err != nil {
			t.Fatalf("%s: invalid FEN %s: %v", p.ID, p.FEN, err)
		}
		if err := VerifyPuzzleSolution(p); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPuzzlePlyAndLookup(t *testing.T) {
	p, ok := PuzzleByID("bm01")
	if !ok {
		t.Fatal("puzzle missing")
	}
	ply, err := PuzzlePly(p, p.FEN)
	if err != nil || ply != 0 {
		t.Fatalf("ply lookup: %d %v", ply, err)
	}
	if _, err := PuzzlePly(p, "bogus"); err == nil {
		t.Fatal("stale state should be rejected")
	}
}
