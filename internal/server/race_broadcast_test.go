package server

import (
	"encoding/json"
	"sync"
	"testing"
	"time"

	"go-satranc/internal/chess"
)

// TestRaceBroadcastSeatInterleaving exercises the SUSPECTED window in
// RoomManager.Broadcast: it copies seat IDs under room.mu, releases the lock,
// then re-locks in snapshotLocked. A concurrent Leave may promote seats between
// those two steps. This test drives that interleaving under -race and validates
// every published snapshot for internal consistency.
func TestRaceBroadcastSeatInterleaving(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	room, hostID := mgr.Rooms().CreateWithVisibility(
		Settings{TimeControl: "3+0", BaseSeconds: 180, Side: "white"}, chess.White, true)
	guestID := ""
	if seat, err := mgr.Rooms().Join(room.ID, ""); err == nil && seat != nil {
		guestID = seat.ID
	}
	if err := mgr.Rooms().Start(room.ID, hostID); err != nil {
		t.Fatal(err)
	}

	events, cancel := mgr.Transport().Subscribe(room.ID)
	defer cancel()
	r, ok := mgr.Rooms().Get(room.ID)
	if !ok {
		t.Fatal("room was not created")
	}

	var consumers sync.WaitGroup
	consumers.Add(1)
	received := 0
	go func() {
		defer consumers.Done()
		for ev := range events {
			if ev.Type != "state" {
				continue
			}
			var payload roomBroadcast
			if err := json.Unmarshal(ev.Data, &payload); err != nil {
				t.Errorf("malformed state payload: %v", err)
				continue
			}
			if payload.RoomID != room.ID || payload.HostID == "" || payload.Version == 0 {
				t.Errorf("inconsistent state payload: %+v", payload)
				continue
			}
			if payload.GuestID != "" && payload.Guest == nil {
				t.Errorf("guest id %s published with no guest view", payload.GuestID)
			}
			received++
		}
	}()

	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			mgr.Rooms().Broadcast(r, "race")
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			_ = mgr.Rooms().Leave(room.ID, hostID)
			_, _ = mgr.Rooms().Join(room.ID, "")
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			_, _ = mgr.Rooms().Snapshot(room.ID, hostID)
		}
	}()

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("broadcast/leave interleaving deadlocked")
	}
	cancel()
	consumers.Wait()
	if received == 0 {
		t.Fatal("no state snapshots were published during the interleaving")
	}
	if guestID == "" {
		t.Fatal("guest seat was not created")
	}
}

// TestRaceSnapshotConcurrentWithBroadcast is a lighter variant that keeps both
// seats attached; it checks that reader snapshots never observe torn state
// while broadcasts republish the same room.
func TestRaceSnapshotConcurrentWithBroadcast(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	room, hostID := mgr.Rooms().CreateWithVisibility(
		Settings{TimeControl: "3+0", BaseSeconds: 180, Side: "white"}, chess.White, true)
	if _, err := mgr.Rooms().Join(room.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Rooms().Start(room.ID, hostID); err != nil {
		t.Fatal(err)
	}
	r, ok := mgr.Rooms().Get(room.ID)
	if !ok {
		t.Fatal("room was not created")
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 300; i++ {
			mgr.Rooms().Broadcast(r, "reader-race")
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 300; i++ {
			st, err := mgr.Rooms().Snapshot(room.ID, hostID)
			if err != nil {
				t.Errorf("snapshot failed: %v", err)
				return
			}
			if st == nil || st.RoomID != room.ID {
				t.Error("empty or wrong snapshot")
				return
			}
		}
	}()
	wg.Wait()
}
