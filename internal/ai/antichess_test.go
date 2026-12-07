package ai

import (
	"strings"
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func antichessPosition(t *testing.T, fen string) chess.Position {
	t.Helper()
	p, err := chess.FromFEN(fen)
	if err != nil {
		t.Fatalf("FromFEN(%q): %v", fen, err)
	}
	if !p.IsAntichess() {
		t.Fatalf("%q is not Antichess", fen)
	}
	return p
}

func TestAntichessEvalSignAndMaterialShedding(t *testing.T) {
	// White owns an extra queen, so the side to move is materially overloaded
	// under Antichess scoring and must score negative.
	white := antichessPosition(t, "4k3/8/8/8/8/8/8/3QK3 w - - 0 1 +antichess")
	if score := antichessEval(&white); score >= 0 {
		t.Fatalf("White with an extra queen should score negative, got %d", score)
	}
	// The same board with Black to move is positive for Black.
	black := antichessPosition(t, "4k3/8/8/8/8/8/8/3QK3 b - - 0 1 +antichess")
	if score := antichessEval(&black); score <= 0 {
		t.Fatalf("Black to move should score positive, got %d", score)
	}
	// Removing White's queen must raise White's own score (shedding material).
	shed := antichessPosition(t, "4k3/8/8/8/8/8/8/4K3 w - - 0 1 +antichess")
	if antichessEval(&shed) <= antichessEval(&white) {
		t.Fatalf("shedding the queen did not improve White's score: %d vs %d",
			antichessEval(&shed), antichessEval(&white))
	}
	if score := antichessEval(&white); score < -19000 || score > 19000 {
		t.Fatalf("evaluation is not bounded: %d", score)
	}
}

func TestAntichessSearchShedsMaterial(t *testing.T) {
	// White can shuffle the queen, but leaving the king at home invites the
	// black knight to capture the queen (a material shed under this scoring).
	p := antichessPosition(t, "4k3/8/8/8/8/6n1/8/4K2Q w - - 0 1 +antichess")
	cfg := Levels[6]
	cfg.Workers = 1
	res := SearchDetailed(p, cfg, time.Now().Add(600*time.Millisecond), nil)
	if res.Move == (chess.Move{}) {
		t.Fatal("search returned no move")
	}
	legal := false
	for _, m := range chess.GenerateLegalMoves(&p) {
		if m == res.Move {
			legal = true
			break
		}
	}
	if !legal {
		t.Fatalf("search returned illegal move %v", res.Move)
	}
	if chess.PieceType(p.Board[res.Move.From]) != chess.King {
		t.Fatalf("expected a king move that sheds the queen, got %s", moveUCI(res.Move))
	}
}

func TestAntichessNoMoveIsAWinForSideToMove(t *testing.T) {
	p := antichessPosition(t, "4k3/8/8/8/8/p7/P7/8 w - - 0 1 +antichess")
	if !p.NoLegalMoves() {
		t.Fatal("test position should have no legal moves")
	}
	res := SearchDetailed(p, Levels[5], time.Now().Add(200*time.Millisecond), nil)
	if res.Score < mateThreshold {
		t.Fatalf("moveless Antichess must score as a win for the side to move, got %d", res.Score)
	}
	s := &searchCtx{deadline: time.Now().Add(time.Second), cfg: Levels[5], repeats: map[uint64]int{}}
	if score := quiescence(s, &p, -INF, INF, 2, 0, false, 0); score < mateThreshold {
		t.Fatalf("quiescence scored a moveless Antichess position as %d", score)
	}
	s = &searchCtx{deadline: time.Now().Add(time.Second), cfg: Levels[5], repeats: map[uint64]int{}}
	if score := negamax(s, &p, 2, -INF, INF, 0, 0); score < mateThreshold {
		t.Fatalf("negamax scored a moveless Antichess position as %d", score)
	}
}

func TestAntichessTerminalMaterialScore(t *testing.T) {
	// Black has no pieces; White wins. From Black's perspective that is a loss.
	loss := antichessPosition(t, "8/8/8/8/8/8/8/4K3 b - - 0 1 +antichess")
	if score, terminal := variantTerminalScore(&loss, 0); !terminal || score > -mateThreshold {
		t.Fatalf("material terminal loss = %d terminal=%v", score, terminal)
	}
	win := antichessPosition(t, "8/8/8/8/8/8/8/4K3 w - - 0 1 +antichess")
	if score, terminal := variantTerminalScore(&win, 0); !terminal || score < mateThreshold {
		t.Fatalf("material terminal win = %d terminal=%v", score, terminal)
	}
	// Both sides empty is a draw, never a stalemate win.
	both := antichessPosition(t, "8/8/8/8/8/8/8/8 w - - 0 1 +antichess")
	if score, terminal := variantTerminalScore(&both, 0); !terminal || score != 0 {
		t.Fatalf("both-empty terminal = %d terminal=%v", score, terminal)
	}
	if res := SearchDetailed(both, Levels[5], time.Now().Add(100*time.Millisecond), nil); res.Score != 0 {
		t.Fatalf("both-empty search score = %d", res.Score)
	}
}

func TestAntichessAnalysisMultiPV(t *testing.T) {
	p := antichessPosition(t, "4k3/8/8/3q4/4P3/8/8/4K3 w - - 0 1 +antichess")
	result := AnalyzePositionWithCancel(&p, string(chess.VariantAntichess), 3, 300*time.Millisecond, nil)
	if result.CompletedDepth < 1 || len(result.Lines) == 0 {
		t.Fatalf("analysis produced no completed lines: %+v", result)
	}
	for _, line := range result.Lines {
		if line.Move == "" {
			t.Fatal("empty analysis move")
		}
		if strings.Contains(line.SAN, "+") || strings.Contains(line.SAN, "#") {
			t.Fatalf("Antichess SAN contains a check suffix: %q", line.SAN)
		}
		mv, ok := puzzleMove(&p, line.Move)
		if !ok {
			t.Fatalf("analysis returned illegal move %q", line.Move)
		}
		_ = mv
	}
}

func TestAntichessDoesNotUseTablebases(t *testing.T) {
	p := antichessPosition(t, "4k3/8/8/8/8/8/8/4K3 w - - 0 1 +antichess")
	if sig := TablebaseSignature(&p); sig != "" {
		t.Fatalf("Antichess tablebase signature = %q", sig)
	}
	if _, ok := TablebaseCached(&p); ok {
		t.Fatal("Antichess must not use a cached tablebase result")
	}
}

func TestAntichessSearchBestMoveLegal(t *testing.T) {
	p := chess.NewAntichessGame()
	for i := 0; i < 6; i++ {
		res := SearchDetailed(p, Levels[4], time.Now().Add(120*time.Millisecond), nil)
		if res.Move == (chess.Move{}) {
			t.Fatal("no move returned")
		}
		legal := false
		for _, m := range chess.GenerateLegalMoves(&p) {
			if m == res.Move {
				legal = true
				break
			}
		}
		if !legal {
			t.Fatalf("illegal move %v at ply %d", res.Move, i)
		}
		chess.MakeMove(&p, res.Move)
	}
}
