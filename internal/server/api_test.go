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

func postJSON(t *testing.T, h http.Handler, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestNewEndpointWithFEN(t *testing.T) {
	h := APIHandler(NewManager())
	fen := "6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1"
	body, _ := json.Marshal(map[string]interface{}{
		"timeControl": "unlimited", "side": "white", "difficulty": "easy", "fen": fen,
	})
	rec := postJSON(t, h, "/api/new", string(body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var resp GameResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK || resp.State == nil || resp.State.FEN != fen {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if resp.State.Evaluation.Centipawns <= 0 || resp.State.Material.Advantage <= 0 {
		t.Fatalf("missing evaluation/material: %+v %+v", resp.State.Evaluation, resp.State.Material)
	}
	if resp.State.Clocks.Active != "w" {
		t.Fatalf("clock should be active for white, got %q", resp.State.Clocks.Active)
	}
}

func TestNewEndpointRejectsInvalidFEN(t *testing.T) {
	h := APIHandler(NewManager())
	for _, fen := range []string{"8/8/8/8/8/8/8/8 w - - 0 1", "not a fen"} {
		body, _ := json.Marshal(map[string]string{"fen": fen})
		rec := postJSON(t, h, "/api/new", string(body))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("FEN %q: status %d: %s", fen, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "invalid FEN") {
			t.Fatalf("FEN %q: unexpected error %s", fen, rec.Body.String())
		}
	}
}

func TestNewGameAliasStillWorks(t *testing.T) {
	h := APIHandler(NewManager())
	rec := postJSON(t, h, "/api/newgame", `{"timeControl":"unlimited","side":"white"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var resp GameResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.State == nil || !strings.HasPrefix(resp.State.FEN, "rnbqkbnr/pppppppp") {
		t.Fatalf("unexpected state: %+v", resp.State)
	}
}

func TestStateIncludesCapturedPieces(t *testing.T) {
	g := newGame("mat", Settings{TimeControl: "unlimited", Side: "white", Difficulty: "easy"})
	pos, err := chess.FromFEN("6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	g.pos = pos
	start := chess.NewGame()
	g.initialFEN = start.FEN()
	g.hashes = map[uint64]int{pos.Hash: 1}
	g.mu.Lock()
	st := g.stateLocked()
	g.mu.Unlock()
	if len(st.Material.CapturedBlack) < 5 || st.Material.Advantage <= 0 {
		t.Fatalf("unexpected material: %+v", st.Material)
	}
}
