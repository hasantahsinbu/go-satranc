package ai

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
)

// TestMultiPVRootPVSReducesNodes compares the root PVS sweep against the old
// full-window sweep at the same fixed depth. Lines are still published only
// after a complete sweep, so scores are equal-depth and sorted.
func TestMultiPVRootPVSReducesNodes(t *testing.T) {
	pos, err := chess.FromFEN("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	run := func(pvs bool) ([]rootCandidate, uint64) {
		cfg := Analysis
		cfg.MaxDepth = 3
		cfg.TimeBudget = 5 * time.Second
		cfg.UseRootPVS = pvs
		ClearTT()
		var nodes uint64
		lines := searchMultiPV(pos, cfg, time.Now().Add(5*time.Second), nil, 3, NewTTSearch(), &nodes)
		return lines, nodes
	}
	full, fullNodes := run(false)
	pvs, pvsNodes := run(true)
	t.Logf("full-window nodes=%d root-PVS nodes=%d", fullNodes, pvsNodes)
	if pvsNodes >= fullNodes {
		t.Fatalf("root PVS did not reduce nodes: %d >= %d", pvsNodes, fullNodes)
	}
	if len(pvs) < 2 || len(full) < 2 {
		t.Fatalf("too few candidates: pvs=%d full=%d", len(pvs), len(full))
	}
	for i := 1; i < len(pvs); i++ {
		if pvs[i-1].score < pvs[i].score {
			t.Fatalf("PVS lines not sorted: %+v", pvs)
		}
	}
	// The head score must agree with the full-window control: a null-window
	// probe never contaminates the best line's exact score.
	if full[0].score != pvs[0].score {
		t.Fatalf("head score changed: full=%d pvs=%d", full[0].score, pvs[0].score)
	}
}

func TestAnalyzePositionMultiPV(t *testing.T) {
	p := chess.NewGame()
	for _, n := range []int{1, 2, 3} {
		r := AnalyzePosition(&p, "standard", n, 250*time.Millisecond)
		if len(r.Lines) != n {
			t.Fatalf("multiPV=%d returned %d lines: %+v", n, len(r.Lines), r.Lines)
		}
		seen := map[string]bool{}
		for i, line := range r.Lines {
			if line.Move == "" || line.SAN == "" {
				t.Fatalf("multiPV=%d line %d has no move: %+v", n, i, line)
			}
			if seen[line.Move] {
				t.Fatalf("duplicate candidate move %s", line.Move)
			}
			seen[line.Move] = true
		}
		if r.EvalCp != r.Lines[0].ScoreCp {
			t.Fatalf("eval mismatch: %d vs %d", r.EvalCp, r.Lines[0].ScoreCp)
		}
	}
}

func TestAnalyzePositionLinesIncludePrincipalVariation(t *testing.T) {
	p := chess.NewGame()
	r := AnalyzePosition(&p, "standard", 3, 600*time.Millisecond)
	if len(r.Lines) == 0 {
		t.Fatal("no candidate lines returned")
	}
	for i, line := range r.Lines {
		if i == 0 && len(line.PV) == 0 {
			t.Fatalf("line %d (%s) has an empty principal variation: %+v", i, line.Move, line)
		}
		if len(line.PV) > 0 && len(line.PV[0]) < 4 {
			t.Fatalf("line %d PV has invalid UCI move %q", i, line.PV[0])
		}
	}
}

func TestAnalyzePositionWhitePerspective(t *testing.T) {
	// Black to move while Black is up a rook: scores must be negative from
	// White's perspective, not flipped by the side to move.
	p, err := chess.FromFEN("r3k3/8/8/8/8/8/8/4K3 b - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	r := AnalyzePosition(&p, "standard", 1, 100*time.Millisecond)
	if len(r.Lines) == 0 || r.EvalCp >= 0 {
		t.Fatalf("expected negative White-perspective score, got %+v", r)
	}
}

func TestAnalyzePositionClampsMultiPV(t *testing.T) {
	p := chess.NewGame()
	r := AnalyzePosition(&p, "standard", 99, 40*time.Millisecond)
	if len(r.Lines) > 3 {
		t.Fatalf("multiPV not clamped: %d", len(r.Lines))
	}
}

func TestAnalyzePositionMultiPVBlackToMoveIsWhitePOVOrdered(t *testing.T) {
	p, err := chess.FromFEN("r3k2r/ppp2ppp/2n5/3pp3/8/2N5/PPP2PPP/R3K2R b KQkq - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	r := AnalyzePosition(&p, "standard", 3, 600*time.Millisecond)
	if len(r.Lines) < 2 {
		t.Fatalf("expected at least 2 lines, got %d", len(r.Lines))
	}
	for i := 1; i < len(r.Lines); i++ {
		if r.Lines[i-1].ScoreCp < r.Lines[i].ScoreCp {
			t.Fatalf("Black-to-move lines not White-POV ordered: %+v", r.Lines)
		}
	}
	if r.EvalCp != r.Lines[0].ScoreCp {
		t.Fatalf("EvalCp %d is not the head line %d", r.EvalCp, r.Lines[0].ScoreCp)
	}
}

func TestAnalyzePositionUsesSingleSearchGeneration(t *testing.T) {
	p := chess.NewGame()
	before := TTGeneration()
	r := AnalyzePosition(&p, "standard", 3, 200*time.Millisecond)
	after := TTGeneration()
	if after-before != 1 {
		t.Fatalf("TT generation advanced %d times for MultiPV, want 1", after-before)
	}
	if len(r.Lines) < 2 {
		t.Fatalf("expected at least 2 lines, got %d", len(r.Lines))
	}
	for i := 1; i < len(r.Lines); i++ {
		if r.Lines[i-1].ScoreCp < r.Lines[i].ScoreCp {
			t.Fatalf("lines not sorted: %d < %d", r.Lines[i-1].ScoreCp, r.Lines[i].ScoreCp)
		}
	}
}
