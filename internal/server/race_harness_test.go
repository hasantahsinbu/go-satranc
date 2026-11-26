package server

import (
	"sync"
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestRaceHarnessArenaStatusAndPairing(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	am := mgr.Arenas()
	a, err := am.Create(ArenaRequest{Name: "Race", DurationMinutes: 15, BaseSeconds: 180, MaxPlayers: 8, IsPublic: true, HostID: "host", PlayerID: "host"})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			am.JoinWithPassword(a.ID, "racer"+string(rune('a'+i%8)), "Racer", "")
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			_ = am.HostAction(a.ID, TournamentSettingsRequest{Action: "start", HostID: "host"})
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			am.Tick(time.Now())
		}
	}()
	wg.Wait()
}

func TestRaceHarnessArenaPairFinished(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	am := mgr.Arenas()
	a, err := am.Create(ArenaRequest{Name: "RacePairs", DurationMinutes: 15, BaseSeconds: 180, MaxPlayers: 4, IsPublic: true, HostID: "host", PlayerID: "host"})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"p1", "p2", "p3", "p4"} {
		if _, err := am.JoinWithPassword(a.ID, id, id, ""); err != nil {
			t.Fatal(err)
		}
	}
	am.mu.RLock()
	pairs := append([]*arenaPairing(nil), a.Pairings...)
	am.mu.RUnlock()
	if len(pairs) == 0 {
		t.Fatal("no pairings created")
	}
	pair := pairs[0]
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			am.Tick(time.Now())
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			am.recordRoomResult(pair.RoomID, chess.Win(chess.White, "race"))
		}
	}()
	wg.Wait()
}

func TestRaceHarnessSeriesTransition(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	room, hostID := mgr.Rooms().CreateWithVisibility(Settings{Variant: "standard", BaseSeconds: 180, TimeControl: "3+0", Side: "white"}, chess.White, false)
	room.mu.Lock()
	room.bestOf = 3
	room.seriesHost = chess.White
	room.seriesGame = 1
	room.Started = true
	room.mu.Unlock()
	room.Game.mu.Lock()
	room.Game.bestOf = 3
	room.Game.result = chess.Win(chess.White, "race")
	room.Game.mu.Unlock()

	done := make(chan struct{})
	go func() {
		defer close(done)
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			mgr.recordSeriesResult(room, chess.Win(chess.White, "race"))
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
