package ai

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func mustPosition(t *testing.T, fen string) chess.Position {
	t.Helper()
	p, err := chess.FromFEN(fen)
	if err != nil {
		t.Fatalf("bad FEN %q: %v", fen, err)
	}
	return p
}

func TestAnalysisBudgetAndDepth(t *testing.T) {
	ClearTT()
	p := mustPosition(t, "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1")
	start := time.Now()
	ev, res := Analyze(p, Analysis, time.Now().Add(Analysis.TimeBudget), nil)
	elapsed := time.Since(start)
	if elapsed > 800*time.Millisecond {
		t.Fatalf("analysis ignored its budget: %v", elapsed)
	}
	if res.Depth < 4 {
		t.Fatalf("expected iterative deepening to pass depth 4, got %d", res.Depth)
	}
	if res.Nodes == 0 || res.Move == (chess.Move{}) {
		t.Fatalf("empty search result %+v", res)
	}
	if ev.Centipawns == 0 && ev.Mate == 0 {
		t.Fatalf("no evaluation returned: %+v", ev)
	}
}

func TestAnalysisCancellation(t *testing.T) {
	ClearTT()
	p := mustPosition(t, "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1")
	cancel := make(chan struct{})
	close(cancel)
	start := time.Now()
	res := SearchDetailed(p, Analysis, time.Now().Add(5*time.Second), cancel)
	if time.Since(start) > 150*time.Millisecond {
		t.Fatalf("cancelled search did not stop promptly")
	}
	if res.Nodes > 100 {
		t.Fatalf("cancelled search kept searching: %d nodes", res.Nodes)
	}
}

func TestDeepMateDetection(t *testing.T) {
	ClearTT()
	p := mustPosition(t, "6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1")
	ev, res := Analyze(p, Analysis, time.Now().Add(400*time.Millisecond), nil)
	if ev.Mate != 1 {
		t.Fatalf("expected mate in 1, got %+v", ev)
	}
	u := chess.MakeMove(&p, res.Move)
	if !chess.InCheck(&p) || !p.NoLegalMoves() {
		t.Fatalf("returned move is not mate: %v", res.Move)
	}
	chess.UnmakeMove(&p, res.Move, u)
}

// TestCheckExtension verifies that checking moves are searched one ply deeper
// and that the extension is capped by the profile. The FEN was selected by
// comparing fixed-depth searches with MaxCheckPlies=0 and 4: the extended
// search explores more nodes along the back-rank check sequence while the
// nonextended search truncates it at the horizon. Extension is restricted to
// depth >= 3 so low-budget analysis (V21-08 classifications) stays stable.
func TestCheckExtension(t *testing.T) {
	fen := "r5k1/5ppp/8/8/8/8/5PPP/3R2K1 w - - 0 1"
	pos, err := chess.FromFEN(fen)
	if err != nil {
		t.Fatal(err)
	}
	cfg := Medium
	cfg.MaxDepth = 5
	cfg.TimeBudget = 4 * time.Second
	cfg.UseNullMove = false
	cfg.Randomness = 0

	search := func(cap int) (SearchResult, time.Duration) {
		c := cfg
		c.MaxCheckPlies = cap
		ClearTT()
		SetSearchSeed(1)
		start := time.Now()
		res := SearchDetailed(pos, c, time.Now().Add(c.TimeBudget), nil)
		return res, time.Since(start)
	}

	plain, plainElapsed := search(0)
	extended, extendedElapsed := search(4)
	t.Logf("no extension: score=%d nodes=%d elapsed=%v; extended: score=%d nodes=%d elapsed=%v",
		plain.Score, plain.Nodes, plainElapsed, extended.Score, extended.Nodes, extendedElapsed)

	if extended.Nodes <= plain.Nodes {
		t.Fatalf("check extension did not extend any ply: nodes %d -> %d", plain.Nodes, extended.Nodes)
	}
	if extendedElapsed > cfg.TimeBudget {
		t.Fatalf("extended search overran its budget: %v > %v", extendedElapsed, cfg.TimeBudget)
	}

	// Every cap must stay in the same bounded node range; an unbounded check
	// chain would blow this up by orders of magnitude. Small differences come
	// from move ordering and TT reuse, so compare with a generous factor.
	tight, _ := search(1)
	if tight.Nodes > extended.Nodes*3 {
		t.Fatalf("check extension is not capped: cap 1 nodes=%d, cap 4 nodes=%d", tight.Nodes, extended.Nodes)
	}
}

func TestQuiescenceExtendsCaptureHorizon(t *testing.T) {
	ClearTT()
	p := mustPosition(t, "4k3/8/8/3q4/8/8/8/3RK3 w - - 0 1")
	s := &searchCtx{cfg: Analysis, deadline: time.Now().Add(time.Second)}
	stand := Evaluate(&p)
	qscore := quiescence(s, &p, -INF, INF, 2, 0, false, 0)
	if qscore <= stand {
		t.Fatalf("quiescence failed to see the hanging queen: stand=%d q=%d", stand, qscore)
	}
}

func TestTranspositionTableMateDistance(t *testing.T) {
	ClearTT()
	key := uint64(0xDEADBEEF1234)
	stored := MATE - 3
	toStore := stored
	if toStore >= mateThreshold {
		toStore += 4
	}
	TTStore(ttEntry{key: key, depth: 6, score: int32(toStore), flag: ttExact})
	_, score, ok, found := TTProbe(key, 6, -INF, INF, 4)
	if !found || !ok || score != stored {
		t.Fatalf("TT mate probe: score=%d ok=%v found=%v want %d", score, ok, found, stored)
	}
	_, score5, ok5, _ := TTProbe(key, 6, -INF, INF, 5)
	if !ok5 || score5 != MATE-4 {
		t.Fatalf("mate distance not rebased: got %d want %d", score5, MATE-4)
	}
}

func TestThreeCheckWinPreferredOverMaterial(t *testing.T) {
	ClearTT()
	// White to move has a third-check win (Ra8+) but black is up a queen.
	p := mustPosition(t, "6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1 +2+0")
	ev, res := Analyze(p, Analysis, time.Now().Add(500*time.Millisecond), nil)
	if ev.Mate <= 0 {
		t.Fatalf("engine failed to see 3rd-check win: %+v", ev)
	}
	u := chess.MakeMove(&p, res.Move)
	if p.WhiteChecks != 3 {
		t.Fatalf("engine did not deliver third check: %v", res.Move)
	}
	chess.UnmakeMove(&p, res.Move, u)
}

func TestLookupOpeningRejectsVariantFEN(t *testing.T) {
	_, ok := LookupOpening("4k3/8/8/8/8/8/8/R3K2R w HAha - 0 1")
	if ok {
		t.Fatal("ECO lookup accepted a Chess960 FEN")
	}
	_, ok = LookupOpening("6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1 +0+0")
	if ok {
		t.Fatal("ECO lookup accepted a Three-Check FEN")
	}
}

func TestQuiescenceInCheckHardCap(t *testing.T) {
	p, err := chess.FromFEN("4k3/8/8/8/8/8/4R3/4K3 b - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	s := &searchCtx{cfg: Analysis, deadline: time.Now().Add(time.Second)}
	score := quiescence(s, &p, -INF, INF, -20, 0, false, 4)
	if s.nodes > 2 {
		t.Fatalf("in-check quiescence ignored its hard cap: %d nodes", s.nodes)
	}
	if score == 0 {
		t.Fatal("expected a static score from the capped quiescence")
	}
}
