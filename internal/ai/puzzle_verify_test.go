package ai

import (
	"testing"
	"time"
)

func TestPuzzleBankHasVerifiedUniqueSolutions(t *testing.T) {
	for _, p := range Puzzles {
		if err := VerifyPuzzleUnique(p); err != nil {
			t.Errorf("%s: %v", p.ID, err)
		}
	}
}

// TestPuzzleCacheKeysByVersionAndBudget verifies the verification cache is
// keyed by engine configuration, not just puzzle ID, and stays bounded.
func TestPuzzleCacheKeysByVersionAndBudget(t *testing.T) {
	var p Puzzle
	for _, candidate := range Puzzles {
		if candidate.ID == "bm01" {
			p = candidate
		}
	}
	if p.ID == "" {
		t.Fatal("bm01 fixture missing")
	}
	key := puzzleCacheKey{
		id: p.ID, version: engineVersion,
		budget: int64(puzzleVerifyBudget / time.Millisecond),
	}
	puzzleVerifyMu.Lock()
	puzzleVerified = make(map[puzzleCacheKey]bool)
	puzzleVerified[puzzleCacheKey{id: p.ID, version: "old-engine", budget: key.budget}] = false
	puzzleVerifyMu.Unlock()

	if !serveVerifiedPuzzle(p) {
		t.Fatal("puzzle rejected under the current engine configuration")
	}
	puzzleVerifyMu.Lock()
	_, currentKeyUsed := puzzleVerified[key]
	puzzleVerifyMu.Unlock()
	if !currentKeyUsed {
		t.Fatal("verdict was not cached under the engine-version key")
	}
	if PuzzleCacheEntries() > maxPuzzleCacheEntries {
		t.Fatalf("puzzle cache exceeded its bound: %d", PuzzleCacheEntries())
	}
}

func TestVerifyPuzzleUniqueRejectsAmbiguousOrWrong(t *testing.T) {
	p := Puzzle{ID: "bad", FEN: "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
		Theme: "opening", Rating: 1000, Solution: []string{"e2e4"}}
	if err := VerifyPuzzleUnique(p); err == nil {
		t.Fatal("opening move incorrectly accepted as a unique puzzle")
	}
}
