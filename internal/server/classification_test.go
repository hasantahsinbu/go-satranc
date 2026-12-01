package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"go-satranc/internal/chess"
)

func TestClassifyMoveV2BrilliantIsDeterministic(t *testing.T) {
	brilliant := ClassificationInput{
		Loss: 0, Phase: "middlegame", AlternativeGap: 220, PVPlies: 4,
		Sacrifice: true, Advantage: 120, Mate: 0,
	}
	if got := classifyMoveV2(brilliant); got != "Brilliant" {
		t.Fatalf("brilliant classification = %q, want Brilliant", got)
	}
	tests := []struct {
		name  string
		input ClassificationInput
	}{
		{"opening", ClassificationInput{Loss: 0, Phase: "opening", AlternativeGap: 220, PVPlies: 4, Sacrifice: true, Advantage: 120}},
		{"small_gap", ClassificationInput{Loss: 0, Phase: "middlegame", AlternativeGap: 80, PVPlies: 4, Sacrifice: true, Advantage: 120}},
		{"short_pv", ClassificationInput{Loss: 0, Phase: "middlegame", AlternativeGap: 220, PVPlies: 1, Sacrifice: true, Advantage: 120}},
		{"not_sacrifice", ClassificationInput{Loss: 0, Phase: "middlegame", AlternativeGap: 220, PVPlies: 4, Advantage: 120}},
		{"lost_cp", ClassificationInput{Loss: 60, Phase: "middlegame", AlternativeGap: 220, PVPlies: 4, Sacrifice: true, Advantage: 120}},
		{"worse_position", ClassificationInput{Loss: 0, Phase: "middlegame", AlternativeGap: 220, PVPlies: 4, Sacrifice: true, Advantage: -300}},
	}
	for _, tc := range tests {
		if got := classifyMoveV2(tc.input); got == "Brilliant" {
			t.Fatalf("%s incorrectly classified as brilliant", tc.name)
		}
	}
}

func TestEvalEndpointAcceptsVariantQuery(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := mgr.Metrics().Middleware(APIHandler(mgr))
	rec := observabilityRequest(t, h, http.MethodGet,
		"/api/eval?fen="+url.QueryEscape("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1")+"&variant=chess960", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var out EvalResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || !out.OK {
		t.Fatalf("bad eval response: %v %s", err, rec.Body.String())
	}
}

func TestClassifyMoveV2DeterministicThresholds(t *testing.T) {
	cases := []struct {
		loss int
		want string
	}{
		{0, "Best"}, {15, "Best"}, {16, "Good"}, {45, "Good"},
		{46, "Inaccuracy"}, {110, "Inaccuracy"}, {111, "Mistake"},
		{250, "Mistake"}, {251, "Blunder"},
	}
	for _, tc := range cases {
		if got := classifyMoveV2(ClassificationInput{Loss: tc.loss, Phase: "endgame"}); got != tc.want {
			t.Fatalf("loss %d -> %q, want %q", tc.loss, got, tc.want)
		}
	}
	if got := classifyMoveV2(ClassificationInput{Loss: 500, Book: true}); got != "Book" {
		t.Fatalf("book move classified as %q, want Book", got)
	}
	if got := classifyMoveV2(ClassificationInput{Loss: 500, Forced: true}); got != "Forced" {
		t.Fatalf("forced move classified as %q, want Forced", got)
	}
}

func TestNormalOpeningMovesAreNotTacticalBadges(t *testing.T) {
	r := httptest.NewRequest("POST", "/api/analyze", strings.NewReader("{}"))
	resp, status := analyzeGame(r, AnalyzeRequest{
		Moves:   []string{"e2e4", "e7e5", "g1f3", "b8c6", "f1b5"},
		Variant: "standard", BudgetMS: 40,
	})
	if status != 200 || !resp.OK || len(resp.Plies) != 5 {
		t.Fatalf("analyze failed: status=%d resp=%+v", status, resp)
	}
	for _, p := range resp.Plies {
		switch p.Classification {
		case "Book", "Best", "Good":
		default:
			t.Fatalf("ply %d (%s) classified %q with loss %d; want Book/Best/Good",
				p.Ply, p.SAN, p.Classification, p.Loss)
		}
	}
}

func TestCheckmateNeverClassifiedAsBad(t *testing.T) {
	for _, mate := range []int{1, -1, 2, -2} {
		in := ClassificationInput{Loss: 500, Phase: "middlegame", Mate: mate,
			AlternativeGap: 300, PVPlies: 4, Sacrifice: true}
		if got := classifyMoveV2(in); got == "Inaccuracy" || got == "Mistake" || got == "Blunder" {
			t.Fatalf("mate=%d with loss=%d classified as %q, want Best", mate, in.Loss, got)
		}
	}
}

func TestForcedMoveNeverClassifiedAsBad(t *testing.T) {
	if got := classifyMoveV2(ClassificationInput{Loss: 500, Forced: true}); got != "Forced" {
		t.Fatalf("forced move classified as %q, want Forced", got)
	}
}

func TestLostPositionNeverLabelsSurvivalMoveBlunder(t *testing.T) {
	in := ClassificationInput{Loss: 400, Phase: "endgame", Doomed: true}
	if got := classifyMoveV2(in); got == "Blunder" || got == "Mistake" {
		t.Fatalf("survival move in a lost position classified as %q", got)
	}
}

func TestMoverCPLossUsesMoverPerspective(t *testing.T) {
	cases := []struct {
		name          string
		before, after int
		mover         chess.Color
		want          int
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
			if c := p.Classification; c == "Inaccuracy" || c == "Mistake" || c == "Blunder" {
				t.Fatalf("%s (%s) classified as %q; loss=%d", tc.name, p.SAN, c, p.Loss)
			}
			if tc.name == "black_gain" && p.Loss != 0 {
				t.Fatalf("black gain reported cpLoss=%d, want 0", p.Loss)
			}
		})
	}
}

// TestPostGameReport checks the additive post-game intelligence fields: a
// deterministic phase breakdown, a review-mistakes action, and explicit
// labelling that every accuracy figure is an estimate.
func TestPostGameReport(t *testing.T) {
	body := AnalyzeRequest{
		FEN:   "4k3/8/8/8/8/8/3q4/3RK3 w - - 0 1",
		Moves: []string{"e1f1", "d2d1"},
		// 20ms was unreliable under a loaded suite (V40-F-01); the assertions
		// concern classification structure/determinism, not search speed.
		Variant: "standard", BudgetMS: 250,
	}
	run := func() AnalyzeResponse {
		rec := httptest.NewRequest("POST", "/api/analyze", strings.NewReader(`{}`))
		resp, status := analyzeGame(rec, body)
		if status != http.StatusOK || !resp.OK {
			t.Fatalf("analyze: status=%d resp=%+v", status, resp)
		}
		return resp
	}
	first := run()
	if !first.AccuracyIsEstimate || !strings.Contains(first.AccuracyNote, "tahmin") {
		t.Fatalf("accuracy not labelled as an estimate: %+v", first)
	}
	if first.ReviewMistakesURL != "/api/analyze/mistakes" {
		t.Fatalf("review action missing: %q", first.ReviewMistakesURL)
	}
	if len(first.Phases) != 3 {
		t.Fatalf("phase breakdown = %d phases, want 3", len(first.Phases))
	}
	wantPhases := []string{"opening", "middlegame", "endgame"}
	for i, name := range wantPhases {
		if first.Phases[i].Phase != name {
			t.Fatalf("phase %d = %q, want %q", i, first.Phases[i].Phase, name)
		}
	}
	if len(first.Blunders) == 0 {
		t.Fatal("rook throw did not produce a blunder moment")
	}
	for i := 1; i < len(first.KeyMoments); i++ {
		if first.KeyMoments[i-1].Loss < first.KeyMoments[i].Loss {
			t.Fatalf("key moments not ordered by loss: %+v", first.KeyMoments)
		}
	}
	second := run()
	if len(first.Plies) != len(second.Plies) {
		t.Fatalf("ply count changed between runs: %d vs %d", len(first.Plies), len(second.Plies))
	}
	for i := range first.Plies {
		if first.Plies[i].Classification != second.Plies[i].Classification {
			t.Fatalf("classification %d not deterministic: %q vs %q",
				i+1, first.Plies[i].Classification, second.Plies[i].Classification)
		}
	}
	if len(first.KeyMoments) != len(second.KeyMoments) {
		t.Fatalf("key moments not deterministic: %d vs %d", len(first.KeyMoments), len(second.KeyMoments))
	}
}

func TestClassifyMoveV2BasicBuckets(t *testing.T) {
	cases := []struct {
		loss int
		want string
	}{
		{5, "Best"}, {25, "Good"}, {70, "Inaccuracy"}, {200, "Mistake"},
	}
	for _, tc := range cases {
		if got := classifyMoveV2(ClassificationInput{Loss: tc.loss, Phase: "endgame", PVPlies: 1}); got != tc.want {
			t.Fatalf("loss %d -> %q, want %q", tc.loss, got, tc.want)
		}
	}
}
