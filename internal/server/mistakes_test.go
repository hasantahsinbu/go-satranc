package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go-satranc/internal/chess"
)

func postMistakes(t *testing.T, h http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/analyze/mistakes", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	return rec
}

func TestAnalyzeMistakesEndpointReplaysBlunder(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	srv := httptest.NewServer(APIHandler(mgr))
	defer srv.Close()

	// Use a position where the played move drops a rook against an adjacent
	// queen: the loss is large at every search depth, so the regression is
	// deterministic even on a loaded CI runner.
	startFEN := "4k3/8/8/8/8/8/3q4/3RK3 w - - 0 1"
	body := `{"fen":"` + startFEN + `","moves":["e1f1"],"variant":"standard","budgetMs":20}`
	resp, err := http.Post(srv.URL+"/api/analyze/mistakes", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	var out MistakesResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if !out.OK || len(out.Mistakes) == 0 {
		t.Fatalf("no mistakes reported: %+v", out)
	}
	m := out.Mistakes[0]
	if m.Ply != 1 || m.PlayedUCI != "e1f1" {
		t.Fatalf("bad mistake header: %+v", m)
	}
	if m.Classification != "Inaccuracy" && m.Classification != "Mistake" && m.Classification != "Blunder" &&
		m.Classification != "?" && m.Classification != "??" {
		t.Fatalf("mistake not classified: %+v", m)
	}
	if m.FEN != startFEN {
		t.Fatalf("pre-move FEN not replayable: got %q want %q", m.FEN, startFEN)
	}
	if m.BestMoveUCI == "" || m.BestMoveUCI == m.PlayedUCI || m.NextFEN == "" {
		t.Fatalf("missing replay data: %+v", m)
	}
	pos, err := chess.FromFEN(m.FEN)
	if err != nil {
		t.Fatal(err)
	}
	played := findLegalUCI(&pos, m.PlayedUCI)
	best := findLegalUCI(&pos, m.BestMoveUCI)
	if played == nil || best == nil {
		t.Fatalf("replay moves not legal: played=%v best=%v", played, best)
	}
	u := chess.MakeMove(&pos, *played)
	if got := pos.FEN(); got != m.NextFEN {
		t.Fatalf("replay FEN mismatch: got %q want %q", got, m.NextFEN)
	}
	chess.UnmakeMove(&pos, *played, u)
}

func TestAnalyzeMistakesEndpointNoMoves(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	rec := postMistakes(t, h, `{"moves":[],"budgetMs":5}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var out MistakesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !out.OK || len(out.Mistakes) != 0 {
		t.Fatalf("expected empty queue: %+v", out)
	}
}

func TestAnalyzeMistakesEndpointRejectsIllegalMove(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	rec := postMistakes(t, h, `{"moves":["e2e5"],"budgetMs":5}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func findLegalUCI(pos *chess.Position, uci string) *chess.Move {
	for _, m := range chess.GenerateLegalMoves(pos) {
		if moveToUCI(m) == uci {
			copy := m
			return &copy
		}
	}
	return nil
}
