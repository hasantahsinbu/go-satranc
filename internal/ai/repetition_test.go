package ai

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
)

// TestRepetitionThresholds records the rule-aware counts: claimable from the
// third occurrence, automatic from the fifth, never from a single prior one.
func TestRepetitionThresholds(t *testing.T) {
	cases := []struct {
		count     int
		claim     bool
		automatic bool
	}{
		{1, false, false}, {2, false, false}, {3, true, false},
		{4, true, false}, {5, true, true}, {6, true, true},
	}
	for _, tc := range cases {
		if got := repetitionDraw(tc.count); got != tc.claim {
			t.Errorf("count %d: repetitionDraw = %v, want %v", tc.count, got, tc.claim)
		}
		if got := automaticRepetitionDraw(tc.count); got != tc.automatic {
			t.Errorf("count %d: automatic = %v, want %v", tc.count, got, tc.automatic)
		}
	}
}

// TestRepetitionOnePriorWithWinningAlternative is the behavioural regression:
// with one prior occurrence (count 2) and a mate in one available, the search
// must find the mate rather than score the position as a draw. The old
// twofold threshold returned 0 before probing the position at all.
func TestRepetitionOnePriorWithWinningAlternative(t *testing.T) {
	pos, err := chess.FromFEN("6k1/5ppp/8/8/8/8/5PPP/R5K1 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	ClearTT()
	s := &searchCtx{
		cfg:      Medium,
		deadline: time.Now().Add(2 * time.Second),
		repeats:  map[uint64]int{pos.Hash: 2},
	}
	score := negamax(s, &pos, 3, -INF, INF, 0, 0)
	if score == 0 {
		t.Fatal("one prior occurrence was scored as a draw despite a mate in one")
	}
	if score < MATE-10 {
		t.Fatalf("expected a mate score, got %d", score)
	}
}

// TestRepetitionAutomaticFivefoldAndTT verifies that the forced threshold
// short-circuits to a draw and stores no draw score in the transposition table.
func TestRepetitionAutomaticFivefoldAndTT(t *testing.T) {
	pos, err := chess.FromFEN("6k1/5ppp/8/8/8/8/5PPP/R5K1 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	ClearTT()
	repeats := map[uint64]int{pos.Hash: 5}
	s := &searchCtx{cfg: Medium, deadline: time.Now().Add(2 * time.Second), repeats: repeats}
	if score := negamax(s, &pos, 3, -INF, INF, 0, 0); score != 0 {
		t.Fatalf("fivefold repetition score = %d, want 0", score)
	}
	key := RuleAwareKey(pos.Hash, pos.Halfmove, repeats[pos.Hash])
	if _, _, _, found := TTProbe(key, 3, -INF, INF, 0); found {
		t.Fatal("repetition draw score was stored in the TT")
	}
}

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
