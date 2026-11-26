package server

import (
	"testing"

	"go-satranc/internal/chess"

	"go-satranc/internal/storage"
)

func TestTournamentStandingsSurviveManagerRestart(t *testing.T) {
	dir := t.TempDir()
	st, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	mgr := NewManagerWithConfig("internal", "")
	mgr.SetStore(st)
	a, err := mgr.Arenas().Create(ArenaRequest{
		Name: "Persistent", DurationMinutes: 15, BaseSeconds: 180,
		MaxPlayers: 4, IsPublic: true, HostID: "host", PlayerID: "host",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"p1", "p2", "p3", "p4"} {
		if _, err := mgr.Arenas().JoinWithPassword(a.ID, id, id, ""); err != nil {
			t.Fatal(err)
		}
	}
	am := mgr.Arenas()
	am.mu.RLock()
	pair := a.Pairings[0]
	am.mu.RUnlock()
	am.RecordResult(a, pair, chess.White, "test")
	if err := am.PersistAll(); err != nil {
		t.Fatal(err)
	}

	restored := NewManagerWithConfig("internal", "")
	restored.SetStore(st)
	if err := restored.RestoreArenas(); err != nil {
		t.Fatal(err)
	}
	state, ok := restored.Arenas().State(a.ID)
	if !ok {
		t.Fatal("arena not restored")
	}
	foundScored := false
	for _, p := range state.Leaderboard {
		if p.Score > 0 {
			foundScored = true
		}
	}
	if !foundScored {
		t.Fatalf("standings lost after restart: %+v", state.Leaderboard)
	}
}
