package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
