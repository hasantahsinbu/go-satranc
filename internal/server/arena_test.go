package server

import (
	"sync"
	"testing"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/realtime"
)

func TestArenaPairingBroadcastOnArenaChannel(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	am := mgr.Arenas()
	a, err := am.Create(ArenaRequest{Name: "Pair", DurationMinutes: 15, BaseSeconds: 180, MaxPlayers: 4, IsPublic: true})
	if err != nil {
		t.Fatal(err)
	}
	events, cancel := mgr.Transport().Subscribe("arena:" + a.ID)
	defer cancel()
	for _, id := range []string{"p1", "p2", "p3", "p4"} {
		if _, err := am.Join(a.ID, id, id); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.After(2 * time.Second)
	for {
		select {
		case ev := <-events:
			if ev.Type == "arena_pairing" {
				return
			}
		case <-deadline:
			t.Fatal("arena_pairing was not published on arena channel")
		}
	}
}

func TestArenaProvisionSeat(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	am := mgr.Arenas()
	a, _ := am.Create(ArenaRequest{DurationMinutes: 15, BaseSeconds: 180, MaxPlayers: 4})
	for _, id := range []string{"p1", "p2", "p3", "p4"} {
		am.Join(a.ID, id, id)
	}
	pair := a.Pairings[0]
	wc, wt, color, err := am.ProvisionSeat(a.ID, pair.RoomID, pair.White)
	if err != nil || color != "white" || wc == "" || wt == "" {
		t.Fatalf("white seat: %q %q %q %v", wc, wt, color, err)
	}
	bc, bt, color, err := am.ProvisionSeat(a.ID, pair.RoomID, pair.Black)
	if err != nil || color != "black" || bc == "" || bt == "" {
		t.Fatalf("black seat: %q %q %q %v", bc, bt, color, err)
	}
	bc2, bt2, _, _ := am.ProvisionSeat(a.ID, pair.RoomID, pair.Black)
	if bc2 != bc || bt2 != bt {
		t.Fatal("seat provisioning was not idempotent")
	}
}

func TestArenaEagerResultSurvivesImmediateLeave(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	am := mgr.Arenas()
	a, _ := am.Create(ArenaRequest{DurationMinutes: 15, BaseSeconds: 180, MaxPlayers: 4})
	for _, id := range []string{"p1", "p2", "p3", "p4"} {
		am.Join(a.ID, id, id)
	}
	pair := a.Pairings[0]
	mgr.arenas.recordRoomResult(pair.RoomID, chess.Win(chess.White, "checkmate"))
	white := a.Players[pair.White]
	if white.Score != arenaWinPoints || white.GamesPlayed != 1 {
		t.Fatalf("eager result not recorded: %+v", white)
	}
	am.Leave(a.ID, pair.White)
	if a.Players[pair.White] != nil {
		t.Fatal("leave should remove player")
	}
	// Replication of eager result must not double-count after Tick.
	mgr.arenas.recordRoomResult(pair.RoomID, chess.Win(chess.White, "checkmate"))
}

func TestArenaConcurrentJoinTickAndResults(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	am := mgr.Arenas()
	a, _ := am.Create(ArenaRequest{DurationMinutes: 15, BaseSeconds: 180, MaxPlayers: 8})
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			am.Join(a.ID, id, id)
		}("p" + string(rune('a'+i)))
	}
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			am.Tick(time.Now())
		}()
	}
	wg.Wait()
	am.State(a.ID)
}

func TestArenaLifecycle(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	am := NewArenaManager(realtime.NewHub(), mgr.Rooms())
	req := ArenaRequest{Name: "Test", DurationMinutes: 15, BaseSeconds: 180, MaxPlayers: 4, IsPublic: true}
	a, err := am.Create(req)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"p1", "p2", "p3", "p4"} {
		if _, err := am.Join(a.ID, id, id); err != nil {
			t.Fatal(err)
		}
	}
	if len(a.Pairings) < 2 {
		t.Fatalf("expected pairings, got %d", len(a.Pairings))
	}
	pair := a.Pairings[0]
	am.RecordResult(a, pair, chess.White, "test")
	if a.Players[pair.White].Score != arenaWinPoints || a.Players[pair.Black].Score != 0 {
		t.Fatal("winner scoring incorrect")
	}
	pair2 := a.Pairings[1]
	am.RecordResult(a, pair2, chess.Black, "test")
	am.RecordResult(a, pair2, chess.Black, "test")
	if a.Players[pair2.Black].GamesPlayed != 1 {
		t.Fatal("duplicate result should be ignored")
	}
	st, ok := am.State(a.Code)
	if !ok || len(st.Leaderboard) != 4 {
		t.Fatalf("bad arena state: %+v", st)
	}
}
