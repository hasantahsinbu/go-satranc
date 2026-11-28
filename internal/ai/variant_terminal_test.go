package ai

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestVariantPositionsAreNotDeadByMaterial(t *testing.T) {
	for _, fen := range []string{
		"8/8/8/8/8/8/6k1/4K1N1 w - - 0 1 +koth",
		"8/8/8/8/8/8/6k1/4K1N1 w - - 0 1 +0+0",
	} {
		p, err := chess.FromFEN(fen)
		if err != nil {
			t.Fatal(err)
		}
		if !chess.InsufficientMaterial(&p) {
			t.Errorf("fixture is not thin material: %s", fen)
		}
		if p.IsStandardChess() {
			t.Errorf("variant treated as standard: %s", fen)
		}
	}
}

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
