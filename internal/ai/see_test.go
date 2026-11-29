package ai

import (
	"testing"
	"time"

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

// TestQuiescenceDeltaAndSEEPruning verifies that delta and SEE pruning cut
// hopeless captures without changing the score. The kiwipete position has eight
// captures; at alpha=0 both pruners together reduce the qsearch node count
// while the returned score is unchanged.
func TestQuiescenceDeltaAndSEEPruning(t *testing.T) {
	pos, err := chess.FromFEN("r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	run := func(prune bool) (int, uint64) {
		cfg := Medium
		cfg.UseDeltaPruning, cfg.UseSEEPruning = prune, prune
		s := &searchCtx{cfg: cfg, deadline: time.Now().Add(3 * time.Second)}
		score := quiescence(s, &pos, 0, INF, 2, 0, false, 0)
		return score, s.nodes
	}
	plainScore, plainNodes := run(false)
	prunedScore, prunedNodes := run(true)
	t.Logf("qsearch: nodes %d -> %d, score %d -> %d", plainNodes, prunedNodes, plainScore, prunedScore)
	if prunedNodes >= plainNodes {
		t.Fatalf("pruning did not reduce qsearch nodes: %d -> %d", plainNodes, prunedNodes)
	}
	if prunedScore != plainScore {
		t.Fatalf("pruning changed the score: %d -> %d", plainScore, prunedScore)
	}
}

// TestQuiescenceKeepsCapturesInCheck guards the explicit exception: while in
// check every legal reply, including captures, must be searched regardless of
// delta or SEE pruning.
func TestQuiescenceKeepsCapturesInCheck(t *testing.T) {
	pos, err := chess.FromFEN("4k3/8/8/3q4/4R3/8/8/4K3 b - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	if !chess.InCheck(&pos) {
		t.Fatal("test position must have the side to move in check")
	}
	captures := 0
	for _, m := range chess.GenerateLegalMoves(&pos) {
		if m.Flags.Has(chess.FlagCapture) || m.Flags.Has(chess.FlagEnPassant) {
			captures++
		}
	}
	if captures == 0 {
		t.Fatal("test position must offer a capture while in check")
	}
	run := func(prune bool) (int, uint64) {
		cfg := Medium
		cfg.UseDeltaPruning, cfg.UseSEEPruning = prune, prune
		s := &searchCtx{cfg: cfg, deadline: time.Now().Add(3 * time.Second)}
		score := quiescence(s, &pos, 0, INF, 2, 0, false, 0)
		return score, s.nodes
	}
	plainScore, plainNodes := run(false)
	prunedScore, prunedNodes := run(true)
	if prunedScore != plainScore || prunedNodes != plainNodes {
		t.Fatalf("in-check replies were pruned: score %d/%d nodes %d/%d",
			plainScore, prunedScore, plainNodes, prunedNodes)
	}
}

// TestQuiescencePruningKeepsTactics confirms the tactical suite's forced mate
// is still found with pruning enabled — no winning sacrifice is pruned away.
func TestQuiescencePruningKeepsTactics(t *testing.T) {
	fen := "6k1/5ppp/8/8/8/8/5PPP/R5K1 w - - 0 1"
	pos, err := chess.FromFEN(fen)
	if err != nil {
		t.Fatal(err)
	}
	for _, prune := range []bool{false, true} {
		cfg := Medium
		cfg.UseDeltaPruning, cfg.UseSEEPruning = prune, prune
		ClearTT()
		SetSearchSeed(1)
		res := SearchDetailed(pos, cfg, time.Now().Add(2*time.Second), nil)
		if res.Move.From != chess.ParseSquare("a1") || res.Move.To != chess.ParseSquare("a8") {
			t.Fatalf("prune=%v missed Ra8# move: %+v", prune, res.Move)
		}
	}
}
