package ai

import (
	"errors"
	"testing"
	"time"
)

func TestPuzzleSoundness(t *testing.T) {
	p, ok := PuzzleByID("bm01")
	if !ok {
		t.Fatal("fixture puzzle missing")
	}
	if _, err := VerifyPuzzleSoundness(p, time.Millisecond); !errors.Is(err, ErrSearchStarved) {
		t.Fatalf("starved budget returned %v, want ErrSearchStarved", err)
	}
	proof, err := VerifyPuzzleSoundness(p, 250*time.Millisecond)
	if err != nil {
		t.Fatalf("soundness proof failed: %v", err)
	}
	if proof.CompletedDepth < soundnessMinDepth || proof.ContentHash == "" || proof.ProfileFingerprint == "" {
		t.Fatalf("incomplete proof: %+v", proof)
	}
	if proof.BestMove != p.Solution[0] {
		t.Fatalf("bad proof best move %s want %s", proof.BestMove, p.Solution[0])
	}
}

func TestPuzzleSoundnessRejectsAmbiguous(t *testing.T) {
	ambiguous := Puzzle{ID: "amb", FEN: "8/8/8/8/8/8/5k2/4K3 w - - 0 1", Solution: []string{"e1e2"}, Theme: "test"}
	if _, err := VerifyPuzzleSoundness(ambiguous, 200*time.Millisecond); err == nil {
		t.Fatal("ambiguous puzzle accepted")
	}
}
