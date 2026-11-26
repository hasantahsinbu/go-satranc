package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIQueryLengthLimit(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	long := strings.Repeat("a", 700)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/state?gameId="+long, nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "query") {
		t.Fatalf("unexpected error body: %s", rec.Body.String())
	}
}

func TestAPIRequestBodyLimit(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	body := `{"padding":"` + strings.Repeat("x", 1024*1024+10) + `"}`
	rec := postJSON(t, h, "/api/new", body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if rec.Body.Len() == 0 {
		t.Fatal("empty error body")
	}
}

func TestEditorRoomClampsClockSettings(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	body := `{"fen":"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1","baseSeconds":99999999,"incrementSeconds":99999,"createRoom":true,"isPublic":false}`
	rec := postJSON(t, h, "/api/editor/start-from-fen", body)
	var resp StartFromFENResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || !resp.OK {
		t.Fatalf("start: %v %s", err, rec.Body.String())
	}
	room, ok := mgr.Rooms().Get(resp.RoomID)
	if !ok {
		t.Fatal("room missing")
	}
	room.mu.Lock()
	base, inc := room.Settings.BaseSeconds, room.Settings.IncrementSeconds
	room.mu.Unlock()
	if base > 86400 || inc > 600 {
		t.Fatalf("editor room clock not clamped: base=%d inc=%d", base, inc)
	}
}
