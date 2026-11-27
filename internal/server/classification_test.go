package server

import (
	"net/http/httptest"
	"strings"
	"testing"

	"go-satranc/internal/chess"
)

func TestClassifyMoveV2BrilliantIsDeterministic(t *testing.T) {
	brilliant := ClassificationInput{
		Loss: 0, Phase: "middlegame", AlternativeGap: 220, PVPlies: 4, Sacrifice: true, Mate: 0,
	}
	if got := classifyMoveV2(brilliant); got != "!!" {
		t.Fatalf("brilliant classification = %q, want !!", got)
	}
	tests := []struct {
		name  string
		input ClassificationInput
	}{
		{"opening", ClassificationInput{Loss: 0, Phase: "opening", AlternativeGap: 220, PVPlies: 4, Sacrifice: true}},
		{"small_gap", ClassificationInput{Loss: 0, Phase: "middlegame", AlternativeGap: 80, PVPlies: 4, Sacrifice: true}},
		{"short_pv", ClassificationInput{Loss: 0, Phase: "middlegame", AlternativeGap: 220, PVPlies: 1, Sacrifice: true}},
		{"not_sacrifice", ClassificationInput{Loss: 0, Phase: "middlegame", AlternativeGap: 220, PVPlies: 4}},
		{"lost_cp", ClassificationInput{Loss: 60, Phase: "middlegame", AlternativeGap: 220, PVPlies: 4, Sacrifice: true}},
	}
	for _, tc := range tests {
		if got := classifyMoveV2(tc.input); got == "!!" {
			t.Fatalf("%s incorrectly classified as brilliant", tc.name)
		}
	}
}

func TestCheckmateNeverClassifiedAsBad(t *testing.T) {
	for _, mate := range []int{1, -1, 2, -2} {
		in := ClassificationInput{Loss: 500, Phase: "middlegame", Mate: mate,
			AlternativeGap: 300, PVPlies: 4, Sacrifice: true}
		if got := classifyMoveV2(in); got == "?!" || got == "?" || got == "??" {
			t.Fatalf("mate=%d with loss=%d classified as %q, want Best", mate, in.Loss, got)
		}
	}
}

func TestForcedMoveNeverClassifiedAsBad(t *testing.T) {
	if got := classifyMoveV2(ClassificationInput{Loss: 500, Forced: true}); got == "?!" || got == "?" || got == "??" {
		t.Fatalf("forced move with loss=500 classified as %q, want Best", got)
	}
}

func TestLostPositionNeverLabelsSurvivalMoveBlunder(t *testing.T) {
	in := ClassificationInput{Loss: 400, Phase: "endgame", Doomed: true}
	if got := classifyMoveV2(in); got == "??" || got == "?" {
		t.Fatalf("survival move in a lost position classified as %q", got)
	}
}

func TestMoverCPLossUsesMoverPerspective(t *testing.T) {
	cases := []struct {
		name                 string
		before, after        int
		mover                chess.Color
		want                 int
	}{
		{"white_worse", 800, 500, chess.White, 300},
		{"white_better", 800, 1200, chess.White, 0},
		{"black_gain", -800, -1330, chess.Black, 0},
		{"black_blunder", -800, -200, chess.Black, 600},
	}
	for _, tc := range cases {
		if got := moverCPLoss(tc.before, tc.after, tc.mover); got != tc.want {
			t.Fatalf("%s: loss = %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestAnalyzeMateAndForcedMovesEndToEnd(t *testing.T) {
	cases := []struct {
		name  string
		fen   string
		moves []string
	}{
		{"white_mate", "6k1/5ppp/8/8/8/8/5PPP/4R1K1 w - - 0 1", []string{"e1e8"}},
		{"black_mate", "4r1k1/8/8/8/8/8/5PPP/6K1 b - - 0 1", []string{"e8e1"}},
		{"forced_capture", "7k/8/8/8/8/8/6r1/7K w - - 0 1", []string{"h1g2"}},
		{"black_gain", "r3k2r/8/8/8/8/8/8/R5K1 b - - 0 1", []string{"a8a1"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/api/analyze", strings.NewReader("{}"))
			resp, status := analyzeGame(r, AnalyzeRequest{
				FEN: tc.fen, Moves: tc.moves, Variant: "standard", BudgetMS: 40,
			})
			if status != 200 || !resp.OK || len(resp.Plies) != 1 {
				t.Fatalf("analyze failed: status=%d resp=%+v", status, resp)
			}
			p := resp.Plies[0]
			if c := p.Classification; c == "?!" || c == "?" || c == "??" {
				t.Fatalf("%s (%s) classified as %q; loss=%d", tc.name, p.SAN, c, p.Loss)
			}
			if tc.name == "black_gain" && p.Loss != 0 {
				t.Fatalf("black gain reported cpLoss=%d, want 0", p.Loss)
			}
		})
	}
}

func TestClassifyMoveV2BasicBuckets(t *testing.T) {
	cases := []struct {
		loss int
		want string
	}{
		{5, ""}, {25, "?!"}, {70, "?"}, {200, "??"},
	}
	for _, tc := range cases {
		if got := classifyMoveV2(ClassificationInput{Loss: tc.loss, Phase: "endgame", PVPlies: 1}); got != tc.want {
			t.Fatalf("loss %d -> %q, want %q", tc.loss, got, tc.want)
		}
	}
}
