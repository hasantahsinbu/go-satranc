package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"go-satranc/internal/chess"
)

// TestSpectatorChatFlow verifies §5.3: an authenticated registered user can
// chat while watching, messages are ordered/labelled, and unauthenticated
// spectators, forged senders and floods are rejected by the server.
func TestSpectatorChatFlow(t *testing.T) {
	mgr := authenticatedTestManager(t)
	h := APIHandler(mgr)
	room, hostID := mgr.Rooms().CreateWithVisibility(
		Settings{TimeControl: "3+0", BaseSeconds: 180}, chess.White, true)
	_, _ = mgr.Rooms().Join(room.ID, "")
	_ = mgr.Rooms().Start(room.ID, hostID)

	reg := authRequest(t, h, "/api/auth/register", `{"username":"chat-watcher","password":"password123"}`)
	if reg.Code != http.StatusOK {
		t.Fatalf("register = %d %s", reg.Code, reg.Body.String())
	}
	token := authToken(t, reg)
	spectate := postJSON(t, h, "/api/rooms/"+room.ID+"/spectate", `{"sessionToken":"`+token+`"}`)
	var view SpectateResponse
	if err := json.Unmarshal(spectate.Body.Bytes(), &view); err != nil || !view.OK {
		t.Fatalf("spectate: %v %s", err, spectate.Body.String())
	}

	chatPath := "/api/rooms/" + room.ID + "/chat"
	anonymous := postJSON(t, h, chatPath, fmt.Sprintf(`{"clientId":%q,"text":"anonymous"}`, view.SpectatorID))
	if anonymous.Code != http.StatusForbidden {
		t.Fatalf("anonymous spectator chat = %d %s, want 403", anonymous.Code, anonymous.Body.String())
	}
	forge := postJSON(t, h, chatPath, `{"clientId":"not-a-spectator","sessionToken":"`+token+`","text":"forged"}`)
	if forge.Code != http.StatusForbidden {
		t.Fatalf("forged spectator chat = %d %s, want 403", forge.Code, forge.Body.String())
	}

	events, cancel := mgr.Transport().Subscribe(room.ID)
	defer cancel()
	body := fmt.Sprintf(`{"clientId":%q,"sessionToken":%q,"text":"hello spectators"}`, view.SpectatorID, token)
	sent := postJSON(t, h, chatPath, body)
	if sent.Code != http.StatusOK {
		t.Fatalf("authenticated spectator chat = %d %s", sent.Code, sent.Body.String())
	}
	var msg ChatBroadcast
	if err := json.Unmarshal(sent.Body.Bytes(), &msg); err != nil {
		t.Fatal(err)
	}
	if !msg.OK || msg.Role != "spectator" || !strings.Contains(msg.From, view.SpectatorID) ||
		msg.Text != "hello spectators" || msg.At <= 0 {
		t.Fatalf("bad chat broadcast: %+v", msg)
	}
	gotEvent := false
	deadline := time.After(2 * time.Second)
	for !gotEvent {
		select {
		case ev := <-events:
			if ev.Type != "chat" {
				continue
			}
			if !strings.Contains(string(ev.Data), "hello spectators") {
				t.Fatalf("chat event payload = %s", ev.Data)
			}
			gotEvent = true
		case <-deadline:
			t.Fatal("chat message was not broadcast")
		}
	}

	accepted := 1
	for i := 0; i < chatRateLimit+2; i++ {
		rec := postJSON(t, h, chatPath, fmt.Sprintf(`{"clientId":%q,"sessionToken":%q,"text":"flood %d"}`, view.SpectatorID, token, i))
		if rec.Code == http.StatusOK {
			accepted++
		} else if rec.Code != http.StatusBadRequest {
			t.Fatalf("flood chat %d = %d %s", i, rec.Code, rec.Body.String())
		}
	}
	if accepted != chatRateLimit {
		t.Fatalf("rate limiter accepted %d messages, want %d", accepted, chatRateLimit)
	}
}
