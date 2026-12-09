package tb5

import (
	"go-satranc/internal/chess"
	"testing"
)

func TestTmpSafety(t *testing.T) {
	p, err := chess.FromFEN("8/8/8/8/8/8/p7/K1kQ4 b - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	mv := chess.Move{From: chess.ParseSquare("d1"), To: chess.ParseSquare("c1")}
	_ = chess.MakeMove(&p, mv)
	t.Logf("after=%s kings=%v,%v attackedC1=%v attackedD1=%v", p.FEN(), p.KingSq[0], p.KingSq[1], chess.IsSquareAttacked(&p, chess.ParseSquare("c1"), chess.White), chess.IsSquareAttacked(&p, chess.ParseSquare("d1"), chess.White))
	t.Logf("safe=%v", func() bool { return !chess.IsSquareAttacked(&p, p.KingSq[1], chess.White) }())
}
