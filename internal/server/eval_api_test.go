package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func getJSON(t *testing.T, h http.Handler, path string, out any) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: status %d: %s", path, rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
		t.Fatal(err)
	}
}

func TestEvalEndpointReturnsDeepEvaluation(t *testing.T) {
	h := APIHandler(NewManager())
	created := postJSON(t, h, "/api/newgame", `{"timeControl":"unlimited","side":"white","difficulty":"hard"}`)
	var game GameResponse
	if err := json.Unmarshal(created.Body.Bytes(), &game); err != nil {
		t.Fatal(err)
	}

	// The deep-eval worker pool is shared with other tests in this package;
	// allow enough headroom for a loaded CI runner (the old 3s cap flaked).
	deadline := time.Now().Add(10 * time.Second)
	var result EvalResponse
	for time.Now().Before(deadline) {
		// /api/eval is a strict-rate-limit endpoint (30 requests/minute), so
		// polling every 40ms made this test fail with 429 under load. Stay
		// below the limit and treat a 429 as "not ready yet".
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/eval?gameId="+game.ID, nil))
		if rec.Code == http.StatusOK {
			if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result.Deep && !result.Evaluation.Pending {
				break
			}
		} else if rec.Code != http.StatusTooManyRequests {
			t.Fatalf("GET /api/eval: status %d: %s", rec.Code, rec.Body.String())
		}
		time.Sleep(2100 * time.Millisecond)
	}
	if !result.OK || !result.Deep || result.FEN == "" || result.Evaluation.Depth == 0 {
		t.Fatalf("deep evaluation never arrived: %+v", result)
	}
}

func TestMoveIsNotBlockedByDeepEvaluation(t *testing.T) {
	h := APIHandler(NewManager())
	created := postJSON(t, h, "/api/newgame", `{"timeControl":"unlimited","side":"white","difficulty":"hard"}`)
	var game GameResponse
	if err := json.Unmarshal(created.Body.Bytes(), &game); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	rec := postJSON(t, h, "/api/move", `{"gameId":"`+game.ID+`","from":"e2","to":"e4"}`)
	if rec.Code != http.StatusOK || time.Since(start) > 400*time.Millisecond {
		t.Fatalf("move blocked by evaluation: status=%d elapsed=%v", rec.Code, time.Since(start))
	}
}

func TestRoomEvalEndpoint(t *testing.T) {
	h := APIHandler(NewManagerWithConfig("internal", ""))
	created := postJSON(t, h, "/api/room/create", `{"timeControl":"unlimited","side":"white"}`)
	var room RoomResponse
	if err := json.Unmarshal(created.Body.Bytes(), &room); err != nil {
		t.Fatal(err)
	}
	var ev EvalResponse
	getJSON(t, h, "/api/eval?roomId="+room.RoomID+"&clientId="+room.ClientID, &ev)
	if !ev.OK || ev.FEN == "" {
		t.Fatalf("room eval missing: %+v", ev)
	}
}

func TestEvalFENEndpointReturnsBestMove(t *testing.T) {
	h := APIHandler(NewManagerWithConfig("internal", ""))
	fen := "r1bqkbnr/pppp1ppp/2n5/4p3/4P3/5N2/PPPP1PPP/RNBQKB1R w KQkq - 2 3"
	var ev EvalResponse
	getJSON(t, h, "/api/eval?fen="+url.QueryEscape(fen), &ev)
	if !ev.OK || ev.FEN != fen || ev.Evaluation.BestMove == nil {
		t.Fatalf("missing best move for FEN eval: %+v", ev)
	}
	if ev.Evaluation.BestMove.From == "" || ev.Evaluation.BestMove.To == "" {
		t.Fatalf("empty best move: %+v", ev.Evaluation.BestMove)
	}
}

func TestEvalFENEndpointRejectsBadFEN(t *testing.T) {
	h := APIHandler(NewManagerWithConfig("internal", ""))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/eval?fen=bogus", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}
