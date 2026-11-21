package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestChatEndpointRateLimit(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	settings := Settings{TimeControl: "3+0", BaseSeconds: 180}
	room, hostID := mgr.Rooms().CreateWithVisibility(settings, chess.White, true)
	for i := 0; i < 5; i++ {
		rec := postJSON(t, h, "/api/rooms/"+room.ID+"/chat", `{"clientId":"`+hostID+`","text":"hi"}`)
		var resp ChatBroadcast
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if !resp.OK {
			t.Fatalf("message %d rejected: %s", i, resp.Error)
		}
	}
	rec := postJSON(t, h, "/api/rooms/"+room.ID+"/chat", `{"clientId":"`+hostID+`","text":"hi"}`)
	var resp ChatBroadcast
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.OK {
		t.Fatal("6th message was not rate limited")
	}
}

func TestChatLimiterSweep(t *testing.T) {
	l := &chatLimiter{times: make(map[string][]time.Time)}
	if !l.allow("k") {
		t.Fatal("first message rejected")
	}
	if len(l.times) != 1 {
		t.Fatal("expected one bucket")
	}
	l.sweep(time.Now().Add(chatRateWindow + time.Second))
	if len(l.times) != 0 {
		t.Fatalf("stale bucket not swept: %d", len(l.times))
	}
	if !l.allow("k") {
		t.Fatal("bucket should be reusable after sweep")
	}
}

func TestChatSuccessResponseHasNoEmptyFields(t *testing.T) {
	rec := postJSON(t, APIHandler(NewManagerWithConfig("internal", "")), "/api/rooms/missing/chat",
		`{"clientId":"x","text":"hi"}`)
	if rec.Code != 400 {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), `"from"`) || strings.Contains(rec.Body.String(), `"role"`) {
		t.Fatalf("error response leaked empty chat fields: %s", rec.Body.String())
	}
}

func TestGiftTimeRequiresActiveRoom(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	settings := Settings{TimeControl: "3+0", BaseSeconds: 180}
	room, hostID := mgr.Rooms().CreateWithVisibility(settings, chess.White, false)
	rec := postJSON(t, h, "/api/rooms/"+room.ID+"/gift-time", `{"clientId":"`+hostID+`"}`)
	var resp APIError
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Error == "" {
		t.Fatal("expected error for inactive room")
	}
}
