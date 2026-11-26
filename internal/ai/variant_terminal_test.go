package ai

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestKOTHSearchWithBareKingsSeeksCenter(t *testing.T) {
	p, err := chess.FromFEN("8/8/8/8/8/2K5/8/4k3 w - - 0 1 +koth")
	if err != nil {
		t.Fatal(err)
	}
	mv := Search(p, Hard, time.Now().Add(300*time.Millisecond))
	if mv.From != chess.ParseSquare("c3") || mv.To != chess.ParseSquare("d4") {
		t.Fatalf("expected c3d4 KOTH win, got %s%s", chess.SquareName(mv.From), chess.SquareName(mv.To))
	}
}
