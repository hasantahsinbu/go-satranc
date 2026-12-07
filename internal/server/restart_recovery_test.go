package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

// TestRecoveryMidGameRestart reproduces a process restart in the middle of a
// game: the move was acknowledged but Close() was never called. The replacement
// manager must restore the same game with the same ply count and an unfinished
// result.
func TestRecoveryMidGameRestart(t *testing.T) {
	dir := t.TempDir()
	st, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	mgr := NewManagerWithConfig("internal", "")
	mgr.SetStore(st)
	h := APIHandler(mgr)
	created := postJSON(t, h, "/api/new", `{"variant":"standard","baseSeconds":180,"incrementSeconds":0,"side":"white","difficulty":"easy","timeControl":"3+0"}`)
	var game GameResponse
	if err := json.Unmarshal(created.Body.Bytes(), &game); err != nil || !game.OK || game.ID == "" {
		t.Fatalf("create: %v %s", err, created.Body.String())
	}
	moved := postJSON(t, h, "/api/move", `{"gameId":"`+game.ID+`","from":"e2","to":"e4"}`)
	var movedResp GameResponse
	if err := json.Unmarshal(moved.Body.Bytes(), &movedResp); err != nil || !movedResp.OK {
		t.Fatalf("move: %v %s", err, moved.Body.String())
	}
	pgnBefore := ""
	if movedResp.State != nil {
		pgnBefore = movedResp.State.PGN
	}

	// Simulate a crash: no Close(), no Snapshot(), a fresh store and manager.
	reopened, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	restored := NewManagerWithConfig("internal", "")
	restored.SetStore(reopened)
	if err := restored.RestoreGames(); err != nil {
		t.Fatal(err)
	}
	g, ok := restored.Get(game.ID)
	if !ok {
		t.Fatal("mid-game state was not restored")
	}
	g.mu.Lock()
	plys := len(g.san)
	firstSAN := ""
	if plys > 0 {
		firstSAN = g.san[0]
	}
	over := g.result.Over
	pgnAfter := g.pgnLocked()
	g.mu.Unlock()
	if firstSAN != "e4" {
		t.Fatalf("first restored SAN = %q, want e4", firstSAN)
	}
	if plys < 1 {
		t.Fatalf("restored ply count = %d, want at least the acknowledged e4", plys)
	}
	if over {
		t.Fatal("restored live game was marked finished")
	}
	if pgnBefore != "" && !strings.HasPrefix(pgnAfter, pgnBefore) {
		t.Fatalf("PGN prefix lost after restart:\nbefore %s\nafter  %s", pgnBefore, pgnAfter)
	}
}

// TestCrashRecoveryAcknowledgedWrites checks every repository class after a
// simulated crash (write acknowledged by fsync, no clean shutdown).
func TestCrashRecoveryAcknowledgedWrites(t *testing.T) {
	dir := t.TempDir()
	st, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	writes := []func() error{
		func() error { return st.PutUser(storage.User{ID: "u1", Username: "durable", CreatedAt: now}) },
		func() error { return st.PutSession(storage.Session{Token: "tok", UserID: "u1", CreatedAt: now}) },
		func() error {
			return st.PutGame(storage.GameRecord{ID: "g1", Variant: "standard", CreatedAt: now, UpdatedAt: now})
		},
		func() error {
			return st.AppendGameEvent(storage.GameEvent{GameID: "g1", Type: "move", Payload: `{"m":"e4"}`, CreatedAt: now})
		},
		func() error {
			return st.PutRating(storage.Rating{UserID: "u1", Variant: "standard", Rating: 1500, UpdatedAt: now})
		},
		func() error {
			return st.PutTournament(storage.TournamentRecord{ID: "a1", HostID: "u1", Format: "arena", Status: "open", UpdatedAt: now})
		},
		func() error {
			return st.PutAnalysis(storage.AnalysisRecord{ID: "an1", UserID: "u1", Tree: `{}`, UpdatedAt: now})
		},
	}
	for i, write := range writes {
		if err := write(); err != nil {
			t.Fatalf("write %d: %v", i, err)
		}
	}

	reopened, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if u, ok, _ := reopened.GetUser("u1"); !ok || u.Username != "durable" {
		t.Fatal("user lost after crash")
	}
	if _, ok, _ := reopened.GetSession("tok"); !ok {
		t.Fatal("session lost after crash")
	}
	if _, ok, _ := reopened.GetGame("g1"); !ok {
		t.Fatal("game lost after crash")
	}
	if evs, _ := reopened.GameEvents("g1"); len(evs) != 1 || evs[0].Seq == 0 {
		t.Fatalf("game events lost after crash: %+v", evs)
	}
	if r, ok, _ := reopened.GetRating("u1", "standard"); !ok || r.Rating != 1500 {
		t.Fatal("rating lost after crash")
	}
	if tr, ok, _ := reopened.GetTournament("a1"); !ok || tr.HostID != "u1" {
		t.Fatal("tournament lost after crash")
	}
	if an, ok, _ := reopened.GetAnalysis("an1"); !ok || an.Tree != `{}` {
		t.Fatal("analysis lost after crash")
	}
}

// TestRecoveryCorruptSnapshotTournament proves tournament standings survive a
// corrupt snapshot because the append-only log is replayed from offset zero.
func TestRecoveryCorruptSnapshotTournament(t *testing.T) {
	dir := t.TempDir()
	st, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	mgr := NewManagerWithConfig("internal", "")
	mgr.SetStore(st)
	a, err := mgr.Arenas().Create(ArenaRequest{
		Name: "CorruptSnapshot", DurationMinutes: 15, BaseSeconds: 180,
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
	am.RecordResult(a, pair, chess.White, "corrupt-snapshot")
	if err := am.PersistAll(); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "snapshot.json"), []byte(`{"logOffset":42`+
		`,"users":`), 0o600); err != nil {
		t.Fatal(err)
	}

	reopened, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	restored := NewManagerWithConfig("internal", "")
	restored.SetStore(reopened)
	if err := restored.RestoreArenas(); err != nil {
		t.Fatal(err)
	}
	state, ok := restored.Arenas().State(a.ID)
	if !ok {
		t.Fatal("tournament not restored from log after corrupt snapshot")
	}
	scored := false
	for _, p := range state.Leaderboard {
		if p.Score > 0 {
			scored = true
		}
	}
	if !scored {
		t.Fatalf("standings lost after corrupt snapshot: %+v", state.Leaderboard)
	}
}
