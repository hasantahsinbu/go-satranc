package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
)

func TestGetStateDoesNotMutateGame(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	g, id := mgr.Create(Settings{TimeControl: "3+0", BaseSeconds: 180, Side: "white", Difficulty: "easy"})
	g.mu.Lock()
	activity, clock := g.LastActivityAt, g.clock
	g.mu.Unlock()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/state?gameId="+id, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("state status %d", rec.Code)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.LastActivityAt.Equal(activity) || g.clock != clock {
		t.Fatalf("GET /api/state mutated game: activity %v -> %v, clock %+v -> %+v", activity, g.LastActivityAt, clock, g.clock)
	}
}

func TestEvalCacheIsBounded(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	g, _ := mgr.Create(Settings{TimeControl: "unlimited", Difficulty: "easy"})
	g.mu.Lock()
	defer g.mu.Unlock()
	for i := 0; i < maxEvalCacheEntries+10; i++ {
		cacheEvaluation(g, uint64(i), ai.Evaluation{Centipawns: i})
	}
	if len(g.evalCache) > maxEvalCacheEntries {
		t.Fatalf("eval cache = %d entries, want <= %d", len(g.evalCache), maxEvalCacheEntries)
	}
}

func TestAbandonedEvalJobClearsPending(t *testing.T) {
	g := newGame("eval", Settings{TimeControl: "unlimited", Side: "white"})
	g.evalGen = 7
	g.evalPending = true
	called := false
	abandonJob(evalJob{game: g, gen: 7, cancel: func() { called = true }, ctx: context.Background()})
	g.mu.Lock()
	pending := g.evalPending
	g.mu.Unlock()
	if !called || pending {
		t.Fatalf("abandoned job did not cancel or clear pending: called=%v pending=%v", called, pending)
	}
}

func TestDisconnectedOpponentKeepsClockPaused(t *testing.T) {
	m := NewManagerWithConfig("internal", "")
	room, hostID := m.Rooms().Create(Settings{TimeControl: "bullet1", Side: "white"}, chess.White)
	_, _ = m.Rooms().Join(room.ID, "")
	if err := m.Rooms().Start(room.ID, hostID); err != nil {
		t.Fatal(err)
	}
	room.mu.Lock()
	room.Guest.Connected = false
	room.Game.mu.Lock()
	room.Game.pauseClock()
	room.Game.mu.Unlock()
	room.mu.Unlock()

	m.Rooms().Ping(room.ID, hostID) // only the host is present
	room.Game.mu.Lock()
	running := room.Game.clock.Running
	room.Game.mu.Unlock()
	if running {
		t.Fatal("clock restarted with opponent disconnected")
	}
}

func TestBroadcastToleratesMissingHost(t *testing.T) {
	m := NewManagerWithConfig("internal", "")
	m.Rooms().Broadcast(nil, "nil-room")
	room, _ := m.Rooms().Create(Settings{TimeControl: "unlimited", Side: "white"}, chess.White)
	room.mu.Lock()
	room.Host = nil
	room.mu.Unlock()
	m.Rooms().Broadcast(room, "no-host")
	if _, err := m.Rooms().Snapshot(room.ID, ""); err != nil {
		t.Fatalf("snapshot should tolerate nil host: %v", err)
	}
}

func TestRoomClockStaysPausedUntilBothSeatsConnected(t *testing.T) {
	m := NewManagerWithConfig("internal", "")
	room, hostID := m.Rooms().Create(Settings{TimeControl: "bullet1", Side: "white"}, chess.White)
	guest, _ := m.Rooms().Join(room.ID, "")
	_ = m.Rooms().Start(room.ID, hostID)
	room.mu.Lock()
	room.Guest.Connected = false
	room.Game.mu.Lock()
	room.Game.pauseClock()
	room.Game.mu.Unlock()
	room.mu.Unlock()
	_, _ = m.Rooms().Reclaim(room.ID, guest.Token)
	room.Game.mu.Lock()
	running := room.Game.clock.Running
	room.Game.mu.Unlock()
	if !running {
		t.Fatal("clock should resume once both seats are back")
	}
}

func TestDrawOfferInvalidatedByMove(t *testing.T) {
	m := NewManagerWithConfig("internal", "")
	room, hostID := m.Rooms().Create(Settings{TimeControl: "unlimited", Side: "white"}, chess.White)
	guest, _ := m.Rooms().Join(room.ID, "")
	_ = m.Rooms().Start(room.ID, hostID)
	if err := m.Rooms().Action(room.ID, guest.ID, "offerDraw"); err != nil {
		t.Fatal(err)
	}
	if err := m.Rooms().Move(room.ID, hostID, "e2", "e4", ""); err != nil {
		t.Fatal(err)
	}
	if err := m.Rooms().Action(room.ID, guest.ID, "acceptDraw"); err == nil {
		t.Fatal("draw offer from before a move was still accepted")
	}
}

func TestTickClocksBroadcastsTimeout(t *testing.T) {
	m := NewManagerWithConfig("internal", "")
	room, _ := m.Rooms().Create(Settings{TimeControl: "bullet1", Side: "white"}, chess.White)
	guest, _ := m.Rooms().Join(room.ID, "")
	_ = m.Rooms().Start(room.ID, room.Host.ID)
	events, cancel := m.Transport().Subscribe(room.ID)
	defer cancel()

	room.Game.mu.Lock()
	room.Game.clock.Remaining[0] = 5 * time.Millisecond
	room.Game.clock.LastTick = time.Now().Add(-time.Second)
	room.Game.mu.Unlock()
	_ = guest

	m.Rooms().TickClocks(time.Now())

	select {
	case ev := <-events:
		if ev.Type != "state" {
			t.Fatalf("unexpected event %s", ev.Type)
		}
		var payload struct {
			Note string `json:"note"`
		}
		if err := json.Unmarshal(ev.Data, &payload); err != nil {
			t.Fatal(err)
		}
		if payload.Note != "timeout" {
			t.Fatalf("expected timeout broadcast, got %q", payload.Note)
		}
	case <-time.After(time.Second):
		t.Fatal("timeout was not broadcast by TickClocks")
	}
}

func TestGameEvictionRemovesFinishedGames(t *testing.T) {
	m := NewManagerWithConfig("internal", "")
	g, id := m.Create(Settings{TimeControl: "unlimited", Side: "white"})
	g.mu.Lock()
	g.finish(chess.Draw("test"))
	g.LastActivityAt = time.Now().Add(-time.Hour)
	g.mu.Unlock()
	if removed := m.CleanupGames(time.Now(), 30*time.Minute); removed != 1 {
		t.Fatalf("expected one evicted game, got %d", removed)
	}
	if _, ok := m.Get(id); ok {
		t.Fatal("finished game was not evicted")
	}
}

func TestStaleClockDoesNotRewindLastTick(t *testing.T) {
	g := newGame("stale", Settings{TimeControl: "bullet1", Side: "white"})
	g.mu.Lock()
	g.clock.LastTick = time.Now()
	before := g.clock.Remaining[0]
	g.mu.Unlock()
	g.mu.Lock()
	g.syncClock(time.Now().Add(-time.Second))
	after := g.clock.Remaining[0]
	lastTick := g.clock.LastTick
	g.mu.Unlock()
	if after != before || lastTick.Before(time.Now().Add(-2*time.Second)) {
		t.Fatalf("stale sync rewound clock: %v -> %v, lastTick=%v", before, after, lastTick)
	}
}

func TestCustomTimeControlWithIncrement(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	rec := postJSON(t, h, "/api/new", `{"baseSeconds":180,"incrementSeconds":2,"side":"white"}`)
	var resp GameResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	g, ok := mgr.Get(resp.ID)
	if !ok {
		t.Fatal("game missing")
	}
	g.mu.Lock()
	base, inc := g.clock.Base, g.clock.Increments[0]
	g.mu.Unlock()
	if base != 180*time.Second || inc != 2*time.Second {
		t.Fatalf("wrong custom clock: base=%v inc=%v", base, inc)
	}
	// Preset aliases still work.
	rec = postJSON(t, h, "/api/new", `{"timeControl":"3+2","side":"white"}`)
	var preset GameResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &preset)
	g2, _ := mgr.Get(preset.ID)
	g2.mu.Lock()
	inc2 := g2.clock.Increments[0]
	g2.mu.Unlock()
	if inc2 != 2*time.Second {
		t.Fatalf("preset 3+2 did not map increment: %v", inc2)
	}
}

func TestIncrementCreditedOnMove(t *testing.T) {
	g := newGame("inc", Settings{TimeControl: "3+2", BaseSeconds: 180, IncrementSeconds: 2, Side: "white"})
	g.mu.Lock()
	g.clock.Remaining[0] = 100 * time.Second
	mv := g.findLegalMove(chess.ParseSquare("e2"), chess.ParseSquare("e4"), 0)
	if mv == nil {
		g.mu.Unlock()
		t.Fatal("legal move missing")
	}
	g.applyMove(*mv)
	remaining := g.clock.Remaining[0]
	g.mu.Unlock()
	if remaining < 101*time.Second {
		t.Fatalf("increment not credited: %v", remaining)
	}
}

func TestGameStateIncludesOpening(t *testing.T) {
	g := newGame("opening", Settings{TimeControl: "unlimited", Side: "white"})
	pos, err := chess.FromFEN("r1bqkbnr/pppp1ppp/2n5/4p3/4P3/5N2/PPPP1PPP/RNBQKB1R w KQkq - 2 3")
	if err != nil {
		t.Fatal(err)
	}
	g.pos = pos
	g.mu.Lock()
	st := g.stateLocked()
	g.mu.Unlock()
	if st.EcoCode == "" || st.OpeningName == "" {
		t.Fatalf("opening metadata missing from state: %+v", st)
	}
}

func TestVariantAliasCreatesDeclaredRules(t *testing.T) {
	for _, alias := range []string{"koth", "king-of-the-hill", "kingofthehill"} {
		p := positionFromSettings(Settings{Variant: alias})
		if !p.IsKOTH() || p.Variant != "koth" {
			t.Errorf("%q produced variant %q (KOTH=%v)", alias, p.Variant, p.IsKOTH())
		}
	}
	if p := positionFromSettings(Settings{Variant: "custom:10x8"}); p.Variant != "" {
		t.Fatalf("custom variant leaked into standard rules: %q", p.Variant)
	}
}
