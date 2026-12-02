package server

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func finishAllRoundRobinPairings(am *ArenaManager, a *Arena) {
	for _, p := range a.Pairings {
		if !p.Finished {
			am.RecordResult(a, p, chess.White, "test")
		}
	}
}

func forceRepair(a *Arena) {
	a.lastPairingTime = time.Now().Add(-3 * time.Second)
}

func TestRoundRobinSchedulesEveryPairOnce(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	am := mgr.Arenas()
	a, err := am.Create(ArenaRequest{
		Name: "RR", DurationMinutes: 15, BaseSeconds: 180,
		MaxPlayers: 4, Format: "round_robin", Variant: "standard",
	})
	if err != nil {
		t.Fatal(err)
	}
	if a.Format != "round_robin" {
		t.Fatalf("format = %q", a.Format)
	}
	for _, id := range []string{"p1", "p2", "p3", "p4"} {
		if _, err := am.Join(a.ID, id, id); err != nil {
			t.Fatal(err)
		}
	}
	if len(a.Pairings) != 2 {
		t.Fatalf("first round has %d pairings, want 2", len(a.Pairings))
	}
	am.mu.Lock()
	forceRepair(a)
	am.mu.Unlock()
	am.pairIfNeeded(a)
	if len(a.Pairings) != 2 {
		t.Fatalf("round 2 started before round 1 finished: %d pairings", len(a.Pairings))
	}
	finishAllRoundRobinPairings(am, a)
	am.mu.Lock()
	forceRepair(a)
	am.mu.Unlock()
	am.pairIfNeeded(a)
	finishAllRoundRobinPairings(am, a)
	am.mu.Lock()
	forceRepair(a)
	am.mu.Unlock()
	am.pairIfNeeded(a)
	finishAllRoundRobinPairings(am, a)

	seen := map[string]int{}
	whiteGames := map[string]int{}
	for _, p := range a.Pairings {
		seen[pairKey(p.White, p.Black)]++
		whiteGames[p.White]++
		if !p.Finished {
			t.Errorf("pairing %s not finished", p.ID)
		}
	}
	if len(seen) != 6 {
		t.Fatalf("covered %d pairs, want 6: %+v", len(seen), seen)
	}
	for key, count := range seen {
		if count != 1 {
			t.Errorf("pair %s played %d times", key, count)
		}
	}
	for _, id := range []string{"p1", "p2", "p3", "p4"} {
		if whiteGames[id] < 1 || whiteGames[id] > 3 {
			t.Errorf("%s played %d games as White", id, whiteGames[id])
		}
	}
}

func TestRoundRobinSchedulePersistsInSnapshot(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	am := mgr.Arenas()
	a, _ := am.Create(ArenaRequest{
		Name: "RR2", DurationMinutes: 15, BaseSeconds: 180,
		MaxPlayers: 4, Format: "round_robin",
	})
	for _, id := range []string{"p1", "p2", "p3", "p4"} {
		am.Join(a.ID, id, id)
	}
	snap := snapshotArena(a)
	if len(snap.Rounds) != 3 || snap.RoundIndex != 1 || len(snap.PlayedPairs) != 2 {
		t.Fatalf("snapshots missing schedule: rounds=%d index=%d played=%d",
			len(snap.Rounds), snap.RoundIndex, len(snap.PlayedPairs))
	}
	restored := NewArenaManager(mgr.Transport(), mgr.Rooms())
	restored.RestoreArena(snap)
	got := restored.resolve(a.ID)
	// The static schedule survives, but unfinished process-local rooms are
	// aborted and their progress rebuilt for safe re-pairing after a restart.
	if got == nil || len(got.Rounds) != 3 || got.RoundIndex != 0 || len(got.PlayedPairs) != 0 || len(got.Pairings) != 0 {
		t.Fatalf("schedule was not safely recovered: %+v", got)
	}
}
