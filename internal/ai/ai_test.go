package ai

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestSearchReturnsLegalMove(t *testing.T) {
	p := chess.NewGame()
	mv := BestMove(p, Easy)
	for _, legal := range chess.GenerateLegalMoves(&p) {
		if mv == legal {
			return
		}
	}
	t.Fatalf("AI returned illegal move %v", mv)
}

func TestFindsMateInOne(t *testing.T) {
	p, err := chess.FromFEN("6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	mv := Search(p, Medium, time.Now().Add(3*time.Second))
	u := chess.MakeMove(&p, mv)
	if !chess.InCheck(&p) || !p.NoLegalMoves() {
		t.Fatalf("expected mate, got move %v (FEN %s)", mv, p.FEN())
	}
	chess.UnmakeMove(&p, mv, u)
}
