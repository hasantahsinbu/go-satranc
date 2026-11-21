package ai

import (
	"testing"

	"go-satranc/internal/chess"
)

func TestEcoDatasetLegality(t *testing.T) {
	if EcoSize() < 90 {
		t.Fatalf("expected ~100 ECO lines, got %d", EcoSize())
	}
	for _, line := range EcoLines {
		p := chess.NewGame()
		for _, uci := range line.Moves {
			mv, ok := findUCIMove(&p, uci)
			if !ok {
				t.Fatalf("%s (%s): illegal move %s in %s", line.Code, line.Name, uci, p.FEN())
			}
			chess.MakeMove(&p, mv)
		}
		if line.Code == "" || line.Name == "" {
			t.Fatalf("missing metadata for line %v", line)
		}
	}
}

func TestEcoLookupAndOpeningMove(t *testing.T) {
	ClearTT()
	_, ok := LookupOpening("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1")
	if ok {
		t.Fatal("start position should not be labelled with an opening")
	}
	p, err := chess.FromFEN("r1bqkbnr/pppp1ppp/2n5/4p3/4P3/5N2/PPPP1PPP/RNBQKB1R w KQkq - 2 3")
	if err != nil {
		t.Fatal(err)
	}
	opening, ok := LookupOpening(p.FEN())
	if !ok || opening.Code == "" {
		t.Fatalf("opening lookup failed for %s: %+v", p.FEN(), opening)
	}
	mv, info, ok := OpeningMove(p, 4)
	if !ok || mv == (chess.Move{}) || info.Code == "" {
		t.Fatalf("opening move failed: %v %+v %v", mv, info, ok)
	}
	legal := false
	for _, m := range chess.GenerateLegalMoves(&p) {
		if m == mv {
			legal = true
		}
	}
	if !legal {
		t.Fatalf("opening move %v is illegal", mv)
	}
}

func TestEcoWeightedVariation(t *testing.T) {
	p := chess.NewGame()
	seen := map[string]bool{}
	for i := 0; i < 120; i++ {
		mv, _, ok := OpeningMove(p, 0)
		if !ok {
			t.Fatal("no opening move at start")
		}
		seen[chess.SquareName(mv.From)+chess.SquareName(mv.To)] = true
	}
	if len(seen) < 2 {
		t.Fatal("weighted opening selection did not vary")
	}
}
