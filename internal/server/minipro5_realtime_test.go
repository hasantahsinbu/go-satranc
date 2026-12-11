package server

// MINIPRO-5: realtime multiplayer protocol resilience over real HTTP/SSE.
//
// There is no WebSocket in this codebase (see the MINIPRO-5 report):
// moves are authoritative HTTP POSTs and state arrives on Server-Sent
// Events. These tests therefore drive a real httptest server with real
// HTTP clients and real SSE streams. Waiting is always on received
// frames (bounded), never on time.Sleep-based guesses.

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// --- environment -----------------------------------------------------------

type minipro5Env struct {
	mgr    *Manager
	srv    *httptest.Server
	client *http.Client
}

func newMinipro5Env(t *testing.T) *minipro5Env {
	t.Helper()
	mgr := authenticatedTestManager(t)
	srv := httptest.NewServer(APIHandler(mgr))
	t.Cleanup(srv.Close)
	return &minipro5Env{mgr: mgr, srv: srv, client: srv.Client()}
}

func (e *minipro5Env) post(t *testing.T, path, body string) (int, []byte) {
	t.Helper()
	resp, err := e.client.Post(e.srv.URL+path, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		t.Fatalf("POST %s read: %v", path, err)
	}
	return resp.StatusCode, data
}

func (e *minipro5Env) postOK(t *testing.T, path, body string) RoomResponse {
	t.Helper()
	code, data := e.post(t, path, body)
	var rr RoomResponse
	if err := json.Unmarshal(data, &rr); err != nil {
		t.Fatalf("POST %s: bad JSON status %d: %v (%s)", path, code, err, data)
	}
	if code != http.StatusOK || !rr.OK {
		t.Fatalf("POST %s = %d %q, want 200 ok (body %s)", path, code, rr.Error, data)
	}
	return rr
}

// createStartedRoom creates a public room over HTTP, seats a guest and
// starts the match. It returns public ids and seat tokens.
func (e *minipro5Env) createStartedRoom(t *testing.T, timeControl string) (roomID, hostID, hostToken, guestID, guestToken string) {
	t.Helper()
	created := e.postOK(t, "/api/room/create", fmt.Sprintf(`{"timeControl":%q,"isPublic":true}`, timeControl))
	joined := e.postOK(t, "/api/room/join", fmt.Sprintf(`{"roomId":%q}`, created.RoomID))
	e.postOK(t, "/api/room/start", fmt.Sprintf(`{"roomId":%q,"clientId":%q}`, created.RoomID, created.SeatToken))
	return created.RoomID, created.ClientID, created.SeatToken, joined.ClientID, joined.SeatToken
}

func roomMoveBody(roomID, clientID, from, to string, ply *int) string {
	m := map[string]any{
		"roomId": roomID, "clientId": clientID, "from": from, "to": to, "promo": "",
	}
	if ply != nil {
		m["ply"] = *ply
	}
	raw, _ := json.Marshal(m)
	return string(raw)
}

func intPtr(v int) *int { return &v }

// move posts a room move and returns status + parsed response.
func (e *minipro5Env) move(t *testing.T, roomID, clientID, from, to string, ply *int) (int, RoomResponse) {
	t.Helper()
	code, data := e.post(t, "/api/room/move", roomMoveBody(roomID, clientID, from, to, ply))
	var rr RoomResponse
	_ = json.Unmarshal(data, &rr)
	return code, rr
}

func (e *minipro5Env) moveOK(t *testing.T, roomID, clientID, from, to string, ply *int) RoomResponse {
	t.Helper()
	code, rr := e.move(t, roomID, clientID, from, to, ply)
	if code != http.StatusOK || !rr.OK {
		t.Fatalf("move %s%s ply=%v = %d err %q, want 200", from, to, plyStr(ply), code, rr.Error)
	}
	return rr
}

func plyStr(p *int) string {
	if p == nil {
		return "<absent>"
	}
	return strconv.Itoa(*p)
}

func (e *minipro5Env) getState(t *testing.T, roomID, credential string) *RoomState {
	t.Helper()
	resp, err := e.client.Get(e.srv.URL + "/api/room/state?roomId=" + roomID + "&clientId=" + credential)
	if err != nil {
		t.Fatalf("GET state: %v", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var rr RoomResponse
	if err := json.Unmarshal(data, &rr); err != nil || !rr.OK || rr.State == nil {
		t.Fatalf("GET state = %d %s", resp.StatusCode, data)
	}
	return rr.State
}

// --- SSE test client -------------------------------------------------------

type sseFrame struct {
	ID     uint64
	Event  string
	Data   string
	IsTick bool
}

type sseClient struct {
	frames chan sseFrame
	cancel context.CancelFunc
	done   chan struct{}
	once   sync.Once
	// lastID and ids are only touched by waitFrame, which tests call
	// from their own goroutine, so no extra synchronisation is needed.
	lastID uint64
	ids    []uint64
}

func (e *minipro5Env) connectSSE(t *testing.T, path string) *sseClient {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, e.srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := e.client.Do(req)
	if err != nil {
		t.Fatalf("SSE connect %s: %v", path, err)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		cancel()
		t.Fatalf("SSE connect %s = %d (%s), want 200", path, resp.StatusCode, body)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		resp.Body.Close()
		cancel()
		t.Fatalf("SSE %s content-type %q", path, ct)
	}
	c := &sseClient{frames: make(chan sseFrame, 1024), cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(c.done)
		defer resp.Body.Close()
		scanner := bufio.NewScanner(resp.Body)
		scanner.Buffer(make([]byte, 64<<10), 8<<20)
		var cur sseFrame
		for scanner.Scan() {
			line := scanner.Text()
			if line == "" {
				if cur.Event != "" || cur.Data != "" {
					c.frames <- cur
				}
				cur = sseFrame{}
				continue
			}
			switch {
			case strings.HasPrefix(line, ":"):
				cur.Event = "__comment__"
				cur.Data = line
			case strings.HasPrefix(line, "id:"):
				n, _ := strconv.ParseUint(strings.TrimSpace(strings.TrimPrefix(line, "id:")), 10, 64)
				cur.ID = n
			case strings.HasPrefix(line, "event:"):
				cur.Event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
				if cur.Event == "tick" {
					cur.IsTick = true
				}
			case strings.HasPrefix(line, "data:"):
				d := strings.TrimPrefix(line, "data:")
				d = strings.TrimPrefix(d, " ")
				if cur.Data != "" {
					cur.Data += "\n"
				}
				cur.Data += d
			}
		}
	}()
	t.Cleanup(c.close)
	return c
}

func (c *sseClient) close() {
	c.once.Do(func() {
		c.cancel()
		select {
		case <-c.done:
		case <-time.After(3 * time.Second):
		}
	})
}

// waitFrame consumes frames until pred matches or the bounded wait expires.
func (c *sseClient) waitFrame(t *testing.T, desc string, pred func(sseFrame) bool) sseFrame {
	t.Helper()
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case f := <-c.frames:
			if f.ID > 0 {
				c.lastID = f.ID
				if isStateFrame(f) {
					c.ids = append(c.ids, f.ID)
				}
			}
			if pred(f) {
				return f
			}
		case <-deadline.C:
			t.Fatalf("timed out waiting for SSE frame: %s", desc)
			return sseFrame{}
		}
	}
}

func frameState(t *testing.T, f sseFrame) *RoomState {
	t.Helper()
	var st RoomState
	if err := json.Unmarshal([]byte(f.Data), &st); err != nil {
		t.Fatalf("frame %q data is not a RoomState: %v (%q)", f.Event, err, f.Data)
	}
	return &st
}

func isStateFrame(f sseFrame) bool { return f.Event == "state" || f.Event == "hello" }

// waitMoveCount waits for a state/hello frame whose game has >= n moves.
func (c *sseClient) waitMoveCount(t *testing.T, n int) *RoomState {
	t.Helper()
	var got *RoomState
	c.waitFrame(t, fmt.Sprintf("moveCount>=%d", n), func(f sseFrame) bool {
		if !isStateFrame(f) {
			return false
		}
		var st RoomState
		if err := json.Unmarshal([]byte(f.Data), &st); err != nil || st.Game == nil {
			return false
		}
		if st.MoveCount >= n {
			got = &st
			return true
		}
		return false
	})
	return got
}

// registerSpectator registers a user over HTTP, spectates the room and
// returns (spectatorID, sessionToken).
func (e *minipro5Env) registerSpectator(t *testing.T, roomID string) (string, string) {
	t.Helper()
	// The session credential is delivered only as an HttpOnly cookie
	// (V21-22); it is never echoed in a JSON body.
	resp, err := e.client.Post(e.srv.URL+"/api/auth/register", "application/json",
		strings.NewReader(`{"username":"mp5-spec","password":"password123"}`))
	if err != nil {
		t.Fatalf("register spectator: %v", err)
	}
	var token string
	for _, c := range resp.Cookies() {
		if c.Name == sessionCookieName && c.Value != "" {
			token = c.Value
		}
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || token == "" {
		t.Fatalf("register spectator = %d, cookie token present=%v", resp.StatusCode, token != "")
	}
	code, data := e.post(t, "/api/rooms/"+roomID+"/spectate", fmt.Sprintf(`{"sessionToken":%q}`, token))
	auth := AuthResponse{Token: token}
	var spec SpectateResponse
	if err := json.Unmarshal(data, &spec); err != nil || code != http.StatusOK || !spec.OK || spec.SpectatorID == "" {
		t.Fatalf("spectate = %d %s", code, data)
	}
	return spec.SpectatorID, auth.Token
}

// --- ply / idempotency (red-first test, MINIPRO-5 §3) ---------------------

func TestMinipro5PlyIdempotency(t *testing.T) {
	e := newMinipro5Env(t)
	roomID, _, hostToken, _, guestToken := e.createStartedRoom(t, "unlimited")

	// Future ply on the very first move must be rejected, board untouched.
	code, rr := e.move(t, roomID, hostToken, "e2", "e4", intPtr(1))
	if code == http.StatusOK || rr.OK {
		t.Fatalf("future ply=1 at moveCount=0 accepted (code %d rr %+v)", code, rr)
	}
	if st := e.getState(t, roomID, hostToken); st.MoveCount != 0 {
		t.Fatalf("future ply changed board: moveCount=%d", st.MoveCount)
	}

	// Correct ply applies exactly once; the same request replayed twice
	// (at-least-once delivery) must not apply again.
	e.moveOK(t, roomID, hostToken, "e2", "e4", intPtr(0))
	for i := 0; i < 2; i++ {
		code, rr = e.move(t, roomID, hostToken, "e2", "e4", intPtr(0))
		if code == http.StatusOK || rr.OK {
			t.Fatalf("duplicate ply=0 attempt %d accepted (code %d)", i, code)
		}
		if !strings.Contains(rr.Error, "stale ply") {
			t.Fatalf("duplicate ply error = %q, want stale ply", rr.Error)
		}
	}
	if st := e.getState(t, roomID, hostToken); st.MoveCount != 1 {
		t.Fatalf("duplicate changed board: moveCount=%d want 1", st.MoveCount)
	}

	// Stale ply from the side to move, and a negative ply, are rejected.
	if code, rr = e.move(t, roomID, guestToken, "e7", "e5", intPtr(0)); code == http.StatusOK || !strings.Contains(rr.Error, "stale ply") {
		t.Fatalf("guest stale ply=0 at moveCount=1: code=%d err=%q", code, rr.Error)
	}
	if code, rr = e.move(t, roomID, guestToken, "e7", "e5", intPtr(-1)); code == http.StatusOK || !strings.Contains(rr.Error, "stale ply") {
		t.Fatalf("guest negative ply: code=%d err=%q", code, rr.Error)
	}
	// Future ply from the side to move is rejected before legality.
	if code, rr = e.move(t, roomID, guestToken, "e7", "e5", intPtr(5)); code == http.StatusOK || !strings.Contains(rr.Error, "future ply") {
		t.Fatalf("guest future ply=5 at moveCount=1: code=%d err=%q", code, rr.Error)
	}

	// Legacy clients without ply keep working (backward compatible).
	e.moveOK(t, roomID, guestToken, "e7", "e5", nil)
	// And ply-aware clients continue in sequence.
	e.moveOK(t, roomID, hostToken, "f1", "c4", intPtr(2))

	st := e.getState(t, roomID, hostToken)
	if st.MoveCount != 3 || len(st.Game.Moves) != 3 || st.Game.Moves[2] != "Bc4" {
		t.Fatalf("final state moveCount=%d moves=%v, want [e4 e5 Bc4]", st.MoveCount, st.Game.Moves)
	}

	// The stale/future rejections carry a resync snapshot.
	code, rr = e.move(t, roomID, hostToken, "g1", "f3", intPtr(0))
	if code != http.StatusBadRequest || rr.State == nil || rr.State.MoveCount != 3 || rr.MoveCount != 3 {
		t.Fatalf("stale ply resync = code %d state=%v moveCount=%d, want 400 + snapshot(3)", code, rr.State != nil, rr.MoveCount)
	}
}

// --- (a) full game over real SSE: Scholar's mate ---------------------------

func TestMinipro5FullGameScholarsMate(t *testing.T) {
	e := newMinipro5Env(t)
	roomID, _, hostToken, _, guestToken := e.createStartedRoom(t, "unlimited")
	specID, specToken := e.registerSpectator(t, roomID)

	hostSSE := e.connectSSE(t, "/api/rooms/"+roomID+"/stream?clientId="+hostToken)
	guestSSE := e.connectSSE(t, "/api/rooms/"+roomID+"/stream?clientId="+guestToken)
	specSSE := e.connectSSE(t, "/api/rooms/"+roomID+"/stream?spectatorId="+specID+"&sessionToken="+specToken)

	// All three are synchronized before the first move.
	for name, c := range map[string]*sseClient{"host": hostSSE, "guest": guestSSE, "spectator": specSSE} {
		hello := c.waitFrame(t, name+" hello", isStateFrame)
		if st := frameState(t, hello); st.MoveCount != 0 {
			t.Fatalf("%s hello moveCount=%d, want 0", name, st.MoveCount)
		}
	}

	script := []struct {
		token    string
		from, to string
		san      string
		clients  []*sseClient
	}{
		{hostToken, "e2", "e4", "e4", nil},
		{guestToken, "e7", "e5", "e5", nil},
		{hostToken, "f1", "c4", "Bc4", nil},
		{guestToken, "b8", "c6", "Nc6", nil},
		{hostToken, "d1", "h5", "Qh5", nil},
		{guestToken, "g8", "f6", "Nf6", nil},
		{hostToken, "h5", "f7", "Qxf7#", nil},
	}
	for i, mv := range script {
		e.moveOK(t, roomID, mv.token, mv.from, mv.to, intPtr(i))
		// Both players observe every ply on their own stream.
		for name, c := range map[string]*sseClient{"host": hostSSE, "guest": guestSSE} {
			st := c.waitMoveCount(t, i+1)
			if st.Game.Moves[i] != mv.san {
				t.Fatalf("%s after ply %d: moves=%v, want last %s", name, i, st.Game.Moves, mv.san)
			}
		}
	}

	// The spectator receives the complete, ordered, finished game.
	// Capture the raw final frame to prove the public projection.
	var final *RoomState
	finalFrame := specSSE.waitFrame(t, "spectator final state", func(f sseFrame) bool {
		if !isStateFrame(f) {
			return false
		}
		var st RoomState
		if err := json.Unmarshal([]byte(f.Data), &st); err != nil || st.Game == nil || st.MoveCount < 7 {
			return false
		}
		final = &st
		return true
	})
	if final == nil || final.Status != "finished" || final.Game.Status != "white_won" || final.Game.ResultReason != "checkmate" {
		t.Fatalf("spectator final status=%q game=%q reason=%q, want finished/white_won/checkmate", final.Status, final.Game.Status, final.Game.ResultReason)
	}
	want := []string{"e4", "e5", "Bc4", "Nc6", "Qh5", "Nf6", "Qxf7#"}
	if len(final.Game.Moves) != len(want) {
		t.Fatalf("spectator moves=%v, want %v", final.Game.Moves, want)
	}
	for i, san := range want {
		if final.Game.Moves[i] != san {
			t.Fatalf("spectator moves=%v, want %v", final.Game.Moves, want)
		}
	}
	// Spectator view is public: no private per-player fields leak.
	for _, secret := range []string{`"legalMoves"`, `"playerColor"`, `"yourColor":"w"`, `"yourColor":"b"`} {
		if strings.Contains(finalFrame.Data, secret) {
			t.Fatalf("spectator frame leaked %s: %s", secret, finalFrame.Data)
		}
	}
}

// --- (b) mid-game disconnect + reconnect resync ----------------------------

func TestMinipro5ReconnectResyncMidGame(t *testing.T) {
	e := newMinipro5Env(t)
	roomID, _, hostToken, _, guestToken := e.createStartedRoom(t, "3+0")

	guestSSE := e.connectSSE(t, "/api/rooms/"+roomID+"/stream?clientId="+guestToken)
	guestSSE.waitFrame(t, "guest hello", isStateFrame)
	e.moveOK(t, roomID, hostToken, "e2", "e4", intPtr(0))
	guestSSE.waitMoveCount(t, 1)
	e.moveOK(t, roomID, guestToken, "e7", "e5", intPtr(1))
	guestSSE.waitMoveCount(t, 2)
	lastSeen := guestSSE.lastID
	if lastSeen == 0 {
		t.Fatal("guest stream never reported an event id")
	}

	// The guest vanishes without ceremony: stream dropped, no ping.
	guestSSE.close()
	e.moveOK(t, roomID, hostToken, "f1", "c4", intPtr(2))

	// Server-side presence expires the seat and pauses the clock.
	room, ok := e.mgr.Rooms().Get(roomID)
	if !ok {
		t.Fatal("room missing")
	}
	room.mu.Lock()
	if seat := seatOfLocked(room, guestToken); seat != nil {
		seat.LastSeen = time.Now().Add(-time.Hour)
	} else {
		t.Fatal("guest seat not found by token")
	}
	room.mu.Unlock()
	e.mgr.Rooms().SweepStale(20 * time.Second)
	st := e.getState(t, roomID, hostToken)
	if st.GuestConnected {
		t.Fatal("guest still connected after stale sweep")
	}
	if st.Game.Clocks.Running {
		t.Fatal("clock still running while a seat is disconnected")
	}

	// A forged reclaim token is rejected; the real seat token reclaims.
	code, data := e.post(t, "/api/room/reclaim", fmt.Sprintf(`{"roomId":%q,"clientId":"bogus-token"}`, roomID))
	if code != http.StatusOK && code != http.StatusBadRequest {
		t.Fatalf("bogus reclaim code=%d body=%s", code, data)
	}
	var bogus RoomResponse
	_ = json.Unmarshal(data, &bogus)
	if bogus.OK {
		t.Fatalf("bogus reclaim accepted: %s", data)
	}
	e.postOK(t, "/api/room/reclaim", fmt.Sprintf(`{"roomId":%q,"clientId":%q}`, roomID, guestToken))
	st = e.getState(t, roomID, hostToken)
	if !st.GuestConnected {
		t.Fatal("guest not reconnected after reclaim")
	}
	if !st.Game.Clocks.Running {
		t.Fatal("clock did not resume after both seats reconnected")
	}

	// SSE reconnect with Last-Event-ID: replay/hello brings the guest
	// to the current position, clocks included, then play continues.
	guestSSE2 := e.connectSSE(t, "/api/rooms/"+roomID+"/stream?clientId="+guestToken+fmt.Sprintf("&lastEventId=%d", lastSeen))
	synced := guestSSE2.waitMoveCount(t, 3)
	if len(synced.Game.Moves) != 3 || synced.Game.Moves[2] != "Bc4" {
		t.Fatalf("resync moves=%v, want [... Bc4]", synced.Game.Moves)
	}
	if synced.Game.Clocks.White <= 0 || synced.Game.Clocks.Black <= 0 || synced.Game.Clocks.White > 180_000 || synced.Game.Clocks.Black > 180_000 {
		t.Fatalf("resync clocks=%+v, want both in (0,180000]ms", synced.Game.Clocks)
	}
	e.moveOK(t, roomID, guestToken, "b8", "c6", intPtr(3))
	if st := guestSSE2.waitMoveCount(t, 4); len(st.Game.Moves) != 4 || st.Game.Moves[3] != "Nc6" {
		t.Fatalf("post-resync moves=%v, want Nc6 last", st.Game.Moves)
	}
}

// --- (d) delayed / reordered delivery ---------------------------------------

type minipro5Gate struct {
	next    http.Handler
	token   string
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (g *minipro5Gate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost && r.URL.Path == "/api/room/move" && r.Body != nil {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		r.Body.Close()
		r.Body = io.NopCloser(strings.NewReader(string(body)))
		if strings.Contains(string(body), g.token) {
			g.once.Do(func() { close(g.entered) })
			select {
			case <-g.release:
			case <-time.After(30 * time.Second):
			}
		}
	}
	g.next.ServeHTTP(w, r)
}

func TestMinipro5DelayedMoveReordering(t *testing.T) {
	mgr := authenticatedTestManager(t)
	gate := &minipro5Gate{
		next:    APIHandler(mgr),
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	srv := httptest.NewServer(gate)
	t.Cleanup(srv.Close)
	e := &minipro5Env{mgr: mgr, srv: srv, client: srv.Client()}

	roomID, _, hostToken, _, guestToken := e.createStartedRoom(t, "unlimited")
	gate.token = hostToken
	hostSSE := e.connectSSE(t, "/api/rooms/"+roomID+"/stream?clientId="+hostToken)
	hostSSE.waitFrame(t, "host hello", isStateFrame)

	// Host's e4 is in flight but delayed inside the gate (a slow
	// network segment between client and authoritative handler).
	hostResult := make(chan int, 1)
	go func() {
		resp, err := e.client.Post(srv.URL+"/api/room/move", "application/json",
			strings.NewReader(roomMoveBody(roomID, hostToken, "e2", "e4", intPtr(0))))
		if err != nil {
			hostResult <- -1
			return
		}
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, resp.Body)
		hostResult <- resp.StatusCode
	}()
	select {
	case <-gate.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("gated host move never entered the handler")
	}

	// The guest's e5 arrives first (reordering): it must be rejected
	// because it is not black's turn yet, and the board stays empty.
	code, rr := e.move(t, roomID, guestToken, "e7", "e5", intPtr(0))
	if code == http.StatusOK || rr.OK {
		t.Fatalf("early e5 accepted: code=%d rr=%+v", code, rr)
	}
	if st := e.getState(t, roomID, hostToken); st.MoveCount != 0 {
		t.Fatalf("early e5 changed board: moveCount=%d", st.MoveCount)
	}

	// Release the delayed host move; then the guest retries in order.
	close(gate.release)
	select {
	case code := <-hostResult:
		if code != http.StatusOK {
			t.Fatalf("delayed host e4 status=%d, want 200", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("delayed host move never completed")
	}
	e.moveOK(t, roomID, guestToken, "e7", "e5", intPtr(1))
	st := hostSSE.waitMoveCount(t, 2)
	if len(st.Game.Moves) != 2 || st.Game.Moves[0] != "e4" || st.Game.Moves[1] != "e5" {
		t.Fatalf("moves=%v, want [e4 e5]", st.Game.Moves)
	}
}

// --- (e) simultaneous moves --------------------------------------------------

func TestMinipro5SimultaneousMovesOnlyTurnApplies(t *testing.T) {
	e := newMinipro5Env(t)
	roomID, _, hostToken, _, guestToken := e.createStartedRoom(t, "unlimited")
	hostSSE := e.connectSSE(t, "/api/rooms/"+roomID+"/stream?clientId="+hostToken)
	hostSSE.waitFrame(t, "host hello", isStateFrame)

	type result struct {
		by   string
		code int
	}
	results := make(chan result, 2)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, mv := range []struct{ name, token, from, to string }{
		{"host", hostToken, "e2", "e4"},
		{"guest", guestToken, "e7", "e5"},
	} {
		wg.Add(1)
		go func(name, token, from, to string) {
			defer wg.Done()
			<-start
			resp, err := e.client.Post(e.srv.URL+"/api/room/move", "application/json",
				strings.NewReader(roomMoveBody(roomID, token, from, to, intPtr(0))))
			if err != nil {
				results <- result{name, -1}
				return
			}
			defer resp.Body.Close()
			_, _ = io.Copy(io.Discard, resp.Body)
			results <- result{name, resp.StatusCode}
		}(mv.name, mv.token, mv.from, mv.to)
	}
	close(start)
	wg.Wait()
	close(results)
	codes := map[string]int{}
	for r := range results {
		codes[r.by] = r.code
	}
	if codes["host"] != http.StatusOK {
		t.Fatalf("host simultaneous move code=%d, want 200 (guest can never precede it)", codes["host"])
	}
	st := e.getState(t, roomID, hostToken)
	switch codes["guest"] {
	case http.StatusOK:
		// Guest landed strictly after host: legal alternating prefix.
		if st.MoveCount != 2 || st.Game.Moves[0] != "e4" || st.Game.Moves[1] != "e5" {
			t.Fatalf("guest applied early: moves=%v", st.Game.Moves)
		}
	default:
		if st.MoveCount != 1 || st.Game.Moves[0] != "e4" {
			t.Fatalf("guest rejected but board wrong: moves=%v", st.Game.Moves)
		}
		e.moveOK(t, roomID, guestToken, "e7", "e5", intPtr(1))
	}
	if st := hostSSE.waitMoveCount(t, 2); len(st.Game.Moves) != 2 {
		t.Fatalf("host stream moves=%v, want 2 plies", st.Game.Moves)
	}
	// SSE ids on one stream are strictly increasing (no dup/reorder).
	for i := 1; i < len(hostSSE.ids); i++ {
		if hostSSE.ids[i] <= hostSSE.ids[i-1] {
			t.Fatalf("host stream ids not strictly increasing: %v", hostSSE.ids)
		}
	}
}

// --- §2 server authority + §5 malformed/flood inputs -------------------------

func TestMinipro5ServerAuthorityNegatives(t *testing.T) {
	e := newMinipro5Env(t)
	roomID, hostID, hostToken, _, guestToken := e.createStartedRoom(t, "unlimited")
	specID, _ := e.registerSpectator(t, roomID)

	cases := []struct {
		name string
		body string
		want int
	}{
		{"guest moves white's pawn", roomMoveBody(roomID, guestToken, "e2", "e4", nil), http.StatusBadRequest},
		{"illegal pawn leap", roomMoveBody(roomID, hostToken, "e2", "e5", nil), http.StatusBadRequest},
		{"public seat id without token", roomMoveBody(roomID, hostID, "e2", "e4", nil), http.StatusForbidden},
		{"spectator attempts move", roomMoveBody(roomID, specID, "e2", "e4", nil), http.StatusForbidden},
		{"unknown action", fmt.Sprintf(`{"roomId":%q,"clientId":%q,"action":"dance"}`, roomID, hostToken), http.StatusBadRequest},
		{"unknown signal type", fmt.Sprintf(`{"roomId":%q,"clientId":%q,"type":"explode","data":{}}`, roomID, hostToken), http.StatusBadRequest},
		{"broken JSON", `{"roomId":`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		code, data := e.post(t, "/api/room/move", tc.body)
		if tc.name == "unknown action" {
			code, data = e.post(t, "/api/room/action", tc.body)
		}
		if tc.name == "unknown signal type" {
			code, data = e.post(t, "/api/room/signal", tc.body)
		}
		if code != tc.want {
			t.Errorf("%s: code=%d want %d body=%s", tc.name, code, tc.want, data)
		}
	}
	if st := e.getState(t, roomID, hostToken); st.MoveCount != 0 {
		t.Fatalf("negative cases changed the board: moveCount=%d", st.MoveCount)
	}

	// Forged authoritative fields are ignored: the move is validated
	// by the engine alone and the resulting state is the engine's.
	forged := fmt.Sprintf(`{"roomId":%q,"clientId":%q,"from":"e2","to":"e4","ply":0,`+
		`"fen":"8/8/8/8/8/8/8/K6k b - - 99 99","result":"black_won","status":"black_won",`+
		`"clocks":{"white":1,"black":1},"legalMoves":[],"moveCount":147}`, roomID, hostToken)
	code, data := e.post(t, "/api/room/move", forged)
	if code != http.StatusOK {
		t.Fatalf("forged-field move code=%d body=%s, want 200 (fields ignored)", code, data)
	}
	st := e.getState(t, roomID, hostToken)
	if st.MoveCount != 1 || len(st.Game.Moves) != 1 || st.Game.Moves[0] != "e4" || st.Game.Turn != "b" || st.Game.ResultReason != "" || st.Game.Status != "playing" {
		t.Fatalf("state after forged move = %+v moves=%v, want clean e4", st.Game, st.Game.Moves)
	}

	// Oversized body (>1MiB decode cap) is rejected, server unharmed.
	big := fmt.Sprintf(`{"roomId":%q,"clientId":%q,"pad":%q}`, roomID, hostToken, strings.Repeat("x", (1<<20)+16))
	if code, _ := e.post(t, "/api/room/move", big); code != http.StatusBadRequest {
		t.Fatalf("oversized body code=%d, want 400", code)
	}
	if st := e.getState(t, roomID, hostToken); st.MoveCount != 1 {
		t.Fatalf("oversized body changed board: moveCount=%d", st.MoveCount)
	}

	// A move before the match starts is rejected on a fresh room.
	fresh := e.postOK(t, "/api/room/create", `{"timeControl":"unlimited","isPublic":true}`)
	if code, _ := e.move(t, fresh.RoomID, fresh.SeatToken, "e2", "e4", intPtr(0)); code != http.StatusBadRequest {
		t.Fatalf("pre-start move code=%d, want 400", code)
	}
}

// --- §4 two tabs, one seat ----------------------------------------------------

func TestMinipro5TwoTabsSameSeatCoexist(t *testing.T) {
	e := newMinipro5Env(t)
	roomID, _, hostToken, _, guestToken := e.createStartedRoom(t, "unlimited")
	e.moveOK(t, roomID, hostToken, "e2", "e4", intPtr(0))

	// Same seat token, two independent SSE streams (two browser tabs).
	tab1 := e.connectSSE(t, "/api/rooms/"+roomID+"/stream?clientId="+hostToken)
	tab2 := e.connectSSE(t, "/api/rooms/"+roomID+"/stream?clientId="+hostToken)
	tab1.waitMoveCount(t, 1)
	tab2.waitMoveCount(t, 1)

	// Reclaiming the seat from a third context does not kick the tabs:
	// the defined policy is shared-seat (both tabs watch and may act).
	e.postOK(t, "/api/room/reclaim", fmt.Sprintf(`{"roomId":%q,"clientId":%q}`, roomID, hostToken))

	e.moveOK(t, roomID, guestToken, "e7", "e5", intPtr(1))
	for name, tab := range map[string]*sseClient{"tab1": tab1, "tab2": tab2} {
		st := tab.waitMoveCount(t, 2)
		if len(st.Game.Moves) != 2 || st.Game.Moves[1] != "e5" {
			t.Fatalf("%s moves=%v, want [e4 e5]", name, st.Game.Moves)
		}
	}
}

// --- §4 heartbeat + §5 replay gap resync --------------------------------------

func TestMinipro5HeartbeatTick(t *testing.T) {
	e := newMinipro5Env(t)
	roomID, _, hostToken, _, _ := e.createStartedRoom(t, "unlimited")
	c := e.connectSSE(t, "/api/rooms/"+roomID+"/stream?clientId="+hostToken)
	c.waitFrame(t, "hello", isStateFrame)
	// The stream endpoint emits a tick (with serverNow) every second;
	// observing one proves dead-connection detection has a live pulse
	// and the 30s write deadline in sseWrite bounds a silent peer.
	tick := c.waitFrame(t, "tick heartbeat", func(f sseFrame) bool { return f.Event == "tick" })
	if !strings.Contains(tick.Data, "serverNow") {
		t.Fatalf("tick data=%q, want serverNow", tick.Data)
	}
}

func TestMinipro5ReconnectAfterReplayGapHelloResync(t *testing.T) {
	e := newMinipro5Env(t)
	roomID, _, hostToken, _, _ := e.createStartedRoom(t, "unlimited")
	e.moveOK(t, roomID, hostToken, "e2", "e4", intPtr(0))

	room, ok := e.mgr.Rooms().Get(roomID)
	if !ok {
		t.Fatal("room missing")
	}
	for i := 0; i < 300; i++ {
		e.mgr.Rooms().Broadcast(room, "gap-probe")
	}

	// Reconnect claiming lastEventId=0: the retained replay starts
	// above seq 1 (detectable gap), but the hello snapshot always
	// carries the authoritative current state.
	c := e.connectSSE(t, "/api/rooms/"+roomID+"/stream?clientId="+hostToken+"&lastEventId=0")
	firstID := uint64(0)
	hello := c.waitFrame(t, "hello after gap", func(f sseFrame) bool {
		if f.ID > 0 && firstID == 0 {
			firstID = f.ID
		}
		return f.Event == "hello"
	})
	if firstID <= 1 {
		t.Fatalf("first replayed id=%d, want >1 (gap detectable by client)", firstID)
	}
	st := frameState(t, hello)
	if st.MoveCount != 1 || len(st.Game.Moves) != 1 || st.Game.Moves[0] != "e4" {
		t.Fatalf("hello after gap moves=%v, want authoritative [e4]", st.Game.Moves)
	}
}

// --- §5 flood rate limit --------------------------------------------------------

func TestMinipro5RateLimitFloodRejectedServerAlive(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	ratelimited := false
	for i := 0; i < 800 && !ratelimited; i++ {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/config", nil))
		if rec.Code == http.StatusTooManyRequests {
			var apiErr APIError
			if err := json.Unmarshal(rec.Body.Bytes(), &apiErr); err != nil || !strings.Contains(apiErr.Error, "rate limit") {
				t.Fatalf("429 body=%q, want well-formed rate limit error", rec.Body.String())
			}
			ratelimited = true
		}
	}
	if !ratelimited {
		t.Fatal("800 rapid requests never hit the rate limiter")
	}
	// The limiter shed load; the manager itself is unaffected.
	room, _ := mgr.Rooms().Create(Settings{TimeControl: "unlimited"}, 1)
	if _, err := mgr.Rooms().Snapshot(room.ID, ""); err != nil {
		t.Fatalf("manager damaged after flood: %v", err)
	}
}
