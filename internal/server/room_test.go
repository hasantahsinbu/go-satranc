package server

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/realtime"
)

func newTestManager() *Manager { return NewManagerWithConfig("internal", "") }

func TestRoomCreateJoinAndStart(t *testing.T) {
	m := newTestManager()
	room, hostID := m.Rooms().Create(Settings{TimeControl: "blitz3", Side: "white", Difficulty: "medium"}, chess.White)
	if len(room.ID) != 6 {
		t.Fatalf("bad room id %q", room.ID)
	}
	hs, _ := m.Rooms().Snapshot(room.ID, hostID)
	if hs.Status != "waiting" || hs.YourSeat != "host" || hs.YourColor != "w" || hs.GuestJoined {
		t.Fatalf("unexpected host snapshot %+v", hs)
	}

	guest, err := m.Rooms().Join(room.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	gs, _ := m.Rooms().Snapshot(room.ID, guest.ID)
	if gs.YourSeat != "guest" || gs.YourColor != "b" || !gs.GuestJoined {
		t.Fatalf("unexpected guest snapshot %+v", gs)
	}
	if err := m.Rooms().Start(room.ID, guest.ID); err == nil {
		t.Fatal("guest should not be able to start the match")
	}
	if err := m.Rooms().Start(room.ID, hostID); err != nil {
		t.Fatal(err)
	}
	hs, _ = m.Rooms().Snapshot(room.ID, hostID)
	if hs.Status != "playing" || !hs.MatchStarted {
		t.Fatalf("match did not start: %+v", hs)
	}
	if hs.Game.Clocks.Active != "w" || hs.Game.Clocks.Unlimited {
		t.Fatalf("clocks not configured for blitz: %+v", hs.Game.Clocks)
	}
}

func TestRoomMoveValidationAndTurnLocking(t *testing.T) {
	m := newTestManager()
	room, hostID := m.Rooms().Create(Settings{TimeControl: "unlimited", Side: "white"}, chess.White)
	guest, _ := m.Rooms().Join(room.ID, "")
	if err := m.Rooms().Start(room.ID, hostID); err != nil {
		t.Fatal(err)
	}
	if err := m.Rooms().Move(room.ID, guest.ID, "e7", "e5", ""); err == nil {
		t.Fatal("guest moved out of turn")
	}
	if err := m.Rooms().Move(room.ID, hostID, "e2", "e5", ""); err == nil {
		t.Fatal("illegal move accepted")
	}
	if err := m.Rooms().Move(room.ID, "stranger", "e2", "e4", ""); err == nil {
		t.Fatal("unseated player moved")
	}
	if err := m.Rooms().Move(room.ID, hostID, "e2", "e4", ""); err != nil {
		t.Fatal(err)
	}
	if err := m.Rooms().Move(room.ID, hostID, "d2", "d4", ""); err == nil {
		t.Fatal("same player moved twice")
	}
	if err := m.Rooms().Move(room.ID, guest.ID, "e7", "e5", ""); err != nil {
		t.Fatal(err)
	}
	gs, _ := m.Rooms().Snapshot(room.ID, guest.ID)
	if len(gs.Game.Moves) != 2 || gs.Game.Turn != "w" {
		t.Fatalf("unexpected move history %+v", gs.Game)
	}
	if len(gs.Game.LegalMoves) != 0 {
		t.Fatal("guest should not receive legal moves on white's turn")
	}
	hs, _ := m.Rooms().Snapshot(room.ID, hostID)
	if len(hs.Game.LegalMoves) == 0 {
		t.Fatal("host should receive legal moves on white's turn")
	}
}

func TestRoomDrawResignAndRematch(t *testing.T) {
	m := newTestManager()
	room, hostID := m.Rooms().Create(Settings{TimeControl: "unlimited", Side: "white"}, chess.White)
	guest, _ := m.Rooms().Join(room.ID, "")
	_ = m.Rooms().Start(room.ID, hostID)

	if err := m.Rooms().Action(room.ID, hostID, "acceptDraw"); err == nil {
		t.Fatal("accepted non-existent draw offer")
	}
	if err := m.Rooms().Action(room.ID, guest.ID, "offerDraw"); err != nil {
		t.Fatal(err)
	}
	st, _ := m.Rooms().Snapshot(room.ID, hostID)
	if st.DrawOfferedBy != "b" {
		t.Fatalf("draw offer missing: %+v", st)
	}
	if err := m.Rooms().Action(room.ID, hostID, "acceptDraw"); err != nil {
		t.Fatal(err)
	}
	st, _ = m.Rooms().Snapshot(room.ID, hostID)
	if st.Status != "finished" || st.Game.ResultReason != "draw agreed" {
		t.Fatalf("unexpected draw result %+v", st)
	}
	if err := m.Rooms().Action(room.ID, hostID, "rematch"); err != nil {
		t.Fatal(err)
	}
	st, _ = m.Rooms().Snapshot(room.ID, hostID)
	if st.Status != "playing" || len(st.Game.Moves) != 0 {
		t.Fatalf("rematch failed %+v", st)
	}
	if err := m.Rooms().Action(room.ID, guest.ID, "resign"); err != nil {
		t.Fatal(err)
	}
	st, _ = m.Rooms().Snapshot(room.ID, hostID)
	if st.Game.Status != "white_won" || st.Game.ResultReason != "resignation" {
		t.Fatalf("unexpected resignation result %+v", st.Game)
	}
}

func TestRoomPresenceDisconnectRejoin(t *testing.T) {
	m := newTestManager()
	room, hostID := m.Rooms().Create(Settings{TimeControl: "unlimited", Side: "white"}, chess.White)
	guest, _ := m.Rooms().Join(room.ID, "")
	e1, cancel := m.Transport().Subscribe(room.ID)
	defer cancel()
	room.Guest.LastSeen = time.Now().Add(-time.Minute)
	m.Rooms().SweepStale(20 * time.Second)
	select {
	case ev := <-e1:
		if ev.Type != "state" {
			t.Fatalf("unexpected event %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("disconnect event not broadcast")
	}
	hs, _ := m.Rooms().Snapshot(room.ID, hostID)
	if hs.GuestConnected {
		t.Fatal("guest still marked connected")
	}
	m.Rooms().Ping(room.ID, guest.ID)
	hs, _ = m.Rooms().Snapshot(room.ID, hostID)
	if !hs.GuestConnected {
		t.Fatal("guest did not reconnect")
	}
	select {
	case ev := <-e1:
		if ev.Type != "state" {
			t.Fatalf("unexpected event %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("rejoin event not broadcast")
	}
}

func TestRoomManagerIsolation(t *testing.T) {
	m := newTestManager()
	r1, h1 := m.Rooms().Create(Settings{TimeControl: "unlimited", Side: "white"}, chess.White)
	r2, h2 := m.Rooms().Create(Settings{TimeControl: "unlimited", Side: "black"}, chess.Black)
	if r1.ID == r2.ID {
		t.Fatal("duplicate room id")
	}
	if err := m.Rooms().Move(r1.ID, h1, "e2", "e4", ""); err == nil {
		t.Fatal("move allowed before start")
	}
	s2, _ := m.Rooms().Snapshot(r2.ID, h2)
	if s2.YourColor != "b" || s2.Status != "waiting" {
		t.Fatalf("room 2 state wrong %+v", s2)
	}
}

func TestManagerConfigDefault(t *testing.T) {
	m := NewManagerWithConfig("internal", "")
	if m.Mode() != realtime.ModeInternal || m.AblyKeyConfigured() {
		t.Fatalf("unexpected manager config %s %v", m.Mode(), m.AblyKeyConfigured())
	}
	m2 := NewManagerWithConfig("ably", "app.key:secret")
	if m2.Mode() != realtime.ModeAbly || !m2.AblyKeyConfigured() {
		t.Fatal("ably config not applied")
	}
}
