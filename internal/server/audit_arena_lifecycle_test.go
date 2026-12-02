package server

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

func TestAuditSwissCountsOnlyCompletedGamesAndOneBye(t *testing.T) {
	mgr := newTestManager()
	arena, err := mgr.Arenas().Create(ArenaRequest{
		Name: "swiss", Format: "swiss", DurationMinutes: 30, BaseSeconds: 180, MaxPlayers: 4,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"a", "b", "c", "d"} {
		if _, err := mgr.Arenas().Join(arena.ID, id, id); err != nil {
			t.Fatal(err)
		}
	}
	if len(arena.Pairings) != 2 {
		t.Fatalf("initial Swiss pairings = %d, want 2", len(arena.Pairings))
	}
	for _, player := range arena.Players {
		if player.GamesPlayed != 0 {
			t.Fatalf("pairing creation counted a game for %s: %d", player.ID, player.GamesPlayed)
		}
	}
	pair := arena.Pairings[0]
	mgr.Arenas().RecordResult(arena, pair, chess.White, "test")
	mgr.Arenas().RecordResult(arena, pair, chess.White, "duplicate")
	for _, id := range []string{pair.White, pair.Black} {
		if arena.Players[id].GamesPlayed != 1 {
			t.Fatalf("completed game counted %d times for %s", arena.Players[id].GamesPlayed, id)
		}
	}

	byeArena, err := mgr.Arenas().Create(ArenaRequest{Name: "bye", Format: "swiss", DurationMinutes: 30, MaxPlayers: 3})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.Arenas().Join(byeArena.ID, "odd", "odd"); err != nil {
		t.Fatal(err)
	}
	player := byeArena.Players["odd"]
	for i := 0; i < 2; i++ {
		mgr.Arenas().mu.Lock()
		mgr.Arenas().pairSwissLocked(byeArena, []*arenaPlayer{player})
		mgr.Arenas().mu.Unlock()
	}
	if player.Score != arenaWinPoints || player.GamesPlayed != 1 {
		t.Fatalf("bye awarded repeatedly or at wrong value: %+v", player)
	}
}

func TestAuditDeletedArenaDoesNotRestore(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)
	arena, err := mgr.Arenas().Create(ArenaRequest{Name: "delete", DurationMinutes: 30, MaxPlayers: 4, HostID: "host"})
	if err != nil {
		t.Fatal(err)
	}
	mgr.Arenas().Delete(arena.ID)
	if _, found, err := store.GetTournament(arena.ID); err != nil || found {
		t.Fatalf("deleted arena remained durable: found=%v err=%v", found, err)
	}
	restarted := newTestManager()
	restarted.SetStore(store)
	if err := restarted.RestoreArenas(); err != nil {
		t.Fatal(err)
	}
	if restarted.Arenas().Count() != 0 {
		t.Fatal("deleted arena resurrected on restart")
	}
}

func TestAuditArenaRestoreRepairsInterruptedPairings(t *testing.T) {
	for _, format := range []string{"arena", "swiss", "round_robin"} {
		t.Run(format, func(t *testing.T) {
			store, err := storage.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			mgr := newTestManager()
			mgr.SetStore(store)
			arena, err := mgr.Arenas().Create(ArenaRequest{
				Name: "restart", Format: format, DurationMinutes: 30, BaseSeconds: 180, MaxPlayers: 4,
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, id := range []string{"a", "b", "c", "d"} {
				if _, err := mgr.Arenas().Join(arena.ID, id, id); err != nil {
					t.Fatal(err)
				}
			}
			if len(arena.Pairings) == 0 {
				t.Fatal("fixture has no active pairing")
			}
			if err := mgr.Arenas().PersistAll(); err != nil {
				t.Fatal(err)
			}

			restarted := newTestManager()
			restarted.SetStore(store)
			if err := restarted.RestoreArenas(); err != nil {
				t.Fatal(err)
			}
			restored := restarted.Arenas().resolve(arena.ID)
			if restored == nil {
				t.Fatal("arena missing after restore")
			}
			for _, pair := range restored.Pairings {
				if !pair.Finished {
					t.Fatalf("unfinished room reference survived restore: %+v", pair)
				}
			}
			for _, player := range restored.Players {
				if player.Status != "waiting" {
					t.Fatalf("player %s stuck in %q", player.ID, player.Status)
				}
			}
			restarted.Arenas().Tick(time.Now())
			if len(restored.Pairings) == 0 {
				t.Fatal("pairer did not recover after restart")
			}
			for _, pair := range restored.Pairings {
				if pair.Finished {
					continue
				}
				if _, found := restarted.Rooms().Get(pair.RoomID); !found {
					t.Fatalf("recovered pairing references missing room %s", pair.RoomID)
				}
			}
		})
	}
}
