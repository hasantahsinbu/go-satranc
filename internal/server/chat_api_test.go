package server

import (
	"encoding/json"
	"testing"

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
