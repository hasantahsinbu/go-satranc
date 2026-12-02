package server

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAuditRoomSignalAllowlist(t *testing.T) {
	mgr := newTestManager()
	h := APIHandler(mgr)
	room := decodeRoomResponse(t, postJSON(t, h, "/api/room/create", `{"timeControl":"unlimited","isPublic":true}`))
	events, cancel := mgr.Transport().Subscribe(room.RoomID)
	defer cancel()

	for _, eventType := range []string{"state", "hello", "tick", "presence", "move", "chat", "signal", "", "unknown"} {
		rec := postJSONAny(t, h, "/api/room/signal", map[string]any{
			"roomId": room.RoomID, "clientId": room.SeatToken, "type": eventType,
			"data": map[string]any{"game": map[string]any{"fen": "forged"}},
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("signal type %q = %d %s, want 400", eventType, rec.Code, rec.Body.String())
		}
	}
	select {
	case ev := <-events:
		t.Fatalf("rejected signal published %+v", ev)
	default:
	}

	rec := postJSONAny(t, h, "/api/room/signal", map[string]any{
		"roomId": room.RoomID, "clientId": room.SeatToken, "type": "reaction",
		"data": map[string]string{"emoji": "👍"},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("reaction = %d %s, want 200", rec.Code, rec.Body.String())
	}
	select {
	case ev := <-events:
		if ev.Type != "reaction" || !strings.Contains(string(ev.Data), "👍") {
			t.Fatalf("unexpected reaction event %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("allowed reaction was not published")
	}
}

func TestAuditRoomStateProjectionFailsClosed(t *testing.T) {
	for _, raw := range []string{
		`not-json`,
		`{"game":{"fen":"forged","legalMoves":[{"from":"e2","to":"e4"}]}}`,
		`{"host":null,"note":"forged"}`,
	} {
		if got := RoomEventForViewer([]byte(raw), "host-1", false); string(got) != `{}` {
			t.Fatalf("malformed envelope %q produced %s, want empty object", raw, got)
		}
	}
}

func TestAuditPrivateRoomHTTPAndAblyAuthorization(t *testing.T) {
	mgr := NewManagerWithConfig("ably", "app.key:secret")
	sessions := NewSessionManager(nil)
	mgr.SetSessionManager(sessions)
	mgr.Rooms().SetSessionManager(sessions)
	h := APIHandler(mgr)
	private := decodeRoomResponse(t, postJSON(t, h, "/api/room/create", `{"timeControl":"unlimited"}`))
	public := decodeRoomResponse(t, postJSON(t, h, "/api/room/create", `{"timeControl":"unlimited","isPublic":true}`))

	state := func(roomID, credential string) (int, RoomResponse) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
			"/api/room/state?roomId="+roomID+"&clientId="+credential, nil))
		var response RoomResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &response)
		return rec.Code, response
	}
	for _, credential := range []string{"", private.ClientID, "stranger"} {
		status, _ := state(private.RoomID, credential)
		if status != http.StatusForbidden {
			t.Fatalf("private state credential %q = %d, want 403", credential, status)
		}
	}
	status, privateHost := state(private.RoomID, private.SeatToken)
	if status != http.StatusOK || privateHost.State == nil || privateHost.State.YourSeat != "host" {
		t.Fatalf("seat-token private state = %d %+v, want host view", status, privateHost)
	}
	status, publicAnon := state(public.RoomID, "")
	if status != http.StatusOK || publicAnon.State == nil || publicAnon.State.Role != "spectator" {
		t.Fatalf("anonymous public state = %d %+v, want spectator view", status, publicAnon)
	}
	status, publicHost := state(public.RoomID, public.SeatToken)
	if status != http.StatusOK || publicHost.State == nil || publicHost.State.YourSeat != "host" {
		t.Fatalf("seat-token public state = %d %+v, want host view", status, publicHost)
	}

	session, err := sessions.Issue("registered-spectator", "")
	if err != nil {
		t.Fatal(err)
	}
	ablyToken := func(roomID, spectatorID string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/ably-token?roomId="+roomID+
			"&spectatorId="+spectatorID+"&sessionToken="+session.Token, nil))
		return rec
	}
	if rec := ablyToken(private.RoomID, "unregistered"); rec.Code != http.StatusForbidden {
		t.Fatalf("unregistered private Ably spectator = %d %s, want 403", rec.Code, rec.Body.String())
	}
	registered, _, err := mgr.Rooms().RegisterSpectator(private.RoomID)
	if err != nil {
		t.Fatal(err)
	}
	if rec := ablyToken(private.RoomID, registered); rec.Code != http.StatusForbidden {
		t.Fatalf("registered private Ably spectator = %d %s, want 403 like SSE", rec.Code, rec.Body.String())
	}
	publicSpectator, _, err := mgr.Rooms().RegisterSpectator(public.RoomID)
	if err != nil {
		t.Fatal(err)
	}
	if rec := ablyToken(public.RoomID, publicSpectator); rec.Code != http.StatusOK {
		t.Fatalf("registered public Ably spectator = %d %s, want 200", rec.Code, rec.Body.String())
	}
}

func TestAuditSeatTokenUsesPrivateSSEProjection(t *testing.T) {
	for _, endpoint := range []string{"events", "stream"} {
		t.Run(endpoint, func(t *testing.T) {
			mgr := newTestManager()
			h := APIHandler(mgr)
			room := decodeRoomResponse(t, postJSON(t, h, "/api/room/create", `{"timeControl":"unlimited","side":"white"}`))
			decodeRoomResponse(t, postJSON(t, h, "/api/room/join", `{"roomId":"`+room.RoomID+`"}`))
			decodeRoomResponse(t, postJSON(t, h, "/api/room/start", `{"roomId":"`+room.RoomID+`","clientId":"`+room.SeatToken+`"}`))

			srv := httptest.NewServer(h)
			defer srv.Close()
			path := "/api/room/events?roomId=" + room.RoomID + "&clientId=" + room.SeatToken
			if endpoint == "stream" {
				path = "/api/rooms/" + room.RoomID + "/stream?clientId=" + room.SeatToken
			}
			state := firstAuditSSEState(t, srv.URL+path)
			if state.YourSeat != "host" || state.YourColor != "w" || state.Role != "host" {
				t.Fatalf("seat token received non-host projection %+v", state)
			}
			if state.Game == nil || len(state.Game.LegalMoves) == 0 {
				t.Fatalf("seat-token host lost private legal moves: %+v", state.Game)
			}
		})
	}
}

func firstAuditSSEState(t *testing.T, rawURL string) *RoomState {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		t.Fatalf("SSE status = %d: %s", resp.StatusCode, body)
	}

	scanner := bufio.NewScanner(resp.Body)
	eventName := ""
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "event: ") {
			eventName = strings.TrimPrefix(line, "event: ")
			continue
		}
		if eventName != "state" || !strings.HasPrefix(line, "data: ") {
			continue
		}
		var state RoomState
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &state); err != nil {
			t.Fatalf("invalid state event: %v", err)
		}
		return &state
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("reading SSE state: %v", err)
	}
	t.Fatal("SSE closed before a state event")
	return nil
}
