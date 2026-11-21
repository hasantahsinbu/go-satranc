package ai

import (
	"testing"

	"go-satranc/internal/chess"
)

func TestEvaluatePositionPerspective(t *testing.T) {
	start := chess.NewGame()
	if ev := EvaluatePosition(&start); ev.Centipawns != 0 || ev.Mate != 0 {
		t.Fatalf("unexpected start evaluation %+v", ev)
	}
	p, err := chess.FromFEN("6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	if ev := EvaluatePosition(&p); ev.Centipawns <= 0 {
		t.Fatalf("white should be ahead, got %+v", ev)
	}
	p2 := p.Clone()
	p2.STM = chess.Black
	if ev, ev2 := EvaluatePosition(&p), EvaluatePosition(&p2); ev.Centipawns != ev2.Centipawns {
		t.Fatalf("evaluation must always be from white's view: %+v vs %+v", ev, ev2)
	}
}

func TestFromScoreMate(t *testing.T) {
	if ev := FromScore(MATE-3, chess.White); ev.Mate != 2 || ev.Centipawns != 0 {
		t.Fatalf("white mate in 2 expected, got %+v", ev)
	}
	if ev := FromScore(MATE-5, chess.Black); ev.Mate != -3 || ev.Centipawns != 0 {
		t.Fatalf("black mate in 3 expected, got %+v", ev)
	}
	if ev := FromScore(125, chess.Black); ev.Centipawns != -125 || ev.Mate != 0 {
		t.Fatalf("centipawn conversion expected, got %+v", ev)
	}
}
