package ai

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestPVSFindsMateAndLegalMove(t *testing.T) {
	mate, err := chess.FromFEN("6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	mv := Search(mate, Hard, time.Now().Add(300*time.Millisecond))
	if mv.From != chess.ParseSquare("a1") || mv.To != chess.ParseSquare("a8") {
		t.Fatalf("PVS missed mate: %s%s", chess.SquareName(mv.From), chess.SquareName(mv.To))
	}
	p := chess.NewGame()
	mv = Search(p, Medium, time.Now().Add(200*time.Millisecond))
	if mv == (chess.Move{}) {
		t.Fatal("PVS returned empty move from legal position")
	}
}
