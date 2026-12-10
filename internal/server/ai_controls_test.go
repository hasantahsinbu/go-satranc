package server

import (
	"testing"

	"go-satranc/internal/chess"
)

func TestBotResignAndDrawOffer(t *testing.T) {
	// Resignation ends the game with the bot as winner.
	g := newGame("bot-resign", Settings{TimeControl: "unlimited", Side: "white", Difficulty: "easy"})
	if !g.ResignByPlayer() {
		t.Fatal("resign rejected")
	}
	g.mu.Lock()
	result := g.result
	g.mu.Unlock()
	if !result.Over || result.Winner != chess.Black || result.Reason != "resignation" {
		t.Fatalf("resign result = %+v", result)
	}
	if g.ResignByPlayer() {
		t.Fatal("second resign accepted")
	}

	// The bot accepts a draw when it is clearly not winning.
	g2 := newGame("bot-draw-accept", Settings{TimeControl: "unlimited", Side: "white", Difficulty: "easy"})
	pos, err := chess.FromFEN("4k3/8/8/8/8/8/8/4K2Q w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	g2.pos = pos
	accepted, possible := g2.OfferDrawToAI()
	if !possible || !accepted {
		t.Fatalf("losing bot draw offer accepted=%v possible=%v", accepted, possible)
	}
	g2.mu.Lock()
	result = g2.result
	g2.mu.Unlock()
	if !result.Over || result.Winner != 0 || result.Reason != "draw agreed" {
		t.Fatalf("draw result = %+v", result)
	}

	// The bot refuses when it is winning, deterministically.
	g3 := newGame("bot-draw-refuse", Settings{TimeControl: "unlimited", Side: "black", Difficulty: "easy"})
	pos3, err := chess.FromFEN("4k3/8/8/8/8/8/8/4K2Q b - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	g3.pos = pos3
	g3.playerColor = chess.Black
	for i := 0; i < 2; i++ {
		accepted, possible := g3.OfferDrawToAI()
		if !possible || accepted {
			t.Fatalf("winning bot draw offer attempt %d accepted=%v possible=%v", i, accepted, possible)
		}
	}
	g3.mu.Lock()
	over := g3.result.Over
	g3.mu.Unlock()
	if over {
		t.Fatal("refused draw offer ended the game")
	}
}

func TestLiveEvalSmoothingIsBoundedAndStable(t *testing.T) {
	g := newGame("eval-smooth", Settings{TimeControl: "unlimited", Side: "white", Difficulty: "easy"})
	g.mu.Lock()
	first := g.stateLocked().Evaluation.Centipawns
	again := g.stateLocked().Evaluation.Centipawns
	g.mu.Unlock()
	if first != again {
		t.Fatalf("same position re-polled changed eval: %d -> %d", first, again)
	}

	pos, err := chess.FromFEN("4k3/8/8/8/8/8/8/4K2Q w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	g.mu.Lock()
	g.pos = pos
	g.hashes = map[uint64]int{pos.Hash: 1}
	next := g.stateLocked().Evaluation.Centipawns
	g.mu.Unlock()
	delta := next - first
	if delta < 0 {
		delta = -delta
	}
	if delta > 600 {
		t.Fatalf("smoothed eval jumped %dcp in one ply (%d -> %d)", delta, first, next)
	}
	if next <= first {
		t.Fatalf("winning queen position should improve eval: %d -> %d", first, next)
	}
}
