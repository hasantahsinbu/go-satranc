//go:build e2e

package server

// MINIPRO-10: end-to-end user flow over real HTTP (build tag `e2e`).
//
//   register/login (two cookiejar clients) → 3+2 matchmaking pairing →
//   room create/join/start → Scholar's mate over HTTP moves with SSE
//   notifications to both seats → ratings applied exactly once →
//   archived game record + PGN export that re-parses to the same FEN.
//
// There is no WebSocket in this codebase (MINIPRO-5): the realtime hop
// is HTTP POST moves + SSE state frames, which is what gets exercised.
// Timeout and draw-agreement variants end the same flow differently.
//
// Run: go test -tags=e2e ./internal/server/ -run TestMinipro10E2E -count=1 -v

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

type minipro10User struct {
	name      string
	username  string
	client    *http.Client
	userID    string
	token     string
	seatID    string // public seat id returned at create/join
	seatToken string // credential used as clientId for moves/actions
}

type minipro10Env struct {
	mgr   *Manager
	store *storage.FileStore
	srv   *httptest.Server
}

func newMinipro10Env(t *testing.T) *minipro10Env {
	t.Helper()
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mgr := NewManagerWithConfig("internal", "")
	mgr.SetStore(store)
	srv := httptest.NewServer(APIHandler(mgr))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { _ = store.Close() })
	return &minipro10Env{mgr: mgr, store: store, srv: srv}
}

// jarToken extracts the session cookie the server set for u.
func (e *minipro10Env) jarToken(t *testing.T, u *minipro10User) string {
	t.Helper()
	base, err := url.Parse(e.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range u.client.Jar.Cookies(base) {
		if c.Name == sessionCookieName && c.Value != "" {
			return c.Value
		}
	}
	return ""
}

// registerAndLogin fills token/userID via register-decoded responses.
func (e *minipro10Env) register(t *testing.T, username string) *minipro10User {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	u := &minipro10User{name: username, username: username, client: &http.Client{Jar: jar}}
	var auth AuthResponse
	resp, err := u.client.Post(e.srv.URL+"/api/auth/register", "application/json",
		strings.NewReader(fmt.Sprintf(`{"username":%q,"password":"password123"}`, username)))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || json.Unmarshal(data, &auth) != nil || auth.User == nil {
		t.Fatalf("register %s = %d %s", username, resp.StatusCode, data)
	}
	u.userID = auth.User.ID
	// The session token is never returned in JSON (MINIPRO-8): it lives
	// in the HttpOnly cookie, which the jar captured.
	u.token = e.jarToken(t, u)
	if u.token == "" {
		t.Fatal("register did not set a session cookie")
	}

	// Explicit login must also work and re-issue a usable token.
	var login AuthResponse
	resp2, err := u.client.Post(e.srv.URL+"/api/auth/login", "application/json",
		strings.NewReader(fmt.Sprintf(`{"username":%q,"password":"password123"}`, username)))
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	data2, _ := io.ReadAll(resp2.Body)
	if resp2.StatusCode != http.StatusOK || json.Unmarshal(data2, &login) != nil || login.User == nil || login.User.ID != u.userID {
		t.Fatalf("login %s = %d %s", username, resp2.StatusCode, data2)
	}
	u.token = e.jarToken(t, u)
	return u
}

func (e *minipro10Env) ratingsMe(t *testing.T, u *minipro10User) []RatingDTO {
	t.Helper()
	var out RatingsResponse
	resp, err := u.client.Post(e.srv.URL+"/api/ratings/me", "application/json",
		strings.NewReader(fmt.Sprintf(`{"token":%q}`, u.token)))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if err := json.Unmarshal(data, &out); err != nil || !out.OK {
		t.Fatalf("ratings/me %s = %d %s", u.username, resp.StatusCode, data)
	}
	return out.Ratings
}

func standardRating(t *testing.T, ratings []RatingDTO) RatingDTO {
	t.Helper()
	for _, r := range ratings {
		if r.Variant == string(chess.VariantStandard) {
			return r
		}
	}
	t.Fatalf("no standard rating in %+v", ratings)
	return RatingDTO{}
}

func (e *minipro10Env) roomState(t *testing.T, u *minipro10User, roomID string) *RoomState {
	t.Helper()
	q := url.Values{"roomId": {roomID}, "clientId": {u.seatToken}}.Encode()
	resp, err := u.client.Get(e.srv.URL + "/api/room/state?" + q)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	var rr RoomResponse
	if err := json.Unmarshal(data, &rr); err != nil || !rr.OK || rr.State == nil {
		t.Fatalf("room state = %d %s", resp.StatusCode, data)
	}
	return rr.State
}

// pairViaMatchmaking joins both users to the 3+2 queue and polls until
// both deliveries arrive (bounded; pairing is immediate once both are
// queued, but poll is the protocol's delivery mechanism).
func (e *minipro10Env) pairViaMatchmaking(t *testing.T, a, b *minipro10User) {
	t.Helper()
	for _, u := range []*minipro10User{a, b} {
		body := fmt.Sprintf(`{"clientId":%q,"token":%q,"variant":"standard","timeControl":"3+2"}`, u.userID, u.token)
		var out MatchmakingResponse
		resp, err := u.client.Post(e.srv.URL+"/api/matchmaking/join", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || json.Unmarshal(data, &out) != nil || !out.OK || !out.Queued {
			t.Fatalf("matchmaking join %s = %d %s", u.username, resp.StatusCode, data)
		}
	}
	delivered := map[string]*MatchDetails{}
	for attempts := 0; attempts < 50 && len(delivered) < 2; attempts++ {
		for _, u := range []*minipro10User{a, b} {
			if delivered[u.userID] != nil {
				continue
			}
			body := fmt.Sprintf(`{"clientId":%q,"token":%q}`, u.userID, u.token)
			var out MatchmakingResponse
			resp, err := u.client.Post(e.srv.URL+"/api/matchmaking/poll", "application/json", strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			data, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err := json.Unmarshal(data, &out); err == nil && out.Match != nil {
				delivered[u.userID] = out.Match
			}
		}
		if len(delivered) < 2 {
			time.Sleep(20 * time.Millisecond) // bounded poll cadence, not a timing assertion
		}
	}
	if len(delivered) < 2 {
		t.Fatalf("matchmaking delivery incomplete: %v", delivered)
	}
	if delivered[a.userID].OpponentID != b.userID || delivered[b.userID].OpponentID != a.userID {
		t.Fatalf("pairing crossed wrong: a->%s b->%s", delivered[a.userID].OpponentID, delivered[b.userID].OpponentID)
	}
	for _, m := range delivered {
		if m.Variant != "standard" || m.TimeControl != "3+2" {
			t.Fatalf("match pool wrong: %+v", m)
		}
	}
	if e.mgr.MatchQueue().Len() != 0 {
		t.Fatal("queue not drained after pairing")
	}
}

// startRoom creates a 3+2 room, seats host/guest (bound to the logged-in
// identities via cookies) and starts it.
func (e *minipro10Env) startRoom(t *testing.T, host, guest *minipro10User) string {
	t.Helper()
	var created RoomResponse
	resp, err := host.client.Post(e.srv.URL+"/api/room/create", "application/json",
		strings.NewReader(`{"timeControl":"3+2","isPublic":true}`))
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || json.Unmarshal(data, &created) != nil || !created.OK {
		t.Fatalf("room create = %d %s", resp.StatusCode, data)
	}
	host.seatID, host.seatToken = created.ClientID, created.SeatToken
	roomID := created.RoomID

	var joined RoomResponse
	resp, err = guest.client.Post(e.srv.URL+"/api/room/join", "application/json",
		strings.NewReader(fmt.Sprintf(`{"roomId":%q}`, roomID)))
	if err != nil {
		t.Fatal(err)
	}
	data, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || json.Unmarshal(data, &joined) != nil || !joined.OK {
		t.Fatalf("room join = %d %s", resp.StatusCode, data)
	}
	guest.seatID, guest.seatToken = joined.ClientID, joined.SeatToken

	body := fmt.Sprintf(`{"roomId":%q,"clientId":%q}`, roomID, host.seatToken)
	var started RoomResponse
	resp, err = host.client.Post(e.srv.URL+"/api/room/start", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	data, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || json.Unmarshal(data, &started) != nil || !started.OK {
		t.Fatalf("room start = %d %s", resp.StatusCode, data)
	}
	return roomID
}

func (e *minipro10Env) move(t *testing.T, u *minipro10User, roomID, from, to string, ply int) {
	t.Helper()
	body := fmt.Sprintf(`{"roomId":%q,"clientId":%q,"from":%q,"to":%q,"promo":"","ply":%d}`,
		roomID, u.seatToken, from, to, ply)
	var rr RoomResponse
	resp, err := u.client.Post(e.srv.URL+"/api/room/move", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || json.Unmarshal(data, &rr) != nil || !rr.OK {
		t.Fatalf("move %s%s ply=%d = %d %s", from, to, ply, resp.StatusCode, data)
	}
}

func (e *minipro10Env) action(t *testing.T, u *minipro10User, roomID, action string) {
	t.Helper()
	body := fmt.Sprintf(`{"roomId":%q,"clientId":%q,"action":%q}`, roomID, u.seatToken, action)
	var rr RoomResponse
	resp, err := u.client.Post(e.srv.URL+"/api/room/action", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || json.Unmarshal(data, &rr) != nil || !rr.OK {
		t.Fatalf("action %s = %d %s", action, resp.StatusCode, data)
	}
}

// sseCollector gathers raw SSE bodies per user until a predicate hits.
type minipro10SSE struct {
	mu     sync.Mutex
	frames []string
	cancel context.CancelFunc
}

func (e *minipro10Env) connectSSE(t *testing.T, u *minipro10User, roomID string) *minipro10SSE {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	q := url.Values{"roomId": {roomID}, "clientId": {u.seatToken}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, e.srv.URL+"/api/room/events?"+q, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := u.client.Do(req)
	if err != nil {
		t.Fatalf("SSE connect %s: %v", u.username, err)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		cancel()
		t.Fatalf("SSE %s = %d %s", u.username, resp.StatusCode, body)
	}
	c := &minipro10SSE{cancel: cancel}
	go func() {
		defer resp.Body.Close()
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 64<<10), 8<<20)
		var cur strings.Builder
		for sc.Scan() {
			line := sc.Text()
			if line == "" {
				if cur.Len() > 0 {
					c.mu.Lock()
					c.frames = append(c.frames, cur.String())
					c.mu.Unlock()
					cur.Reset()
				}
				continue
			}
			cur.WriteString(line)
			cur.WriteByte('\n')
		}
	}()
	t.Cleanup(cancel)
	// Let the hello frame land before the game starts moving.
	c.waitFor(t, "hello", func(f string) bool { return strings.Contains(f, "event: hello") })
	return c
}

func (c *minipro10SSE) waitFor(t *testing.T, what string, pred func(string) bool) string {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		c.mu.Lock()
		for _, f := range c.frames {
			if pred(f) {
				c.mu.Unlock()
				return f
			}
		}
		c.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	t.Fatalf("SSE timeout waiting for %s; frames=%q", what, c.frames)
	return ""
}

func (e *minipro10Env) ratingHistoryCount(t *testing.T, roomID string) int {
	t.Helper()
	events, err := e.store.GameEvents(roomID)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, ev := range events {
		if ev.Type == "rating.history" {
			n++
		}
	}
	return n
}

func TestMinipro10E2EFullUserFlowScholarsMate(t *testing.T) {
	env := newMinipro10Env(t)
	alice := env.register(t, "e2ealice")
	bob := env.register(t, "e2ebob")

	if before := standardRating(t, env.ratingsMe(t, alice)); before.Rating != 1500 {
		t.Fatalf("alice fresh rating = %d, want 1500", before.Rating)
	}

	env.pairViaMatchmaking(t, alice, bob)
	roomID := env.startRoom(t, alice, bob)

	aliceSSE := env.connectSSE(t, alice, roomID)
	bobSSE := env.connectSSE(t, bob, roomID)

	// Scholar's mate: 1.e4 e5 2.Bc4 Nc6 3.Qh5 Nf6 4.Qxf7# (alice=White).
	script := []struct {
		u        *minipro10User
		from, to string
	}{{alice, "e2", "e4"}, {bob, "e7", "e5"}, {alice, "f1", "c4"}, {bob, "b8", "c6"},
		{alice, "d1", "h5"}, {bob, "g8", "f6"}, {alice, "h5", "f7"}}
	for ply, mv := range script {
		env.move(t, mv.u, roomID, mv.from, mv.to, ply)
	}

	// Both seats are notified over SSE with the terminal state.
	for name, c := range map[string]*minipro10SSE{"alice": aliceSSE, "bob": bobSSE} {
		frame := c.waitFor(t, "checkmate state", func(f string) bool {
			return strings.Contains(f, `"resultReason":"checkmate"`)
		})
		if !strings.Contains(frame, `"status":"white_won"`) {
			t.Fatalf("%s terminal frame not white_won: %s", name, frame)
		}
	}

	for name, u := range map[string]*minipro10User{"alice": alice, "bob": bob} {
		st := env.roomState(t, u, roomID)
		if st.Status != "finished" || st.Game == nil || st.Game.Status != "white_won" || st.Game.ResultReason != "checkmate" {
			t.Fatalf("%s state = %+v game=%+v", name, st.Status, st.Game)
		}
		if len(st.Game.Moves) != 7 {
			t.Fatalf("%s moves = %v, want 7 SAN entries", name, st.Game.Moves)
		}
	}

	// Ratings: winner up, loser down, applied exactly once.
	aliceRating := standardRating(t, env.ratingsMe(t, alice))
	bobRating := standardRating(t, env.ratingsMe(t, bob))
	if !(aliceRating.Rating > 1500 && bobRating.Rating < 1500) {
		t.Fatalf("ratings after mate: alice=%d bob=%d, want alice>1500>bob", aliceRating.Rating, bobRating.Rating)
	}
	if n := env.ratingHistoryCount(t, roomID); n != 2 {
		t.Fatalf("rating.history events = %d, want exactly 2 (one per player, once)", n)
	}
	// Re-reading state must not re-apply anything.
	_ = env.roomState(t, alice, roomID)
	if n := env.ratingHistoryCount(t, roomID); n != 2 {
		t.Fatalf("rating.history after re-read = %d, want still 2", n)
	}

	// Archive: the finished game is in the store and its PGN replays
	// to the identical final FEN.
	rec, found, err := env.store.GetGame(roomID)
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		games, lerr := env.store.ListGames()
		if lerr != nil {
			t.Fatal(lerr)
		}
		t.Fatalf("room %s not archived; store has %d games", roomID, len(games))
	}
	if rec.PGN == "" {
		t.Fatal("archived record carries no PGN")
	}
	if rec.WhiteID != alice.userID || rec.BlackID != bob.userID {
		t.Fatalf("archived players = %s/%s, want %s/%s", rec.WhiteID, rec.BlackID, alice.userID, bob.userID)
	}
	room, ok := env.mgr.Rooms().Get(roomID)
	if !ok {
		t.Fatal("room vanished")
	}
	room.Game.mu.Lock()
	pgn := room.Game.pgnLocked()
	finalFEN := room.Game.pos.FEN()
	room.Game.mu.Unlock()
	if rec.PGN != pgn {
		t.Fatalf("archived PGN differs from live export:\narchived:\n%s\nlive:\n%s", rec.PGN, pgn)
	}

	parsed, err := chess.ParsePGN(pgn)
	if err != nil {
		t.Fatalf("exported PGN does not re-parse: %v\n%s", err, pgn)
	}
	if len(parsed.Moves) != 7 {
		t.Fatalf("re-parsed PGN moves = %d, want 7\n%s", len(parsed.Moves), pgn)
	}
	replayed := chess.NewGame()
	for i, mv := range parsed.Moves {
		chess.MakeMove(&replayed, mv)
		if i == 6 && replayed.FEN() != finalFEN {
			t.Fatalf("replay FEN mismatch:\n got %s\nwant %s", replayed.FEN(), finalFEN)
		}
	}
}

func TestMinipro10E2ETimeoutVariant(t *testing.T) {
	env := newMinipro10Env(t)
	alice := env.register(t, "e2etimea")
	bob := env.register(t, "e2etimeb")
	roomID := env.startRoom(t, alice, bob)

	// Deterministic clock: install the fake source on the room game,
	// play one white move, then let White's clock flag fall server-side
	// via TickClocks (the production 1s ticker path).
	room, ok := env.mgr.Rooms().Get(roomID)
	if !ok {
		t.Fatal("room missing")
	}
	fake := &fakeClockSource{t: minipro3BaseTime()}
	installMinipro3FakeClock(room.Game, fake)

	env.move(t, alice, roomID, "e2", "e4", 0)
	// Black (bob) never moves: advance past any 3+2 budget and tick.
	now := fake.Advance(10 * time.Minute)
	env.mgr.Rooms().TickClocks(now)

	for name, u := range map[string]*minipro10User{"alice": alice, "bob": bob} {
		st := env.roomState(t, u, roomID)
		if st.Game == nil || st.Game.Status != "white_won" || st.Game.ResultReason != "timeout" {
			t.Fatalf("%s timeout state: %+v", name, st.Game)
		}
	}
	if n := env.ratingHistoryCount(t, roomID); n != 2 {
		t.Fatalf("timeout rating.history = %d, want 2", n)
	}
	if r := standardRating(t, env.ratingsMe(t, bob)); r.Rating >= 1500 {
		t.Fatalf("flagged loser rating = %d, want < 1500", r.Rating)
	}
}

func TestMinipro10E2EDrawAgreementVariant(t *testing.T) {
	env := newMinipro10Env(t)
	alice := env.register(t, "e2edrawa")
	bob := env.register(t, "e2edrawb")
	roomID := env.startRoom(t, alice, bob)

	env.move(t, alice, roomID, "e2", "e4", 0)
	env.move(t, bob, roomID, "e7", "e5", 1)
	env.action(t, alice, roomID, "offerDraw")
	env.action(t, bob, roomID, "acceptDraw")

	for name, u := range map[string]*minipro10User{"alice": alice, "bob": bob} {
		st := env.roomState(t, u, roomID)
		if st.Game == nil || st.Game.Status != "draw" || st.Game.ResultReason != "draw agreed" {
			t.Fatalf("%s draw state: %+v", name, st.Game)
		}
	}
	// Equal players drawing: ratings stay ~1500 but both were rated
	// (deviation shrinks from the 350 provisional default).
	for name, u := range map[string]*minipro10User{"alice": alice, "bob": bob} {
		r := standardRating(t, env.ratingsMe(t, u))
		if r.Rating < 1490 || r.Rating > 1510 || r.Deviation >= 350 {
			t.Fatalf("%s after draw: %+v, want ~1500 with deviation < 350", name, r)
		}
	}
	if n := env.ratingHistoryCount(t, roomID); n != 2 {
		t.Fatalf("draw rating.history = %d, want 2", n)
	}
}
