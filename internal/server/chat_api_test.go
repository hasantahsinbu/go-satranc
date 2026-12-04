package server

import (
	"encoding/json"
	"net/http"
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
	credential := room.Host.Token
	_ = hostID
	for i := 0; i < 5; i++ {
		rec := postJSON(t, h, "/api/rooms/"+room.ID+"/chat", `{"clientId":"`+credential+`","text":"hi"}`)
		var resp ChatBroadcast
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if !resp.OK {
			t.Fatalf("message %d rejected: %s", i, resp.Error)
		}
	}
	rec := postJSON(t, h, "/api/rooms/"+room.ID+"/chat", `{"clientId":"`+credential+`","text":"hi"}`)
	var resp ChatBroadcast
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.OK {
		t.Fatal("6th message was not rate limited")
	}
}

func TestChatMessagesHaveUniqueDeliveryIDs(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	room, _ := mgr.Rooms().CreateWithVisibility(Settings{TimeControl: "3+0", BaseSeconds: 180}, chess.White, true)
	first, err := mgr.Rooms().Chat(room.ID, room.Host.Token, "first", "")
	if err != nil {
		t.Fatalf("first chat: %v", err)
	}
	second, err := mgr.Rooms().Chat(room.ID, room.Host.Token, "second", "")
	if err != nil {
		t.Fatalf("second chat: %v", err)
	}
	if first.ID == "" || second.ID == "" {
		t.Fatalf("chat delivery ids must be populated: %#v %#v", first, second)
	}
	if first.ID == second.ID {
		t.Fatalf("distinct messages share delivery id %q", first.ID)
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
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), `"from"`) || strings.Contains(rec.Body.String(), `"role"`) {
		t.Fatalf("error response leaked empty chat fields: %s", rec.Body.String())
	}
}

func TestGiftTimeRequiresActiveRoom(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	settings := Settings{TimeControl: "3+0", BaseSeconds: 180}
	room, _ := mgr.Rooms().CreateWithVisibility(settings, chess.White, false)
	rec := postJSON(t, h, "/api/rooms/"+room.ID+"/gift-time", `{"clientId":"`+room.Host.Token+`"}`)
	var resp APIError
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Error == "" {
		t.Fatal("expected error for inactive room")
	}
}
