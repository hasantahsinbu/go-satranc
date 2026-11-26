package ai

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestSearchAvoidsReturningToRepeatedPosition(t *testing.T) {
	p := chess.NewGame()
	startHash := p.Hash
	sequence := []struct{ from, to string }{
		{"g1", "f3"}, {"g8", "f6"}, {"f3", "g1"},
	}
	for _, mv := range sequence {
		m := chess.Move{From: chess.ParseSquare(mv.from), To: chess.ParseSquare(mv.to)}
		found := false
		for _, legal := range chess.GenerateLegalMoves(&p) {
			if legal == m {
				m = legal
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("illegal setup move %s%s", mv.from, mv.to)
		}
		chess.MakeMove(&p, m)
	}
	history := map[uint64]int{startHash: 1}
	cfg := Profile{
		Name: "Repetition", MaxDepth: 3, TimeBudget: 200 * time.Millisecond,
		UseKillers: true, UseQuiescence: true, QuiescenceDepth: 2,
	}
	res := SearchDetailedWithHistory(p, cfg, time.Now().Add(200*time.Millisecond), nil, history)
	repeatMove := chess.Move{From: chess.ParseSquare("f6"), To: chess.ParseSquare("g8")}
	if res.Move == repeatMove {
		t.Fatalf("engine chose repeated position move %s%s", chess.SquareName(res.Move.From), chess.SquareName(res.Move.To))
	}
}
