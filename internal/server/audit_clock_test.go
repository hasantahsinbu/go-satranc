package server

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestAuditTimeoutUsesNonFlaggingSideMatingPossibility(t *testing.T) {
	tests := []struct {
		name string
		fen  string
		draw bool
	}{
		{name: "flagging queen cannot give bare king a win", fen: "7k/8/8/8/8/8/8/KQ6 w - - 0 1", draw: true},
		{name: "queen can mate", fen: "7k/8/8/8/8/8/8/KQ6 b - - 0 1"},
		{name: "flagging rook cannot give bare king a win", fen: "7k/8/8/8/8/8/8/KR6 w - - 0 1", draw: true},
		{name: "rook can mate", fen: "7k/8/8/8/8/8/8/KR6 b - - 0 1"},
		{name: "lone bishop cannot mate bare king", fen: "7k/8/8/8/8/8/8/KB6 b - - 0 1", draw: true},
		{name: "lone knight cannot mate bare king", fen: "7k/8/8/8/8/8/8/KN6 b - - 0 1", draw: true},
		{name: "two knights retain mating possibility", fen: "7k/8/8/8/8/8/8/KNN5 b - - 0 1"},
		{name: "bishop and knight retain mating possibility", fen: "7k/8/8/8/8/8/8/KBN5 b - - 0 1"},
		{name: "bishop can mate with opposing knight obstruction", fen: "1b4k1/8/8/8/8/8/8/4K1N1 w - - 0 1"},
		{name: "bare non flagging king always draws", fen: "8/8/8/8/8/8/6k1/2B1K1N1 w - - 0 1", draw: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := newGame("timeout-material", Settings{BaseSeconds: 60, Side: "white"})
			pos, err := chess.FromFEN(tc.fen)
			if err != nil {
				t.Fatal(err)
			}
			g.pos = pos
			g.clock.Active = pos.STM
			flagging := colorIndex(pos.STM)
			g.clock.Remaining[flagging] = time.Millisecond
			g.clock.LastTick = time.Now().Add(-time.Second)
			g.syncClock(time.Now())
			if !g.result.Over {
				t.Fatal("expired clock did not finish game")
			}
			if tc.draw {
				if g.result.Winner != 0 || g.result.Reason != "insufficient material on time" {
					t.Fatalf("result = %+v, want timeout material draw", g.result)
				}
			} else if want := pos.STM.Opponent(); g.result.Winner != want || g.result.Reason != "timeout" {
				t.Fatalf("result = %+v, want %v by timeout", g.result, want)
			}
		})
	}
}

func TestAuditFlagFallCannotBeOverwrittenByDrawClaim(t *testing.T) {
	g := newGame("flag-before-claim", Settings{BaseSeconds: 60, Side: "white"})
	g.claimableReason = "threefold repetition"
	g.clock.Remaining[0] = 0
	g.clock.LastTick = time.Now().Add(-time.Second)
	if g.ClaimDraw("threefold repetition") {
		t.Fatal("late draw claim reported success")
	}
	if !g.result.Over || g.result.Winner != chess.Black || g.result.Reason != "timeout" {
		t.Fatalf("late claim overwrote flag fall: %+v", g.result)
	}
}

func TestAuditApplyMoveBronsteinUsesThinkingTime(t *testing.T) {
	for _, tc := range []struct {
		name     string
		thought  time.Duration
		expected time.Duration
	}{
		{name: "short move fully refunded", thought: 500 * time.Millisecond, expected: 180 * time.Second},
		{name: "exact delay fully refunded", thought: 2 * time.Second, expected: 180 * time.Second},
		{name: "over delay capped", thought: 5 * time.Second, expected: 178 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newGame("bronstein-real-path", Settings{BaseSeconds: 180, DelaySeconds: 3, DelayType: "bronstein"})
			g.multiplayer = true
			g.clock = newClockWithDelay(180, 0, 3, "bronstein")
			g.clock.LastTick = time.Now().Add(-tc.thought)
			move, ok := findMove(g.pos, "e2", "e4")
			if !ok {
				t.Fatal("e2e4 is not legal in the initial position")
			}
			if !g.applyMove(move) {
				t.Fatal("legal move was rejected")
			}
			got := g.clock.Remaining[0]
			if delta := got - tc.expected; delta < -100*time.Millisecond || delta > 100*time.Millisecond {
				t.Fatalf("remaining = %v, want about %v (delta %v)", got, tc.expected, delta)
			}
		})
	}
}

func findMove(pos chess.Position, from, to string) (chess.Move, bool) {
	for _, move := range chess.GenerateLegalMoves(&pos) {
		if chess.SquareName(move.From) == from && chess.SquareName(move.To) == to && move.Promo == chess.Empty {
			return move, true
		}
	}
	return chess.Move{}, false
}
