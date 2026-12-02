package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestFinishFreezesBothClocks(t *testing.T) {
	g := newGame("freeze", Settings{TimeControl: "bullet1", Side: "white"})
	g.mu.Lock()
	g.finish(chess.Win(chess.White, "resignation"))
	beforeWhite := g.clock.Remaining[0]
	beforeBlack := g.clock.Remaining[1]
	g.mu.Unlock()

	time.Sleep(40 * time.Millisecond)
	g.mu.Lock()
	st := g.stateLocked()
	running := g.clock.Running
	g.mu.Unlock()
	if running {
		t.Fatal("clocks still running after finish")
	}
	if st.Clocks.Running {
		t.Fatal("clock state still reports running")
	}
	if st.Clocks.White != beforeWhite.Milliseconds() || st.Clocks.Black != beforeBlack.Milliseconds() {
		t.Fatalf("clocks changed after finish: %+v", st.Clocks)
	}
}

func TestAbortFreezesClocksAndStopsEngine(t *testing.T) {
	g := newGame("abort", Settings{TimeControl: "bullet1", Side: "white"})
	g.mu.Lock()
	gen := g.gen
	g.abort()
	g.mu.Unlock()
	g.mu.Lock()
	st := g.stateLocked()
	nowGen := g.gen
	running := g.clock.Running
	g.mu.Unlock()
	if running || st.Clocks.Running || st.ResultReason != "game aborted" || nowGen <= gen {
		t.Fatalf("abort did not stop clocks/engine: running=%v state=%+v gen %d->%d", running, st.Clocks, gen, nowGen)
	}
}

func TestAbortEndpoint(t *testing.T) {
	h := APIHandler(NewManager())
	created := postJSON(t, h, "/api/newgame", `{"timeControl":"bullet1","side":"white"}`)
	var resp GameResponse
	if err := json.Unmarshal(created.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	rec := postJSON(t, h, "/api/abort", `{"gameId":"`+resp.ID+`"}`)
	if rec.Code != 200 {
		t.Fatalf("abort status %d: %s", rec.Code, rec.Body.String())
	}
	state := httptestState(t, h, resp.ID)
	if state.Clocks.Running || state.ResultReason != "game aborted" {
		t.Fatalf("unexpected aborted state: %+v", state)
	}
}

func httptestState(t *testing.T, h http.Handler, id string) GameState {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/state?gameId="+id, nil)
	attachTestGameCredential(req, id)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var resp GameResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.State == nil {
		t.Fatalf("no state returned: %s", rec.Body.String())
	}
	return *resp.State
}

func TestRoomActionsFreezeClocks(t *testing.T) {
	m := newTestManager()
	room, hostID := m.Rooms().Create(Settings{TimeControl: "bullet1", Side: "white"}, chess.White)
	guest, _ := m.Rooms().Join(room.ID, "")
	if err := m.Rooms().Start(room.ID, hostID); err != nil {
		t.Fatal(err)
	}
	room.Game.mu.Lock()
	if !room.Game.clock.Running {
		t.Fatal("clocks should run after start")
	}
	room.Game.mu.Unlock()

	if err := m.Rooms().Action(room.ID, guest.ID, "resign"); err != nil {
		t.Fatal(err)
	}
	room.Game.mu.Lock()
	running := room.Game.clock.Running
	room.Game.mu.Unlock()
	if running {
		t.Fatal("resign did not freeze room clocks")
	}
}

func TestRoomAbortFreezesClocks(t *testing.T) {
	m := newTestManager()
	room, hostID := m.Rooms().Create(Settings{TimeControl: "bullet1", Side: "white"}, chess.White)
	_, _ = m.Rooms().Join(room.ID, "")
	_ = m.Rooms().Start(room.ID, hostID)
	if err := m.Rooms().Action(room.ID, hostID, "abort"); err != nil {
		t.Fatal(err)
	}
	room.Game.mu.Lock()
	st := room.Game.stateLocked()
	running := room.Game.clock.Running
	room.Game.mu.Unlock()
	if running || st.Clocks.Running || st.ResultReason != "game aborted" {
		t.Fatalf("room abort did not freeze clocks: %+v", st)
	}
}

// TestClockFischerIncrement verifies the standard increment is credited to the
// mover after a move, independent of how long they thought.
func TestClockFischerIncrement(t *testing.T) {
	g := newGame("fischer", Settings{TimeControl: "3+2", BaseSeconds: 180, IncrementSeconds: 2})
	g.clock = newClockWithDelay(180, 2, 0, "fischer")
	before := g.clock.Remaining[colorIndex(g.clock.Active)]
	g.clock.LastTick = time.Now().Add(-700 * time.Millisecond)
	g.switchClock()
	if got := g.clock.Remaining[0] - before; got < 1900*time.Millisecond || got > 2100*time.Millisecond {
		t.Fatalf("Fischer credit = %v, want about 2s", got)
	}
}

// TestClockBronsteinDelay caps the credit at the time actually spent, and at
// the configured delay — the defining difference from Fischer increment.
func TestClockBronsteinDelay(t *testing.T) {
	newBronstein := func(spent time.Duration) time.Duration {
		g := newGame("bronstein", Settings{TimeControl: "3+0", BaseSeconds: 180, IncrementSeconds: 0,
			DelaySeconds: 3, DelayType: "bronstein"})
		g.clock = newClockWithDelay(180, 0, 3, "bronstein")
		before := g.clock.Remaining[0]
		g.clock.LastTick = time.Now().Add(-spent)
		g.switchClock()
		return g.clock.Remaining[0] - before
	}
	short := newBronstein(500 * time.Millisecond)
	long := newBronstein(5 * time.Second)
	if short < 400*time.Millisecond || short > 600*time.Millisecond {
		t.Fatalf("Bronstein credit for 0.5s spent = %v, want ~0.5s", short)
	}
	if long < 2900*time.Millisecond || long > 3100*time.Millisecond {
		t.Fatalf("Bronstein credit for 5s spent = %v, want ~3s delay cap", long)
	}
}

func TestPremoveQueueAndCancel(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	room, hostID := mgr.Rooms().CreateWithVisibility(
		Settings{TimeControl: "3+0", BaseSeconds: 180, Side: "white"}, chess.White, false)
	guest, err := mgr.Rooms().Join(room.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := mgr.Rooms().Start(room.ID, hostID); err != nil {
		t.Fatal(err)
	}
	// A premove whose target is legal only after the opponent's reply.
	if err := mgr.Rooms().QueuePremove(room.ID, guest.ID, "", "e7", "e5", ""); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Rooms().Move(room.ID, hostID, "e2", "e4", ""); err != nil {
		t.Fatal(err)
	}
	g := room.Game
	g.mu.Lock()
	plys := len(g.history)
	last := chess.Move{}
	if plys > 0 {
		last = g.history[plys-1]
	}
	g.mu.Unlock()
	if plys != 2 || last.From != chess.ParseSquare("e7") || last.To != chess.ParseSquare("e5") {
		t.Fatalf("premove was not auto-played: plies=%d last=%v", plys, last)
	}

	// Cancelling before the turn removes the queued move.
	room2, host2 := mgr.Rooms().CreateWithVisibility(
		Settings{TimeControl: "3+0", BaseSeconds: 180, Side: "white"}, chess.White, false)
	guest2, _ := mgr.Rooms().Join(room2.ID, "")
	if err := mgr.Rooms().Start(room2.ID, host2); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Rooms().QueuePremove(room2.ID, guest2.ID, "", "e7", "e5", ""); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Rooms().CancelPremove(room2.ID, guest2.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Rooms().Move(room2.ID, host2, "e2", "e4", ""); err != nil {
		t.Fatal(err)
	}
	g2 := room2.Game
	g2.mu.Lock()
	plys2 := len(g2.history)
	g2.mu.Unlock()
	if plys2 != 1 {
		t.Fatalf("cancelled premove still played: plies=%d", plys2)
	}
}

func TestTakebackRequiresBothPlayers(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	room, hostID := mgr.Rooms().CreateWithVisibility(
		Settings{TimeControl: "3+0", BaseSeconds: 180, Side: "white"}, chess.White, false)
	guest, err := mgr.Rooms().Join(room.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := mgr.Rooms().Start(room.ID, hostID); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Rooms().Move(room.ID, hostID, "e2", "e4", ""); err != nil {
		t.Fatal(err)
	}
	applied, err := mgr.Rooms().RequestTakeback(room.ID, hostID, "")
	if err != nil || applied {
		t.Fatalf("single takeback applied: %v %v", applied, err)
	}
	g := room.Game
	g.mu.Lock()
	afterOne := len(g.history)
	g.mu.Unlock()
	if afterOne != 1 {
		t.Fatalf("single request changed history: %d", afterOne)
	}
	applied, err = mgr.Rooms().RequestTakeback(room.ID, guest.ID, "")
	if err != nil || !applied {
		t.Fatalf("mutual takeback not applied: %v %v", applied, err)
	}
	g.mu.Lock()
	afterBoth := len(g.history)
	active := g.clock.Active
	g.mu.Unlock()
	if afterBoth != 0 {
		t.Fatalf("mutual takeback left %d plies", afterBoth)
	}
	if active != chess.White {
		t.Fatalf("takeback did not restore the mover: %v", active)
	}
}

func TestGameplayControlEndpoints(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	created := decodeRoomResponse(t, postJSON(t, h, "/api/room/create", `{"side":"white","timeControl":"3+0","baseSeconds":180,"delaySeconds":2,"delayType":"bronstein"}`))
	joined := decodeRoomResponse(t, postJSON(t, h, "/api/room/join", `{"roomId":"`+created.RoomID+`"}`))
	started := postJSON(t, h, "/api/room/start", `{"roomId":"`+created.RoomID+`","clientId":"`+created.SeatToken+`"}`)
	if !strings.Contains(started.Body.String(), `"ok":true`) {
		t.Fatalf("start: %d %s", started.Code, started.Body.String())
	}
	pre := postJSON(t, h, "/api/room/premove",
		`{"roomId":"`+created.RoomID+`","clientId":"`+joined.ClientID+`","from":"e7","to":"e5"}`)
	if !strings.Contains(pre.Body.String(), `"ok":true`) {
		t.Fatalf("premove: %d %s", pre.Code, pre.Body.String())
	}
	cancel := postJSON(t, h, "/api/room/premove/cancel",
		`{"roomId":"`+created.RoomID+`","clientId":"`+joined.ClientID+`"}`)
	if !strings.Contains(cancel.Body.String(), `"ok":true`) {
		t.Fatalf("premove cancel: %d %s", cancel.Code, cancel.Body.String())
	}
	takeback := postJSON(t, h, "/api/room/takeback",
		`{"roomId":"`+created.RoomID+`","clientId":"`+created.ClientID+`"}`)
	if !strings.Contains(takeback.Body.String(), `"ok":true`) {
		t.Fatalf("takeback: %d %s", takeback.Code, takeback.Body.String())
	}
	claim := postJSON(t, h, "/api/claim", `{"gameId":"missing","reason":"threefold repetition"}`)
	if claim.Code != http.StatusNotFound {
		t.Fatalf("claim endpoint status = %d, want 404 for missing game", claim.Code)
	}
}

func TestClaimControlsUseClaimEndpoint(t *testing.T) {
	data, err := os.ReadFile("../../web/shared.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(data)
	if !strings.Contains(src, "api('/api/claim'") || !strings.Contains(src, "claimDraw: claimDraw") {
		t.Fatal("claim controls are not wired to the V21-16 claim endpoint")
	}
}
