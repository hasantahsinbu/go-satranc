package ai

import (
	"testing"

	"go-satranc/internal/chess"
)

func applyUCI(t *testing.T, p *chess.Position, uci string) {
	t.Helper()
	mv, ok := findUCIMove(p, uci)
	if !ok {
		t.Fatalf("book move %s is not legal in %s", uci, p.FEN())
	}
	chess.MakeMove(p, mv)
}

func TestOpeningBookContainsMajorOpenings(t *testing.T) {
	if BookSize() < 60 {
		t.Fatalf("book unexpectedly small: %d positions", BookSize())
	}
	lines := [][]string{
		{"e2e4", "c7c5", "g1f3", "d7d6", "d2d4", "c5d4", "f3d4", "g8f6", "b1c3", "a7a6"},
		{"e2e4", "e7e5", "f2f4", "e5f4", "g1f3", "g7g5", "h2h4", "g5g4", "f3g5"},
		{"e2e4", "e7e5", "g1f3", "b8c6", "f1b5", "a7a6", "b5a4", "g8f6", "e1g1", "f8e7"},
		{"e2e4", "e7e6", "d2d4", "d7d5", "b1c3", "g8f6", "c1g5", "f8e7", "e4e5", "f6d7"},
		{"e2e4", "c7c6", "d2d4", "d7d5", "b1c3", "d5e4", "c3e4", "c8f5", "e4g3", "f5g6"},
		{"d2d4", "d7d5", "c2c4", "e7e6", "b1c3", "g8f6", "c1g5", "f8e7", "e2e3", "e8g8"},
		{"e2e4", "e7e5", "g1f3", "b8c6", "f1c4", "f8c5", "c2c3", "g8f6", "d2d4", "e5d4", "c3d4"},
	}
	for _, line := range lines {
		p := chess.NewGame()
		for _, uci := range line {
			if _, ok := BookMove(p); !ok {
				t.Fatalf("position after %s is missing from book: %s", uci, p.FEN())
			}
			applyUCI(t, &p, uci)
		}
	}
}

func TestBookMoveIsLegalAndVaries(t *testing.T) {
	start := chess.NewGame()
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		mv, ok := BookMove(start)
		if !ok {
			t.Fatal("start position missing from book")
		}
		legal := false
		for _, m := range chess.GenerateLegalMoves(&start) {
			if m == mv {
				legal = true
			}
		}
		if !legal {
			t.Fatalf("book returned illegal move %v", mv)
		}
		seen[chess.SquareName(mv.From)+chess.SquareName(mv.To)] = true
	}
	if len(seen) < 2 {
		t.Fatal("book does not vary its opening moves")
	}
}

func TestBookExhaustedOutsideOpenings(t *testing.T) {
	p, err := chess.FromFEN("6k1/5ppp/8/8/8/8/8/R5K1 b - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := BookMove(p); ok {
		t.Fatal("book should not contain arbitrary endgame positions")
	}
}
