package tb5

import (
	"go-satranc/internal/chess"
	"testing"
)

func TestTmpCaptureDebug(t *testing.T) {
	p, err := chess.FromFEN("8/8/8/8/8/8/p7/K1kQ4 b - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	mv, ok := chess.Move{}, false
	for _, m := range chess.GenerateLegalMoves(&p) {
		if chess.SquareName(m.From) == "c1" && chess.SquareName(m.To) == "d1" {
			mv = m
			ok = true
		}
	}
	if !ok {
		t.Fatal("no capture")
	}
	child := p
	chess.MakeMove(&child, mv)
	t.Logf("child=%s", child.FEN())
	w, d, ok := threeFromBoard(&child)
	t.Logf("threeFromBoard = %d %d %v", w, d, ok)
}
