package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func decodeRoomResponse(t *testing.T, rec *httptest.ResponseRecorder) RoomResponse {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", rec.Code, rec.Body.String())
	}
	var resp RoomResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestRoomAPIEndpoints(t *testing.T) {
	h := APIHandler(NewManagerWithConfig("internal", ""))
	created := decodeRoomResponse(t, postJSON(t, h, "/api/room/create", `{"side":"white","timeControl":"unlimited"}`))
	if !created.OK || !strings.Contains(created.InviteURL, "room="+created.RoomID) {
		t.Fatalf("bad create response %+v", created)
	}
	rid, host := created.RoomID, created.SeatToken

	joined := decodeRoomResponse(t, postJSON(t, h, "/api/room/join", `{"roomId":"`+rid+`"}`))
	if !joined.OK || joined.ClientID == "" || joined.State == nil || joined.State.YourColor != "b" {
		t.Fatalf("bad join response %+v", joined)
	}
	guest := joined.SeatToken

	started := decodeRoomResponse(t, postJSON(t, h, "/api/room/start", `{"roomId":"`+rid+`","clientId":"`+host+`"}`))
	if !started.OK || started.State.Status != "playing" {
		t.Fatalf("bad start response %+v", started)
	}

	moved := decodeRoomResponse(t, postJSON(t, h, "/api/room/move", `{"roomId":"`+rid+`","clientId":"`+host+`","from":"e2","to":"e4"}`))
	if !moved.OK || len(moved.State.Game.Moves) != 1 {
		t.Fatalf("bad move response %+v", moved)
	}

	action := decodeRoomResponse(t, postJSON(t, h, "/api/room/action", `{"roomId":"`+rid+`","clientId":"`+guest+`","action":"resign"}`))
	if !action.OK || action.State.Game.Status != "white_won" || action.State.Game.ResultReason != "resignation" {
		t.Fatalf("bad action response %+v", action)
	}
}

func postJSONAny(t *testing.T, h http.Handler, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(raw)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestConfigAndTokenEndpoints(t *testing.T) {
	mgr := NewManagerWithConfig("ably", "app.key:secret")
	h := APIHandler(mgr)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/config", nil))
	var cfg ConfigResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.TransportMode != "ably" || !cfg.AblyKeyConfigured {
		t.Fatalf("unexpected config %+v", cfg)
	}

	created := postJSONAny(t, h, "/api/room/create", map[string]any{"timeControl": "unlimited", "isPublic": true})
	var room RoomResponse
	if err := json.Unmarshal(created.Body.Bytes(), &room); err != nil || !room.OK {
		t.Fatalf("create: %v %s", err, created.Body.String())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/ably-token?clientId="+room.SeatToken+"&roomId="+room.RoomID, nil))
	var tr map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil {
		t.Fatal(err)
	}
	if tr["keyName"] != "app.key" || tr["clientId"] != room.ClientID || tr["mac"] == "" {
		t.Fatalf("unexpected token %+v", tr)
	}

	noKey := APIHandler(NewManagerWithConfig("ably", ""))
	rec = httptest.NewRecorder()
	noKey.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/ably-token", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestRoomEventsSSE(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	created := postJSONAny(t, h, "/api/room/create", map[string]any{"timeControl": "unlimited", "isPublic": true})
	var resp RoomResponse
	if err := json.Unmarshal(created.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/api/room/events?roomId="+resp.RoomID+"&clientId="+resp.ClientID, nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { h.ServeHTTP(rec, req); close(done) }()
	time.Sleep(80 * time.Millisecond)
	room, _ := mgr.Rooms().Get(resp.RoomID)
	_, _ = mgr.Rooms().Join(resp.RoomID, "")
	mgr.Rooms().Broadcast(room, "friend_joined")
	time.Sleep(80 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("SSE handler did not stop on context cancel")
	}
	body := rec.Body.String()
	if !strings.Contains(body, "event: hello") || !strings.Contains(body, "event: state") {
		t.Fatalf("unexpected SSE stream: %q", body)
	}
	if !strings.Contains(body, "friend_joined") {
		t.Fatalf("broadcast payload missing: %q", body)
	}
}

func TestRoomStreamEndpoint(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	created := postJSON(t, h, "/api/room/create", `{"timeControl":"unlimited","side":"white","isPublic":true}`)
	var resp RoomResponse
	if err := json.Unmarshal(created.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/api/rooms/"+resp.RoomID+"/stream?clientId="+resp.ClientID, nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { h.ServeHTTP(rec, req); close(done) }()
	time.Sleep(80 * time.Millisecond)
	room, _ := mgr.Rooms().Get(resp.RoomID)
	_, _ = mgr.Rooms().Join(resp.RoomID, "")
	mgr.Rooms().Broadcast(room, "friend_joined")
	time.Sleep(80 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("room stream did not stop on context cancel")
	}
	body := rec.Body.String()
	if !strings.Contains(body, ": connected") {
		t.Fatalf("stream did not send the immediate connected comment: %q", body)
	}
	if !strings.Contains(body, "event: hello") || !strings.Contains(body, "event: state") {
		t.Fatalf("unexpected room stream: %q", body)
	}
	if rec.Header().Get("Content-Type") != "text/event-stream" {
		t.Fatalf("wrong content type %q", rec.Header().Get("Content-Type"))
	}
}

func TestSSEViewerFiltering(t *testing.T) {
	private := []byte(`{"roomId":"r1","note":"move","version":2,"hostId":"host-1","guestId":"guest-1","host":{"yourSeat":"host","yourColor":"w","game":{"legalMoves":[{"from":"e2","to":"e4"}],"evaluation":{"centipawns":50},"playerColor":"w","fen":"f"}},"guest":{"yourSeat":"guest","yourColor":"b","game":{"legalMoves":[{"from":"e7","to":"e5"}],"evaluation":{"centipawns":-50},"playerColor":"b","fen":"f"}}}`)

	host := RoomEventForViewer(private, "host-1", false)
	if host == nil || !strings.Contains(string(host), `"from":"e2"`) || strings.Contains(string(host), `"from":"e7"`) {
		t.Fatalf("host view wrong: %s", host)
	}
	guest := RoomEventForViewer(private, "guest-1", false)
	if guest == nil || !strings.Contains(string(guest), `"from":"e7"`) || strings.Contains(string(guest), `"from":"e2"`) {
		t.Fatalf("guest view wrong: %s", guest)
	}
	spectator := RoomEventForViewer(private, "spec-1", true)
	if spectator == nil {
		t.Fatal("spectator view missing")
	}
	for _, secret := range []string{"legalMoves", "centipawns", "playerColor", "yourColor"} {
		if strings.Contains(string(spectator), secret) {
			t.Fatalf("spectator leaked %s: %s", secret, spectator)
		}
	}
	if nonState := RoomEventForViewer([]byte(`{"type":"chat"}`), "spec-1", true); nonState == nil {
		t.Fatal("non-state event dropped")
	}
}

func TestSSEPrivateRoomRequiresCredential(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	created := postJSON(t, h, "/api/room/create", `{"timeControl":"unlimited","isPublic":false}`)
	var room RoomResponse
	if err := json.Unmarshal(created.Body.Bytes(), &room); err != nil || !room.OK {
		t.Fatalf("create: %v %s", err, created.Body.String())
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/api/room/events?roomId="+room.RoomID+"&spectatorId=spy", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("private spectator = %d %s, want 403", rec.Code, rec.Body.String())
	}
}

func TestRoomSeatCredentialsRequired(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	created := postJSON(t, h, "/api/room/create", `{"timeControl":"unlimited","side":"white"}`)
	var host RoomResponse
	if err := json.Unmarshal(created.Body.Bytes(), &host); err != nil || !host.OK {
		t.Fatalf("create: %v %s", err, created.Body.String())
	}

	// SEC-02 reproduction: knowing the host client id must not reclaim the seat.
	reclaim := postJSON(t, h, "/api/room/join", `{"roomId":"`+host.RoomID+`","clientId":"`+host.ClientID+`"}`)
	if reclaim.Code != http.StatusForbidden || strings.Contains(reclaim.Body.String(), host.SeatToken) {
		t.Fatalf("id-only join = %d %s, want 403 without token", reclaim.Code, reclaim.Body.String())
	}

	joined := postJSON(t, h, "/api/room/join", `{"roomId":"`+host.RoomID+`"}`)
	var guest RoomResponse
	if err := json.Unmarshal(joined.Body.Bytes(), &guest); err != nil || !guest.OK {
		t.Fatalf("join: %v %s", err, joined.Body.String())
	}
	for _, body := range []string{
		`{"roomId":"` + host.RoomID + `","clientId":"` + host.ClientID + `","action":"resign"}`,
		`{"roomId":"` + host.RoomID + `","clientId":"` + host.ClientID + `"}`,
	} {
		path := "/api/room/action"
		if !strings.Contains(body, "action") {
			path = "/api/room/start"
		}
		rec := postJSON(t, h, path, body)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("id-only %s = %d %s, want 403", path, rec.Code, rec.Body.String())
		}
	}

	// Legitimate seat-token flows still work.
	legit := postJSON(t, h, "/api/room/action", `{"roomId":"`+host.RoomID+`","clientId":"`+host.SeatToken+`","action":"resign"}`)
	if legit.Code != http.StatusOK {
		t.Fatalf("token action = %d %s", legit.Code, legit.Body.String())
	}
	back := postJSON(t, h, "/api/room/reclaim", `{"roomId":"`+host.RoomID+`","clientId":"`+host.SeatToken+`"}`)
	if back.Code != http.StatusOK {
		t.Fatalf("token reclaim = %d %s", back.Code, back.Body.String())
	}
}

// nonFlushingWriter hides http.Flusher from handlers: a real server always
// exposes it, but the middleware must not erase it (see sse_live_test.go).
type nonFlushingWriter struct{ http.ResponseWriter }

func TestSSEHandlersRejectNonFlushingWriter(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	created := postJSONAny(t, h, "/api/room/create", map[string]any{"timeControl": "unlimited", "isPublic": true})
	var room RoomResponse
	if err := json.Unmarshal(created.Body.Bytes(), &room); err != nil {
		t.Fatal(err)
	}
	arena, err := mgr.Arenas().Create(ArenaRequest{Name: "SSE writer", IsPublic: true})
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{
		"/api/rooms/" + room.RoomID + "/stream?clientId=" + room.ClientID,
		"/api/room/events?roomId=" + room.RoomID,
		"/api/arena/events?id=" + arena.ID,
	}
	for _, path := range paths {
		rec := httptest.NewRecorder()
		h.ServeHTTP(nonFlushingWriter{rec}, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "streaming unsupported") {
			t.Fatalf("GET %s: status %d body %q, want 500 streaming unsupported", path, rec.Code, rec.Body.String())
		}
	}
}

func TestRoomMoveResponseIncludesMoveCount(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	created := postJSON(t, h, "/api/room/create", `{"timeControl":"unlimited","side":"white"}`)
	var room RoomResponse
	if err := json.Unmarshal(created.Body.Bytes(), &room); err != nil {
		t.Fatal(err)
	}
	_, _ = mgr.Rooms().Join(room.RoomID, "")
	_ = mgr.Rooms().Start(room.RoomID, room.ClientID)
	moved := postJSON(t, h, "/api/room/move", `{"roomId":"`+room.RoomID+`","clientId":"`+room.SeatToken+`","from":"e2","to":"e4"}`)
	var resp RoomResponse
	if err := json.Unmarshal(moved.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK || resp.MoveCount != 1 || resp.State == nil || resp.State.MoveCount != 1 {
		t.Fatalf("unexpected move response %+v", resp)
	}
}
