package server

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"go-satranc/internal/chess"
)

func TestCoach(t *testing.T) {
	srv := newServerForTest(t, newTestManager())
	defer srv.Close()
	fen := "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"
	threats := postJSON(t, srv.Config.Handler, "/api/coach/threats", `{"fen":"`+fen+`","variant":"standard","budgetMs":120}`)
	var out coachResponse
	if err := json.Unmarshal(threats.Body.Bytes(), &out); err != nil || !out.OK {
		t.Fatalf("threats failed: %s (%v)", threats.Body.String(), err)
	}
	pos := chess.NewGame()
	for _, arrow := range out.Arrows {
		from, to := chess.ParseSquare(arrow.From), chess.ParseSquare(arrow.To)
		legal := false
		for _, m := range chess.GenerateLegalMoves(&pos) {
			if m.From == from && m.To == to {
				legal = true
				break
			}
		}
		if !legal {
			t.Fatalf("illegal threat arrow rendered: %+v", arrow)
		}
	}

	curve := postJSON(t, srv.Config.Handler, "/api/coach/curve", `{"points":[{"ply":1,"evalCp":0,"depth":2},{"ply":2,"evalCp":400,"depth":0},{"ply":3,"evalCp":200,"depth":3},{"ply":4,"mateIn":3,"depth":4}]}`)
	var c coachResponse
	_ = json.Unmarshal(curve.Body.Bytes(), &c)
	if len(c.Curve) != 3 {
		t.Fatalf("Depth==0 point plotted: %+v", c.Curve)
	}
	if !(c.Curve[0].WinProbability < c.Curve[1].WinProbability && c.Curve[1].WinProbability < c.Curve[2].WinProbability) {
		t.Fatalf("win probability not monotone: %+v", c.Curve)
	}
}

func TestCoachCancellation(t *testing.T) {
	mgr := newTestManager()
	srv := newServerForTest(t, mgr)
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	fen := "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"
	req := httptest.NewRequest("POST", "/api/coach/session", strings.NewReader(`{"fen":"`+fen+`","variant":"standard","budgetMs":100}`)).WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.Config.Handler.ServeHTTP(rec, req)
	if rec.Code != 499 {
		t.Fatalf("cancelled coach request status %d: %s", rec.Code, rec.Body.String())
	}
}

func TestTurningPointThresholds(t *testing.T) {
	srv := newServerForTest(t, newTestManager())
	defer srv.Close()
	body := `{"points":[{"ply":1,"san":"e4","color":"w","evalCp":0,"depth":2},{"ply":2,"san":"e5","color":"b","evalCp":0,"depth":2},{"ply":3,"san":"Nf3","color":"w","evalCp":120,"depth":2}]}`
	rec := postJSON(t, srv.Config.Handler, "/api/coach/turning-points", body)
	var out coachResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Estimates) != 1 || !strings.Contains(out.Estimates[0], "tahmini") {
		t.Fatalf("bad turning point explanation: %+v", out)
	}
}
