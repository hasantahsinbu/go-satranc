package ai

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func auditPosition(t *testing.T, fen string) chess.Position {
	t.Helper()
	p, err := chess.FromFEN(fen)
	if err != nil {
		t.Fatalf("invalid audit FEN %q: %v", fen, err)
	}
	return p
}

func auditOnlyLegalMove(t *testing.T, p *chess.Position) chess.Move {
	t.Helper()
	moves := chess.GenerateLegalMoves(p)
	if len(moves) != 1 {
		t.Fatalf("fixture has %d legal moves, want one", len(moves))
	}
	return moves[0]
}

func TestAuditSingleMoveScorePerspectiveAndAutomaticDraws(t *testing.T) {
	p := auditPosition(t, "8/8/8/8/8/8/8/K1kq4 w - - 0 1")
	only := auditOnlyLegalMove(t, &p)
	res := IterativeDeepening(p, Levels[9], time.Now().Add(time.Second), nil)
	if res.Move != only || res.Score >= 0 {
		t.Errorf("forced move score from wrong perspective: %+v", res)
	}
	u := chess.MakeMove(&p, only)
	want := -evaluateForSearch(&p, Levels[9])
	chess.UnmakeMove(&p, only, u)
	if res.Score != want {
		t.Errorf("forced move score=%d, want %d", res.Score, want)
	}

	for _, tc := range []struct {
		name, fen string
		history   map[uint64]int
	}{
		{"seventy-five-move", "8/8/8/8/8/8/8/K1kq4 w - - 149 1", nil},
		{"bare-kings", "5K2/5q2/8/8/8/2k5/8/8 w - - 0 1", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := auditPosition(t, tc.fen)
			auditOnlyLegalMove(t, &p)
			res := IterativeDeepening(p, Levels[9], time.Now().Add(time.Second), nil)
			if res.Move == (chess.Move{}) || res.Score != 0 || res.Depth != 1 {
				t.Errorf("forced draw result=%+v, want legal move, score 0, depth 1", res)
			}
		})
	}

	p = auditPosition(t, "8/8/8/8/8/8/8/K1kq4 w - - 0 1")
	only = auditOnlyLegalMove(t, &p)
	u = chess.MakeMove(&p, only)
	after := p.Clone()
	chess.UnmakeMove(&p, only, u)
	history := map[uint64]int{after.Hash: 2}
	res = SearchDetailedWithHistory(p, Levels[9], time.Now().Add(time.Second), nil, history)
	if res.Move != only || res.Score != 0 {
		t.Errorf("forced third repetition result=%+v, want legal move and draw score", res)
	}
}

func TestAuditSingleMoveCancellationReturnsLegalDepthZeroFallback(t *testing.T) {
	p := auditPosition(t, "8/8/8/8/8/8/8/K1kq4 w - - 0 1")
	only := auditOnlyLegalMove(t, &p)
	cancel := make(chan struct{})
	close(cancel)
	res := IterativeDeepening(p, Levels[9], time.Now().Add(time.Second), cancel)
	if res.Move != only || res.Score != 0 || res.Depth != 0 || res.Nodes != 0 {
		t.Errorf("cancelled forced search=%+v, want legal depth-0 fallback", res)
	}
	res = IterativeDeepening(p, Levels[9], time.Now().Add(-time.Second), nil)
	if res.Move != only || res.Score != 0 || res.Depth != 0 || res.Nodes != 0 {
		t.Errorf("expired forced search=%+v, want legal depth-0 fallback", res)
	}
}

func TestAuditAllLevelsPreserveLegalFallbacks(t *testing.T) {
	start := chess.NewGame()
	one := auditPosition(t, "8/8/8/8/8/8/8/K1kq4 w - - 0 1")
	only := auditOnlyLegalMove(t, &one)
	mate := auditPosition(t, "R5k1/5ppp/8/8/8/8/8/6K1 b - - 1 1")
	for i, cfg := range Levels {
		cancel := make(chan struct{})
		close(cancel)
		res := IterativeDeepening(start, cfg, time.Now().Add(time.Second), cancel)
		legal := false
		for _, m := range chess.GenerateLegalMoves(&start) {
			if m == res.Move {
				legal = true
				break
			}
		}
		if !legal || res.Depth != 0 || res.Nodes != 0 {
			t.Errorf("level %d cancelled start returned illegal/false-search result %+v", i+1, res)
		}
		res = IterativeDeepening(one, cfg, time.Now().Add(time.Second), nil)
		if res.Move != only || res.Depth != 1 {
			t.Errorf("level %d forced move result %+v", i+1, res)
		}
		res = IterativeDeepening(one, cfg, time.Now().Add(time.Second), cancel)
		if res.Move != only || res.Depth != 0 || res.Nodes != 0 {
			t.Errorf("level %d cancelled forced fallback %+v", i+1, res)
		}
		res = IterativeDeepening(mate, cfg, time.Now().Add(time.Second), nil)
		if res.Move != (chess.Move{}) || res.Score != -MATE {
			t.Errorf("level %d checkmate result %+v", i+1, res)
		}
	}
}

func TestAuditZeroMoveCheckmateScore(t *testing.T) {
	mate := auditPosition(t, "R5k1/5ppp/8/8/8/8/8/6K1 b - - 1 1")
	if !chess.InCheck(&mate) || !mate.NoLegalMoves() {
		t.Fatal("fixture is not checkmate")
	}
	res := IterativeDeepening(mate, Levels[9], time.Now().Add(time.Second), nil)
	if res.Move != (chess.Move{}) || res.Score != -MATE || res.Depth != 0 {
		t.Errorf("checkmate result=%+v, want zero move and -MATE", res)
	}

	stalemate := auditPosition(t, "8/8/8/8/8/1q6/2k5/K7 w - - 0 1")
	if chess.InCheck(&stalemate) || !stalemate.NoLegalMoves() {
		t.Fatal("fixture is not stalemate")
	}
	res = IterativeDeepening(stalemate, Levels[9], time.Now().Add(time.Second), nil)
	if res.Move != (chess.Move{}) || res.Score != 0 {
		t.Errorf("stalemate result=%+v, want zero move and draw score", res)
	}
}

func TestAuditAtomicDoubleExplosionIsTerminalDraw(t *testing.T) {
	p := auditPosition(t, "8/p7/8/2K1k3/3p4/8/P2R3P/8 w - - 0 1 +atomic")
	var capture chess.Move
	for _, m := range chess.GenerateLegalMoves(&p) {
		if m.From == chess.ParseSquare("d2") && m.To == chess.ParseSquare("d4") {
			capture = m
		}
	}
	chess.MakeMove(&p, capture)
	if !chess.AtomicDraw(&p) {
		t.Fatal("fixture is not an Atomic double-explosion draw")
	}
	if score, terminal := variantTerminalScore(&p, 1); !terminal || score != 0 {
		t.Errorf("variantTerminalScore=%d/%v, want 0/true", score, terminal)
	}
	s := &searchCtx{cfg: Medium, deadline: time.Now().Add(time.Second)}
	if score := negamax(s, &p, 1, -INF, INF, 1, 0); score != 0 {
		t.Errorf("negamax continued past Atomic draw with score %d", score)
	}
	res := IterativeDeepening(p, Levels[9], time.Now().Add(time.Second), nil)
	if res.Move != (chess.Move{}) || res.Score != 0 || res.Depth != 0 {
		t.Errorf("root Atomic draw search=%+v, want zero move and draw score", res)
	}
	analysis := AnalyzePosition(&p, "atomic", 1, 100*time.Millisecond)
	if len(analysis.Lines) != 0 || analysis.MateIn != 0 || analysis.EvalCp != 0 {
		t.Errorf("Atomic draw analysis published continuation: %+v", analysis)
	}
}

func TestAuditQuiescenceAutomaticDraws(t *testing.T) {
	t.Run("bare-king capture", func(t *testing.T) {
		p := auditPosition(t, "5K2/5q2/8/8/8/2k5/8/8 w - - 0 1")
		s := &searchCtx{cfg: Medium, deadline: time.Now().Add(time.Second)}
		if score := quiescence(s, &p, -INF, INF, 2, 0, true, 0); score != 0 {
			t.Errorf("bare-king quiescence draw scored %d", score)
		}
	})
	t.Run("seventy-five-move", func(t *testing.T) {
		p := auditPosition(t, "8/8/8/8/8/8/K7/2kq4 b - - 150 2")
		s := &searchCtx{cfg: Medium, deadline: time.Now().Add(time.Second)}
		if score := quiescence(s, &p, -INF, INF, 0, 0, true, 0); score != 0 {
			t.Errorf("75-move quiescence draw scored %d", score)
		}
	})
	t.Run("checkmate-precedence", func(t *testing.T) {
		p := auditPosition(t, "R5k1/5ppp/8/8/8/8/8/6K1 b - - 150 2")
		s := &searchCtx{cfg: Medium, deadline: time.Now().Add(time.Second)}
		if score := quiescence(s, &p, -INF, INF, 0, 0, true, 0); score != -MATE {
			t.Errorf("150th-ply checkmate scored %d, want %d", score, -MATE)
		}
	})
}

func TestAuditStarvedMultiPVPublishesNoLines(t *testing.T) {
	p := chess.NewGame()
	result := AnalyzePosition(&p, "standard", 1, time.Nanosecond)
	if result.CompletedDepth != 0 || len(result.Lines) != 0 || result.EvalCp != 0 || result.MateIn != 0 {
		t.Errorf("starved analysis published fabricated results: %+v", result)
	}
	cfg := Analysis
	candidates := searchMultiPV(p, cfg, time.Now().Add(-time.Second), nil, 1, NewTTSearch(), nil)
	if candidates != nil {
		t.Errorf("starved MultiPV returned unsearched candidates: %+v", candidates)
	}
}

func TestAuditVariantBonusPerspective(t *testing.T) {
	koth := auditPosition(t, "k7/8/8/8/8/3K4/8/8 b - - 0 1 +koth")
	base := evaluate(&koth, true)
	bonus := kothKingCenterBonus(&koth)
	if delta := evaluateForSearch(&koth, Profile{}) - base; delta != -bonus {
		t.Errorf("black KOTH bonus delta=%d, want %d", delta, -bonus)
	}
	koth.STM = chess.White
	base = evaluate(&koth, true)
	if delta := evaluateForSearch(&koth, Profile{}) - base; delta != bonus {
		t.Errorf("white KOTH bonus delta=%d, want %d", delta, bonus)
	}

	atomic := auditPosition(t, "4k3/8/8/8/8/8/8/R3K3 b - - 0 1 +atomic")
	base = evaluate(&atomic, true)
	bonus = atomicEvalBonus(&atomic)
	if delta := evaluateForSearch(&atomic, Profile{}) - base; delta != -bonus {
		t.Errorf("black Atomic bonus delta=%d, want %d", delta, -bonus)
	}
	atomic.STM = chess.White
	base = evaluate(&atomic, true)
	if delta := evaluateForSearch(&atomic, Profile{}) - base; delta != bonus {
		t.Errorf("white Atomic bonus delta=%d, want %d", delta, bonus)
	}
}

func TestAuditThreeCheckFastCheckAttacker(t *testing.T) {
	p := auditPosition(t, "6k1/8/8/8/8/8/8/R5K1 w - - 0 1")
	whiteCheck := chess.Move{From: chess.ParseSquare("a1"), To: chess.ParseSquare("a8")}
	if !moveGivesCheckFast(&p, whiteCheck) {
		t.Error("White Ra8+ was not recognized")
	}

	p = auditPosition(t, "r5k1/8/8/8/8/8/8/6K1 b - - 0 1")
	blackCheck := chess.Move{From: chess.ParseSquare("a8"), To: chess.ParseSquare("a1")}
	if !moveGivesCheckFast(&p, blackCheck) {
		t.Error("Black Ra1+ was not recognized")
	}

	p = auditPosition(t, "r5k1/8/8/8/8/8/8/6K1 w - - 0 1")
	quiet := chess.Move{From: chess.ParseSquare("g1"), To: chess.ParseSquare("g2")}
	if moveGivesCheckFast(&p, quiet) {
		t.Error("opponent's own rook produced a phantom check")
	}
}
