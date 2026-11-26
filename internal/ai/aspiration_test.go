package ai

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestAspirationWindowsDoNotReduceSearchDepth(t *testing.T) {
	p := chess.NewGame()
	res := IterativeDeepening(p, Analysis, time.Now().Add(300*time.Millisecond), nil)
	if res.Depth < 3 {
		t.Fatalf("aspiration windows reduced completed depth: %d", res.Depth)
	}
	if res.Move == (chess.Move{}) {
		t.Fatal("aspiration windows returned no move")
	}
}

func TestAspirationWindowsKeepMateDetection(t *testing.T) {
	p, err := chess.FromFEN("6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	mv := Search(p, Hard, time.Now().Add(300*time.Millisecond))
	if mv.From != chess.ParseSquare("a1") || mv.To != chess.ParseSquare("a8") {
		t.Fatalf("aspiration windows missed mate")
	}
}
