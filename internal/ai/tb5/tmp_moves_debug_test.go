package tb5

import (
	"go-satranc/internal/chess"
	"testing"
)

func TestTmpMovesDebug(t *testing.T) {
	p, err := chess.FromFEN("8/8/8/8/8/8/p7/K1kQ4 b - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("inCheck=%v", chess.InCheck(&p))
	for _, mv := range chess.GenerateLegalMoves(&p) {
		t.Logf("move %s%s%s", chess.SquareName(mv.From), chess.SquareName(mv.To), chess.PieceLetter(mv.Promo))
	}
}
