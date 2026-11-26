package server

import (
	"sync"
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestSeriesNextGameSwapsSeatColors(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	settings := Settings{Variant: "standard", BaseSeconds: 180, IncrementSeconds: 2, TimeControl: "3+2", Side: "white"}
	room, hostID := mgr.Rooms().CreateWithVisibility(settings, chess.White, false)
	guestID := "guest-series"
	if _, err := mgr.Rooms().Join(room.ID, guestID); err != nil {
		t.Fatal(err)
	}
	room.mu.Lock()
	room.bestOf = 3
	room.seriesHost = chess.White
	room.seriesGame = 1
	room.Started = true
	room.mu.Unlock()
	room.Game.mu.Lock()
	room.Game.bestOf = 3
	room.Game.result = chess.Win(chess.White, "game 1")
	room.Game.mu.Unlock()

	mgr.recordSeriesResult(room, chess.Win(chess.White, "game 1"))

	room.mu.Lock()
	hostColor, guestColor := room.Host.Color, room.Guest.Color
	room.mu.Unlock()
	if hostColor != chess.Black || guestColor != chess.White {
		t.Fatalf("seat colors not swapped: host=%v guest=%v", hostColor, guestColor)
	}
	hostState, _ := mgr.Rooms().Snapshot(room.ID, hostID)
	guestState, _ := mgr.Rooms().Snapshot(room.ID, guestID)
	if hostState == nil || guestState == nil {
		t.Fatal("missing snapshots")
	}
	if len(hostState.Game.LegalMoves) != 0 {
		t.Fatalf("host should be Black in new game, got %d legal moves", len(hostState.Game.LegalMoves))
	}
	if len(guestState.Game.LegalMoves) == 0 {
		t.Fatal("guest should be White to move in new game")
	}
}

func TestSeriesResultTransitionDoesNotDeadlock(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	settings := Settings{Variant: "standard", BaseSeconds: 180, TimeControl: "3+0", Side: "white"}
	room, hostID := mgr.Rooms().CreateWithVisibility(settings, chess.White, false)
	if _, err := mgr.Rooms().Join(room.ID, "guest-race"); err != nil {
		t.Fatal(err)
	}
	room.mu.Lock()
	room.bestOf = 3
	room.seriesHost = chess.White
	room.seriesGame = 1
	room.Started = true
	room.mu.Unlock()
	room.Game.mu.Lock()
	room.Game.bestOf = 3
	room.Game.result = chess.Win(chess.White, "game 1")
	room.Game.mu.Unlock()

	done := make(chan struct{})
	go func() {
		defer close(done)
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			mgr.recordSeriesResult(room, chess.Win(chess.White, "game 1"))
		}()
		go func() {
			defer wg.Done()
			_ = mgr.Rooms().Action(room.ID, hostID, "rematch")
		}()
		wg.Wait()
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("series transition deadlocked")
	}
}
