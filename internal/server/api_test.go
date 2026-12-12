package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"go-satranc/internal/chess"
)

var testGameCookies sync.Map // game ID -> guest cookie; no cross-game/auth leakage
var testRushCookies sync.Map // rush session ID -> owner cookie

func testGameID(path, body string) string {
	var req struct {
		GameID string `json:"gameId"`
	}
	_ = json.Unmarshal([]byte(body), &req)
	if req.GameID != "" {
		return req.GameID
	}
	const prefix, suffix = "/api/game/", "/difficulty"
	if strings.HasPrefix(path, prefix) && strings.HasSuffix(path, suffix) {
		return strings.TrimSuffix(strings.TrimPrefix(path, prefix), suffix)
	}
	return ""
}

func attachTestGameCredential(req *http.Request, gameID string) {
	if gameID == "" {
		return
	}
	if token, ok := testGameCookies.Load(gameID); ok {
		req.AddCookie(&http.Cookie{Name: gameGuestCookieName, Value: token.(string), Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	}
}

func testRushSessionID(body string) string {
	var req struct {
		SessionID string `json:"sessionId"`
	}
	_ = json.Unmarshal([]byte(body), &req)
	return req.SessionID
}

func attachTestRushCredential(req *http.Request, sessionID string) {
	if sessionID == "" {
		return
	}
	if token, ok := testRushCookies.Load(sessionID); ok {
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token.(string), Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	}
}

func postJSON(t *testing.T, h http.Handler, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	gameID := testGameID(path, body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	attachTestGameCredential(req, gameID)
	attachTestRushCredential(req, testRushSessionID(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if (path == "/api/new" || path == "/api/newgame") && rec.Code == http.StatusOK {
		var response GameResponse
		if json.Unmarshal(rec.Body.Bytes(), &response) == nil && response.ID != "" {
			for _, cookie := range rec.Result().Cookies() {
				if cookie.Name == gameGuestCookieName && cookie.Value != "" {
					testGameCookies.Store(response.ID, cookie.Value)
				}
			}
		}
	}
	if path == "/api/editor/start-from-fen" && rec.Code == http.StatusOK {
		var response StartFromFENResponse
		if json.Unmarshal(rec.Body.Bytes(), &response) == nil && response.GameID != "" {
			for _, cookie := range rec.Result().Cookies() {
				if cookie.Name == gameGuestCookieName && cookie.Value != "" {
					testGameCookies.Store(response.GameID, cookie.Value)
				}
			}
		}
	}
	if path == "/api/rush/start" && rec.Code == http.StatusOK {
		var response RushResponse
		if json.Unmarshal(rec.Body.Bytes(), &response) == nil && response.SessionID != "" {
			for _, cookie := range rec.Result().Cookies() {
				if cookie.Name == sessionCookieName && cookie.Value != "" {
					testRushCookies.Store(response.SessionID, cookie.Value)
				}
			}
		}
	}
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
