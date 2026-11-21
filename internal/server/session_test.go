package server

import (
	"encoding/json"
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestSeatTokensAndReclaim(t *testing.T) {
	m := NewManagerWithConfig("internal", "")
	room, hostID := m.Rooms().Create(Settings{TimeControl: "unlimited", Side: "white"}, chess.White)
	if room.Host.Token == "" || hostID == "" {
		t.Fatal("host did not receive a seat token")
	}
	guest, err := m.Rooms().Join(room.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if guest.Token == "" || guest.Token == room.Host.Token {
		t.Fatal("guest seat token missing or duplicated")
	}

	reclaimed, err := m.Rooms().Reclaim(room.ID, guest.Token)
	if err != nil {
		t.Fatal(err)
	}
	if reclaimed.ID != guest.ID || reclaimed.Color != chess.Black {
		t.Fatalf("reclaim restored wrong seat: %+v", reclaimed)
	}
	st, err := m.Rooms().Snapshot(room.ID, guest.Token)
	if err != nil {
		t.Fatal(err)
	}
	if st.YourSeat != "guest" || st.YourColor != "b" {
		t.Fatalf("token snapshot wrong: %+v", st)
	}
	if _, err := m.Rooms().Reclaim(room.ID, "bogus-token"); err == nil {
		t.Fatal("invalid token accepted")
	}
}

func TestRoomSignalBroadcast(t *testing.T) {
	m := NewManagerWithConfig("internal", "")
	room, _ := m.Rooms().Create(Settings{TimeControl: "unlimited", Side: "white"}, chess.White)
	guest, _ := m.Rooms().Join(room.ID, "")
	events, cancel := m.Transport().Subscribe(room.ID)
	defer cancel()

	payload := json.RawMessage(`{"emoji":"👏","by":"guest"}`)
	if err := m.Rooms().Signal(room.ID, guest.Token, "reaction", payload); err != nil {
		t.Fatal(err)
	}
	select {
	case ev := <-events:
		if ev.Type != "reaction" || string(ev.Data) != string(payload) {
			t.Fatalf("unexpected signal event: %+v", ev)
		}
	default:
		t.Fatal("signal was not broadcast")
	}
	if err := m.Rooms().Signal(room.ID, "unknown", "chat", payload); err == nil {
		t.Fatal("unseated client could signal")
	}
}

func TestRoomLeaveDeletesEmptyRoom(t *testing.T) {
	m := NewManagerWithConfig("internal", "")
	room, hostToken := m.Rooms().Create(Settings{TimeControl: "unlimited", Side: "white"}, chess.White)
	if err := m.Rooms().Leave(room.ID, room.Host.Token); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Rooms().Get(room.ID); ok {
		t.Fatal("empty room was not deleted after leave")
	}
	if err := m.Rooms().Leave(room.ID, hostToken); err == nil {
		t.Fatal("leave on deleted room should fail")
	}
}

func TestRoomLeaveWithOpponentKeepsRoom(t *testing.T) {
	m := NewManagerWithConfig("internal", "")
	room, _ := m.Rooms().Create(Settings{TimeControl: "unlimited", Side: "white"}, chess.White)
	guest, _ := m.Rooms().Join(room.ID, "")
	if err := m.Rooms().Leave(room.ID, guest.Token); err != nil {
		t.Fatal(err)
	}
	st, err := m.Rooms().Snapshot(room.ID, room.Host.ID)
	if err != nil || st.GuestJoined {
		t.Fatalf("room should remain with host only: %+v %v", st, err)
	}
}

func TestRoomJanitorExpiry(t *testing.T) {
	m := NewManagerWithConfig("internal", "")
	room, _ := m.Rooms().Create(Settings{TimeControl: "unlimited", Side: "white"}, chess.White)
	now := time.Now()
	if expired := m.Rooms().CleanupExpired(now); len(expired) != 0 {
		t.Fatalf("fresh room expired: %v", expired)
	}
	if expired := m.Rooms().CleanupExpired(now.Add(11 * time.Minute)); len(expired) != 1 || expired[0] != room.ID {
		t.Fatalf("idle room not expired: %v", expired)
	}
	if _, ok := m.Rooms().Get(room.ID); ok {
		t.Fatal("expired room still present")
	}
}
