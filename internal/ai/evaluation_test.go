package ai

import (
	"testing"

	"go-satranc/internal/chess"
)

func TestPSTIndexMatchesAuthoredLayout(t *testing.T) {
	cases := []struct {
		name  string
		sq    chess.Square
		color chess.Color
		want  int
	}{
		{"white e2", chess.ParseSquare("e2"), chess.White, 12},
		{"black e7", chess.ParseSquare("e7"), chess.Black, 12},
		{"white e1", chess.ParseSquare("e1"), chess.White, 4},
		{"black e8", chess.ParseSquare("e8"), chess.Black, 4},
	}
	for _, tc := range cases {
		if got := pstIndex(tc.sq, tc.color); got != tc.want {
			t.Errorf("%s: pstIndex = %d, want %d", tc.name, got, tc.want)
		}
	}
	withPawn := func(square string) chess.Position {
		p, err := chess.FromFEN("4k3/8/8/8/8/8/4P3/4K3 w - - 0 1")
		if err != nil {
			t.Fatal(err)
		}
		_ = square
		return p
	}
	advanced, backward := withPawn("e4"), withPawn("e3")
	advanced.Board[chess.ParseSquare("e4")] = chess.WP
	advanced.Board[chess.ParseSquare("e2")] = 0
	backward.Board[chess.ParseSquare("e3")] = chess.WP
	backward.Board[chess.ParseSquare("e2")] = 0
	if Evaluate(&advanced) <= Evaluate(&backward) {
		t.Fatal("pawn advancement is not monotonic after PST correction")
	}
}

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
