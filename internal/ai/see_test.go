package ai

import (
	"testing"

	"go-satranc/internal/chess"
)

func TestStaticExchangeEvaluation(t *testing.T) {
	good, err := chess.FromFEN("4k3/8/8/4q3/4R3/8/8/4K3 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	goodMove := chess.Move{From: chess.ParseSquare("e4"), To: chess.ParseSquare("e5"), Flags: chess.FlagCapture}
	found := false
	for _, m := range chess.GenerateLegalMoves(&good) {
		if m == goodMove || (m.From == goodMove.From && m.To == goodMove.To) {
			goodMove = m
			found = true
			break
		}
	}
	if !found || StaticExchange(&good, goodMove) <= 0 {
		t.Fatalf("expected favorable SEE, got %d", StaticExchange(&good, goodMove))
	}

	bad, err := chess.FromFEN("8/8/8/4k3/3p4/3Q4/8/4K3 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	badMove := chess.Move{From: chess.ParseSquare("d3"), To: chess.ParseSquare("d4"), Flags: chess.FlagCapture}
	found = false
	for _, m := range chess.GenerateLegalMoves(&bad) {
		if m.From == badMove.From && m.To == badMove.To {
			badMove = m
			found = true
			break
		}
	}
	if !found || StaticExchange(&bad, badMove) >= 0 {
		t.Fatalf("expected unfavorable SEE, got %d", StaticExchange(&bad, badMove))
	}
}
