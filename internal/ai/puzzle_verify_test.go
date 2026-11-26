package ai

import "testing"

func TestPuzzleBankHasVerifiedUniqueSolutions(t *testing.T) {
	for _, p := range Puzzles {
		if err := VerifyPuzzleUnique(p); err != nil {
			t.Errorf("%s: %v", p.ID, err)
		}
	}
}

func TestVerifyPuzzleUniqueRejectsAmbiguousOrWrong(t *testing.T) {
	p := Puzzle{ID: "bad", FEN: "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
		Theme: "opening", Rating: 1000, Solution: []string{"e2e4"}}
	if err := VerifyPuzzleUnique(p); err == nil {
		t.Fatal("opening move incorrectly accepted as a unique puzzle")
	}
}
