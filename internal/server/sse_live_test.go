package server

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestSSELiveThroughMiddleware exercises a real network server. httptest.ResponseRecorder
// implements http.Flusher, so recorder-based tests cannot catch a middleware that hides
// the underlying writer's Flush method from SSE handlers.
func TestSSELiveThroughMiddleware(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	created := postJSONAny(t, h, "/api/room/create", map[string]any{"timeControl": "unlimited", "isPublic": true})
	var room RoomResponse
	if err := json.Unmarshal(created.Body.Bytes(), &room); err != nil {
		t.Fatal(err)
	}

	finished := make(chan struct{})
	wrapped := mgr.Metrics().Middleware(h)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(finished)
		wrapped.ServeHTTP(w, r)
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	url := srv.URL + "/api/rooms/" + room.RoomID + "/stream?clientId=" + room.ClientID
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body := make([]byte, 256)
		n, _ := resp.Body.Read(body)
		t.Fatalf("SSE status = %d, want 200; body: %q", resp.StatusCode, string(body[:n]))
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("SSE content type = %q, want text/event-stream", ct)
	}

	lines := make(chan string, 64)
	go func() {
		defer close(lines)
		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
	}()
	var connected, hello bool
	for !(connected && hello) {
		select {
		case line, ok := <-lines:
			if !ok {
				t.Fatal("SSE stream closed before : connected and hello frames")
			}
			if strings.HasPrefix(line, ": connected") {
				connected = true
			}
			if strings.HasPrefix(line, "event: hello") {
				hello = true
			}
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for SSE frames")
		}
	}

	// The middleware records its observation after the handler returns, so
	// close the stream and wait for that return before reading counters.
	cancel()
	for range lines {
	}
	select {
	case <-finished:
	case <-time.After(3 * time.Second):
		t.Fatal("SSE request did not finish after cancel")
	}

	snap := mgr.Metrics().Snapshot()
	if snap.RequestsTotal < 1 || snap.Requests2xx < 1 {
		t.Fatalf("metrics did not count the SSE request: %+v", snap)
	}
}

// liveSSEFirstFrame starts a real network server with the metrics middleware
// in place and waits (bounded) for a frame with the given prefix.
func liveSSEFirstFrame(t *testing.T, mgr *Manager, h http.Handler, path, want string) {
	t.Helper()
	srv := httptest.NewServer(mgr.Metrics().Middleware(h))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: status %d, want 200", path, resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("GET %s: content type %q", path, ct)
	}

	lines := make(chan string, 32)
	go func() {
		defer close(lines)
		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
	}()
	deadline := time.NewTimer(2 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case line, ok := <-lines:
			if !ok {
				t.Fatalf("GET %s: stream closed before %q", path, want)
			}
			if strings.HasPrefix(line, want) {
				cancel()
				for range lines {
				}
				return
			}
		case <-deadline.C:
			t.Fatalf("GET %s: timed out waiting for %q", path, want)
		}
	}
}

func TestSSELiveAllEndpoints(t *testing.T) {
	t.Run("room_stream", func(t *testing.T) {
		mgr := NewManagerWithConfig("internal", "")
		h := APIHandler(mgr)
		created := postJSONAny(t, h, "/api/room/create", map[string]any{"timeControl": "unlimited", "isPublic": true})
		var room RoomResponse
		if err := json.Unmarshal(created.Body.Bytes(), &room); err != nil {
			t.Fatal(err)
		}
		liveSSEFirstFrame(t, mgr, h, "/api/rooms/"+room.RoomID+"/stream?clientId="+room.ClientID, ": connected")
	})
	t.Run("room_events", func(t *testing.T) {
		mgr := NewManagerWithConfig("internal", "")
		h := APIHandler(mgr)
		created := postJSONAny(t, h, "/api/room/create", map[string]any{"timeControl": "unlimited", "isPublic": true})
		var room RoomResponse
		if err := json.Unmarshal(created.Body.Bytes(), &room); err != nil {
			t.Fatal(err)
		}
		liveSSEFirstFrame(t, mgr, h, "/api/room/events?roomId="+room.RoomID+"&clientId="+room.ClientID, "event: hello")
	})
	t.Run("arena_events", func(t *testing.T) {
		mgr := NewManagerWithConfig("internal", "")
		h := APIHandler(mgr)
		arena, err := mgr.Arenas().Create(ArenaRequest{Name: "Live SSE", IsPublic: true, PlayerID: "host", PlayerName: "Host"})
		if err != nil {
			t.Fatal(err)
		}
		liveSSEFirstFrame(t, mgr, h, "/api/arena/events?id="+arena.ID, "event: arena_leaderboard")
	})
}
