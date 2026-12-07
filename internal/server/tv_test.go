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

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

func tvTestManager(t *testing.T) *Manager {
	t.Helper()
	st, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	mgr := NewManagerWithConfig("internal", "")
	mgr.SetStore(st)
	return mgr
}

func startTVRoom(t *testing.T, mgr *Manager, whiteID, blackID string, public bool) *Room {
	t.Helper()
	room, _ := mgr.Rooms().CreateWithVisibility(Settings{
		Variant: "standard", BaseSeconds: 180, IncrementSeconds: 0, TimeControl: "3+0",
	}, chess.White, public)
	guest, err := mgr.Rooms().Join(room.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	room.mu.Lock()
	room.Host.Identity = whiteID
	guest.Identity = blackID
	hostToken := room.Host.Token
	room.mu.Unlock()
	if err := mgr.Rooms().Start(room.ID, hostToken); err != nil {
		t.Fatalf("start tv room: %v", err)
	}
	return room
}

func setRating(t *testing.T, mgr *Manager, user, variant string, value float64) {
	t.Helper()
	if err := mgr.Store().PutRating(storage.Rating{
		UserID: user, Variant: variant, Rating: value, Deviation: 50, Volatility: 0.06,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestTVSelectionAndSnapshotPrivacy(t *testing.T) {
	mgr := tvTestManager(t)
	low := startTVRoom(t, mgr, "low1", "low2", true)
	high := startTVRoom(t, mgr, "high1", "high2", true)
	setRating(t, mgr, "high1", "standard", 2200)
	setRating(t, mgr, "high2", "standard", 2200)
	// Private, unstarted and unseated rooms must never win selection.
	private := startTVRoom(t, mgr, "private1", "private2", false)
	setRating(t, mgr, "private1", "standard", 2500)
	unstarted, _ := mgr.Rooms().CreateWithVisibility(Settings{BaseSeconds: 180}, chess.White, true)
	unstarted.mu.Lock()
	unstarted.Host.Identity = "u1"
	unstarted.mu.Unlock()
	unseated, _ := mgr.Rooms().CreateWithVisibility(Settings{BaseSeconds: 180}, chess.White, true)
	unseated.mu.Lock()
	unseated.Started = true
	unseated.Host.Identity = "u2"
	unseated.mu.Unlock()

	snap := mgr.TV().Snapshot()
	if snap == nil || snap.RoomID != high.ID {
		t.Fatalf("featured = %+v, want high room %s", snap, high.ID)
	}
	if snap.RoomID == private.ID || snap.RoomID == unstarted.ID || snap.RoomID == unseated.ID {
		t.Fatalf("ineligible room selected: %s", snap.RoomID)
	}
	if snap.White.Rating != 2200 || snap.Black.Rating != 2200 {
		t.Fatalf("ratings not projected: %+v %+v", snap.White, snap.Black)
	}
	if snap.TimeControl != "3+0" || snap.Turn != "w" || snap.Status != "playing" {
		t.Fatalf("snapshot metadata = %+v", snap)
	}
	if len(snap.Board) != 64 || snap.FEN == "" || len(snap.Moves) != 0 || snap.SpectatorCount != 0 {
		t.Fatalf("incomplete snapshot = %+v", snap)
	}
	body, _ := json.Marshal(snap)
	for _, forbidden := range []string{"seatToken", "legalMoves", "playerColor", "ownerId", "shareToken", "spectatorId"} {
		if strings.Contains(string(body), forbidden) {
			t.Fatalf("TV snapshot leaked %q: %s", forbidden, body)
		}
	}

	// Finishing the featured game switches to the next eligible room.
	high.Game.mu.Lock()
	high.Game.result = chess.Win(chess.White, "resignation")
	high.Game.mu.Unlock()
	next := mgr.TV().Snapshot()
	if next == nil || next.RoomID != low.ID {
		t.Fatalf("after finish featured = %+v, want %s", next, low.ID)
	}
}

func TestTVTwoSubscribersAndReactions(t *testing.T) {
	mgr := tvTestManager(t)
	room := startTVRoom(t, mgr, "w", "b", true)
	mgr.TV().Snapshot()

	first, cancelFirst := mgr.TV().Subscribe()
	second, cancelSecond := mgr.TV().Subscribe()
	defer cancelSecond()
	reaction, retry, err := mgr.TV().React(room.ID, "🔥", "client-a")
	if err != nil || retry != 0 {
		t.Fatalf("react: %v retry=%v", err, retry)
	}
	assertReaction := func(name string, ch <-chan TVEvent) {
		t.Helper()
		select {
		case ev := <-ch:
			if ev.Type != "tv_reaction" {
				t.Fatalf("%s first event type = %s", name, ev.Type)
			}
			got, ok := ev.Payload.(TVReaction)
			if !ok || got.ID != reaction.ID || got.RoomID != room.ID || got.Emoji != "🔥" {
				t.Fatalf("%s reaction payload = %+v", name, ev.Payload)
			}
		case <-time.After(time.Second):
			t.Fatalf("%s did not receive reaction", name)
		}
	}
	assertReaction("first", first)
	assertReaction("second", second)

	// Cancellation is idempotent and removes the subscriber.
	cancelFirst()
	cancelFirst()
	mgr.TV().mu.RLock()
	_, still := mgr.TV().subscribers[1]
	mgr.TV().mu.RUnlock()
	if still {
		t.Fatal("cancelled subscriber still registered")
	}

	// Reactions are allowlisted, scoped to the current featured room and
	// rate-limited per client.
	if _, _, err := mgr.TV().React(room.ID, "💣", "client-b"); err == nil {
		t.Fatal("non-allowlisted emoji accepted")
	}
	if _, _, err := mgr.TV().React("not-featured", "🔥", "client-b"); err == nil {
		t.Fatal("stale room reaction accepted")
	}
	key := "rate-key"
	for i := 0; i < tvReactionLimit; i++ {
		if _, _, err := mgr.TV().React(room.ID, "👏", key); err != nil {
			t.Fatalf("reaction %d: %v", i, err)
		}
	}
	if _, retry, err := mgr.TV().React(room.ID, "👏", key); err == nil || retry <= 0 {
		t.Fatalf("rate limit not enforced: err=%v retry=%v", err, retry)
	}
}

func TestTVSSEFramesAndReactionIsolation(t *testing.T) {
	mgr := tvTestManager(t)
	room := startTVRoom(t, mgr, "w", "b", true)
	mgr.TV().Snapshot()

	roomEvents, cancelRoom := mgr.Transport().Subscribe(room.ID)
	defer cancelRoom()

	srv := httptest.NewServer(APIHandler(mgr))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/tv/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("SSE response = %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	lines := make(chan string, 128)
	go func() {
		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
		close(lines)
	}()
	waitFor := func(prefix string) {
		t.Helper()
		deadline := time.After(3 * time.Second)
		for {
			select {
			case line, ok := <-lines:
				if !ok {
					t.Fatalf("stream closed before %q", prefix)
				}
				if strings.HasPrefix(line, prefix) {
					return
				}
			case <-deadline:
				t.Fatalf("timed out waiting for %q", prefix)
			}
		}
	}
	waitFor(": connected")
	waitFor("event: tv_featured")

	body := `{"roomId":"` + room.ID + `","emoji":"😱"}`
	postReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/api/tv/reaction", strings.NewReader(body))
	postReq.Header.Set("Content-Type", "application/json")
	postResp, err := srv.Client().Do(postReq)
	if err != nil {
		t.Fatal(err)
	}
	var reaction tvReactionResponse
	_ = json.NewDecoder(postResp.Body).Decode(&reaction)
	postResp.Body.Close()
	if postResp.StatusCode != http.StatusOK || !reaction.OK || reaction.ID == "" || reaction.X < 0 || reaction.X > 100 {
		t.Fatalf("reaction response = %d %+v", postResp.StatusCode, reaction)
	}
	waitFor("event: tv_reaction")
	waitFor("event: tv_tick")

	// The room transport must not receive any TV reaction.
	select {
	case ev := <-roomEvents:
		if ev.Type == "tv_reaction" || ev.Type == "tv_tick" || ev.Type == "tv_featured" {
			t.Fatalf("TV event leaked into room transport: %s", ev.Type)
		}
	case <-time.After(150 * time.Millisecond):
	}

	// Player state is untouched by reactions.
	room.Game.mu.Lock()
	moves := len(room.Game.san)
	fen := room.Game.pos.FEN()
	room.Game.mu.Unlock()
	if moves != 0 || fen != testStartFEN() {
		t.Fatalf("reaction mutated game: moves=%d fen=%s", moves, fen)
	}

	// Oversized bodies and stale rooms are rejected without panic.
	oversized := `{"roomId":"` + room.ID + `","emoji":"🔥","pad":"` + strings.Repeat("x", MaxRequestBodySize+64) + `"}`
	badReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/tv/reaction", strings.NewReader(oversized))
	badResp, err := srv.Client().Do(badReq)
	if err != nil {
		t.Fatal(err)
	}
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("oversized reaction status = %d", badResp.StatusCode)
	}
	stale := postJSON(t, APIHandler(mgr), "/api/tv/reaction", `{"roomId":"stale","emoji":"🔥"}`)
	if stale.Code != http.StatusConflict {
		t.Fatalf("stale reaction status = %d: %s", stale.Code, stale.Body.String())
	}
}

func TestTVCloseDetachesSubscribersSafely(t *testing.T) {
	mgr := tvTestManager(t)
	room := startTVRoom(t, mgr, "w", "b", true)
	mgr.TV().Snapshot()
	events, cancel := mgr.TV().Subscribe()
	cancel()
	mgr.TV().Close()
	select {
	case _, ok := <-events:
		if ok {
			t.Fatal("closed subscriber received an event")
		}
	default:
	}
	if _, _, err := mgr.TV().React(room.ID, "🔥", "after-close"); err == nil {
		t.Fatal("reaction accepted after close")
	}
	mgr.TV().Close()
}
