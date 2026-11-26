package ai

import (
	"testing"

	"go-satranc/internal/chess"
)

func TestOpeningMovesFromStart(t *testing.T) {
	start := chess.NewGame()
	moves := OpeningMoves(start.FEN())
	if len(moves) == 0 {
		t.Fatal("no opening moves from start position")
	}
	foundE4 := false
	for _, m := range moves {
		if m.UCI == "e2e4" {
			foundE4 = true
			if m.SAN != "e4" || m.Code == "" {
				t.Fatalf("bad e4 metadata: %+v", m)
			}
		}
	}
	if !foundE4 {
		t.Fatal("e2e4 missing from opening explorer data")
	}
}
