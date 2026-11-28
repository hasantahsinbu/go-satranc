package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-satranc/internal/realtime"
)

func TestSSEEventIDsAndLastEventReplay(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	created := postJSONAny(t, h, "/api/room/create", map[string]any{"timeControl": "unlimited", "isPublic": true})
	var room RoomResponse
	if err := json.Unmarshal(created.Body.Bytes(), &room); err != nil || !room.OK {
		t.Fatalf("create: %v %s", err, created.Body.String())
	}
	roomObj, _ := mgr.Rooms().Get(room.RoomID)
	for _, note := range []string{"first", "second"} {
		mgr.Rooms().Broadcast(roomObj, note)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest(http.MethodGet,
		"/api/room/events?roomId="+room.RoomID+"&lastEventId=1", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { h.ServeHTTP(rec, req); close(done) }()
	deadline := time.After(2 * time.Second)
	for {
		if strings.Contains(rec.Body.String(), "event: hello") {
			break
		}
		select {
		case <-deadline:
			t.Fatal("no hello frame")
		case <-time.After(10 * time.Millisecond):
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("stream did not stop")
	}
	body := rec.Body.String()
	if !strings.Contains(body, "id: ") {
		t.Fatalf("no id: line in stream: %q", body)
	}
	if strings.Contains(body, `"note":"first"`) {
		t.Fatalf("already-seen event replayed: %q", body)
	}
	if !strings.Contains(body, `"note":"second"`) {
		t.Fatalf("later event not replayed: %q", body)
	}
}

func TestReplayUsesSequencedEvents(t *testing.T) {
	tr := realtime.NewAbly("app.key:secret")
	tr.Publish("r1", realtime.NewEvent("state", "r1", map[string]any{"n": 1}))
	tr.Publish("r1", realtime.NewEvent("state", "r1", map[string]any{"n": 2}))
	events := tr.Replay("r1", 1)
	if len(events) != 1 || events[0].Seq <= 1 {
		t.Fatalf("replay = %+v, want one event with seq > 1", events)
	}
}
