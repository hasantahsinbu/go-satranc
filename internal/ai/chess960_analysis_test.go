package ai

import (
	"testing"

	"go-satranc/internal/chess"
)

func TestChess960AnalysisDerivesRooksFromBoard(t *testing.T) {
	p, err := chess.FromFEN("r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	PrepareAnalysisPosition(&p, "chess960")
	h1, a1 := chess.ParseSquare("h1"), chess.ParseSquare("a1")
	if p.RookFrom[0][0] != h1 || p.RookFrom[0][1] != a1 {
		t.Fatalf("rook files not derived: kingside=%s queenside=%s",
			chess.SquareName(p.RookFrom[0][0]), chess.SquareName(p.RookFrom[0][1]))
	}
	if !p.IsChess960() {
		t.Fatal("position not marked chess960")
	}
}
