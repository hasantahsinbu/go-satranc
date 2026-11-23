package ai

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
)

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

func TestAnalyzePositionClampsMultiPV(t *testing.T) {
	p := chess.NewGame()
	r := AnalyzePosition(&p, "standard", 99, 40*time.Millisecond)
	if len(r.Lines) > 3 {
		t.Fatalf("multiPV not clamped: %d", len(r.Lines))
	}
}
