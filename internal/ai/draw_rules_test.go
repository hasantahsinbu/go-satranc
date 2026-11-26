package ai

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestSearchPrefersMateOverFiftyMoveDrawClock(t *testing.T) {
	p, err := chess.FromFEN("6k1/5ppp/8/8/8/8/8/R5K1 w - - 100 1")
	if err != nil {
		t.Fatal(err)
	}
	mv := Search(p, Hard, time.Now().Add(500*time.Millisecond))
	if mv.From != chess.ParseSquare("a1") || mv.To != chess.ParseSquare("a8") {
		t.Fatalf("expected a1a8 mate, got %s%s", chess.SquareName(mv.From), chess.SquareName(mv.To))
	}
}
