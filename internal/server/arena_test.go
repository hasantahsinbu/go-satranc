package server

import (
	"testing"

	"go-satranc/internal/chess"
	"go-satranc/internal/realtime"
)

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
