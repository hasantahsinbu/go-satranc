package tb5

import (
	"go-satranc/internal/chess"
	"testing"
)

func TestTmpAttack(t *testing.T) {
	p, err := chess.FromFEN("8/8/8/8/8/8/p7/K1kQ4 b - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	for _, sq := range []chess.Square{0, 1, 2, 3, 4, 5, 6, 7, 16, 17, 18, 19} {
		t.Logf("sq=%d pc=%d", sq, p.Board[sq])
	}
	mv := chess.Move{From: chess.ParseSquare("d1"), To: chess.ParseSquare("c1")}
	_ = chess.MakeMove(&p, mv)
	t.Logf("after kings=%v board2=%d board3=%d board4=%d", p.KingSq, p.Board[2], p.Board[3], p.Board[4])
	t.Logf("attacked c1=%v d1=%v", chess.IsSquareAttacked(&p, 2, chess.White), chess.IsSquareAttacked(&p, 3, chess.White))
}
