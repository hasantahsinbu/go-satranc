package server

import (
	"sync"
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestRoomTimeoutNotifiesGameOverOnce(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	var mu sync.Mutex
	notifications := 0
	mgr.Rooms().SetGameOverHook(func(room *Room, result chess.Result) {
		mu.Lock()
		notifications++
		mu.Unlock()
	})
	settings := Settings{Variant: "standard", BaseSeconds: 10, TimeControl: "10+0", Side: "white"}
	room, _ := mgr.Rooms().CreateWithVisibility(settings, chess.White, false)
	if _, err := mgr.Rooms().Join(room.ID, "guest-timeout"); err != nil {
		t.Fatal(err)
	}
	room.mu.Lock()
	room.Started = true
	room.mu.Unlock()
	room.Game.mu.Lock()
	room.Game.clock.Base = 10 * time.Second
	room.Game.clock.Increments = [2]time.Duration{0, 0}
	room.Game.clock.Remaining = [2]time.Duration{time.Millisecond, time.Millisecond}
	room.Game.clock.Active = chess.White
	room.Game.clock.Running = true
	room.Game.clock.LastTick = time.Now().Add(-time.Second)
	room.Game.mu.Unlock()

	mgr.Rooms().TickClocks(time.Now())
	mgr.Rooms().TickClocks(time.Now())

	mu.Lock()
	got := notifications
	mu.Unlock()
	if got != 1 {
		t.Fatalf("timeout notifications = %d, want 1", got)
	}
	room.mu.Lock()
	finished := !room.FinishedAt.IsZero()
	room.mu.Unlock()
	if !finished {
		t.Fatal("room.FinishedAt not set on timeout")
	}
}

func TestRoomResignNotifiesGameOverOnce(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	var mu sync.Mutex
	notifications := 0
	mgr.Rooms().SetGameOverHook(func(room *Room, result chess.Result) {
		mu.Lock()
		notifications++
		mu.Unlock()
	})
	settings := Settings{Variant: "standard", BaseSeconds: 180, TimeControl: "3+0", Side: "white"}
	room, hostID := mgr.Rooms().CreateWithVisibility(settings, chess.White, false)
	if _, err := mgr.Rooms().Join(room.ID, "guest-resign"); err != nil {
		t.Fatal(err)
	}
	room.mu.Lock()
	room.Started = true
	room.mu.Unlock()
	if err := mgr.Rooms().Action(room.ID, hostID, "resign"); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	got := notifications
	mu.Unlock()
	if got != 1 {
		t.Fatalf("resign notifications = %d, want 1", got)
	}
}
