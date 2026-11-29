package ai

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestIterativeDeepeningFindsMate(t *testing.T) {
	ClearTT()
	// White has a forced mate in one with Ra8#.
	p, err := chess.FromFEN("6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	res := IterativeDeepening(p, Hard, time.Now().Add(2*time.Second), nil)
	from, to := res.Move.From, res.Move.To
	if from != chess.ParseSquare("a1") || to != chess.ParseSquare("a8") {
		t.Fatalf("expected a1a8 mate, got %s%s", chess.SquareName(from), chess.SquareName(to))
	}
	if res.Depth < 1 {
		t.Fatal("expected at least one completed iteration")
	}
}

func TestIterativeDeepeningCancellation(t *testing.T) {
	ClearTT()
	p, err := chess.FromFEN("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	cancel := make(chan struct{})
	close(cancel)
	start := time.Now()
	res := IterativeDeepening(p, Analysis, time.Now().Add(5*time.Second), cancel)
	if time.Since(start) > time.Second {
		t.Fatal("cancelled search did not unwind promptly")
	}
	_ = res
}

func TestHistoryAppliedWithoutKillers(t *testing.T) {
	ClearTT()
	p, err := chess.FromFEN("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	s := &searchCtx{cfg: Profile{UseHistory: true, HistoryScale: 2}, deadline: time.Now().Add(time.Second)}
	m := chess.Move{From: chess.ParseSquare("e2"), To: chess.ParseSquare("e4")}
	ci := colorIndex(p.STM)
	s.recordCutoff(&p, m, 1, 3)
	if got := s.history[ci][m.From][m.To]; got != int32(3*3*2) {
		t.Fatalf("history bonus not recorded without killers: %d", got)
	}
}

func TestIterativeDeepeningBulletBudget(t *testing.T) {
	ClearTT()
	p, err := chess.FromFEN("r1bqkbnr/pppp1ppp/2n5/4p3/4P3/5N2/PPPP1PPP/RNBQKB1R w KQkq - 2 3")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	cfg := Profile{
		Name: "Bullet", MaxDepth: 8, TimeBudget: 40 * time.Millisecond,
		UseKillers: true, UseQuiescence: true, QuiescenceDepth: 2, MaxCheckPlies: 3,
		UseNullMove: true, NullReduction: 3, LMRMinMove: 4, LMRMinDepth: 3,
		CaptureScale: 16, HistoryScale: 1, UseHistory: true,
	}
	res := IterativeDeepening(p, cfg, time.Now().Add(40*time.Millisecond), nil)
	elapsed := time.Since(start)
	if elapsed > 120*time.Millisecond {
		t.Fatalf("bullet search overran budget: %v", elapsed)
	}
	_ = res
}

// TestZugzwangNullVerification pins the null-move verification re-search.
// These positions were found by comparing null-enabled and null-disabled
// searches at fixed depth: before the fix the first one scored 385 cp with
// null move enabled but 283 cp without it — a false beta cutoff caused by a
// pass being better than any real move. After the fix both searches agree.
func TestZugzwangNullVerification(t *testing.T) {
	cases := []struct {
		name string
		fen  string
	}{
		{"forking_knights", "1nb1qb1r/1pk1B2p/1Np2p1n/rpP5/4P3/8/P2P1PPp/RQ2KBNR b KQ - 2 20"},
		{"cramped_black", "1nq4r/rpk1b2p/1Np1bp1n/1pP5/4P2R/P2P2PN/5P2/1RQ1KB2 b - - 8 32"},
		{"pawn_tension", "rnbqkb1r/ppppn2p/5p2/1PP1B3/Q5p1/8/P2PPPPP/RN2KBNR b KQkq - 1 8"},
	}
	cfg := Medium
	cfg.MaxDepth = 5
	cfg.TimeBudget = 6 * time.Second
	cfg.Randomness = 0
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pos, err := chess.FromFEN(tc.fen)
			if err != nil {
				t.Fatal(err)
			}
			search := func(useNull bool) SearchResult {
				c := cfg
				c.UseNullMove = useNull
				ClearTT()
				SetSearchSeed(1)
				return SearchDetailed(pos, c, time.Now().Add(c.TimeBudget), nil)
			}
			withNull := search(true)
			withoutNull := search(false)
			t.Logf("null: score=%d nodes=%d depth=%d; plain: score=%d nodes=%d depth=%d",
				withNull.Score, withNull.Nodes, withNull.Depth,
				withoutNull.Score, withoutNull.Nodes, withoutNull.Depth)
			diff := withNull.Score - withoutNull.Score
			if diff < 0 {
				diff = -diff
			}
			if diff > 20 {
				t.Fatalf("null-move cutoff was not verified: score with null=%d, without=%d (delta %d)",
					withNull.Score, withoutNull.Score, diff)
			}
			if withNull.Move == (chess.Move{}) || withoutNull.Move == (chess.Move{}) {
				t.Fatal("search returned no move in a legal zugzwang position")
			}
		})
	}
}

func TestCounterMoveBonus(t *testing.T) {
	p := chess.NewGame()
	s := &searchCtx{cfg: Profile{UseHistory: true}}
	m := chess.Move{From: chess.ParseSquare("g1"), To: chess.ParseSquare("f3")}
	ci := colorIndex(p.STM)
	s.counter[ci][m.To] = m
	if score := scoreMove(s, &p, m, chess.Move{}, 1); score < 10000 {
		t.Fatalf("counter move was not boosted: score=%d", score)
	}
}
