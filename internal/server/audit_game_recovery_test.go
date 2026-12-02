package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

func TestAuditGameRecordSchemaAndNonMoveDurability(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)
	g, id := mgr.Create(Settings{TimeControl: "unlimited", Side: "white", Difficulty: "easy"})
	created := time.Now().Add(-time.Hour).UTC().Truncate(time.Millisecond)
	g.mu.Lock()
	g.createdAt = created
	g.multiplayer = true
	g.ownerID = "owner"
	g.whiteID = "owner"
	g.claimableReason = "threefold repetition"
	g.mu.Unlock()
	if !g.ClaimDraw("threefold repetition") {
		t.Fatal("claimable draw was rejected")
	}
	rec, found, err := store.GetGame(id)
	if err != nil || !found {
		t.Fatalf("claimed game was not persisted: found=%v err=%v", found, err)
	}
	if rec.Result != "1/2-1/2" || rec.WhiteID != "owner" || rec.BlackID != "" {
		t.Fatalf("wrong persisted schema: %+v", rec)
	}
	if !rec.CreatedAt.Equal(created) {
		t.Fatalf("creation time changed: got %v want %v", rec.CreatedAt, created)
	}
	var snap gameSnapshot
	if err := json.Unmarshal([]byte(rec.SnapshotJSON), &snap); err != nil {
		t.Fatal(err)
	}
	if !snap.Result.Over || snap.ClaimableReason != "threefold repetition" {
		t.Fatalf("terminal/claim state missing from snapshot: %+v", snap)
	}

	other, otherID := mgr.Create(Settings{TimeControl: "unlimited", Side: "white"})
	_ = other
	if !mgr.Abort(otherID) {
		t.Fatal("abort failed")
	}
	aborted, _, _ := store.GetGame(otherID)
	if aborted.Result != "1/2-1/2" {
		t.Fatalf("abort was not immediately durable: %+v", aborted)
	}
}

func TestAuditDifficultyAndRematchTransitionsPersist(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)
	g, id := mgr.Create(Settings{TimeControl: "unlimited", Side: "white", Difficulty: "easy"})
	if _, ok := g.SetDifficulty("7"); !ok {
		t.Fatal("difficulty change rejected")
	}
	rec, _, _ := store.GetGame(id)
	if !strings.Contains(rec.SnapshotJSON, `"Difficulty":"7"`) {
		t.Fatalf("difficulty was not persisted: %s", rec.SnapshotJSON)
	}
}

func TestAuditRestoreRejectsInvalidHistoryInsteadOfPanicking(t *testing.T) {
	start := chess.NewGame()
	for _, tc := range []struct {
		name string
		snap gameSnapshot
	}{
		{name: "invalid FEN", snap: gameSnapshot{InitialFEN: "not-a-fen"}},
		{name: "missing SAN", snap: gameSnapshot{
			InitialFEN: start.FEN(),
			Moves:      []chess.Move{{From: chess.ParseSquare("e2"), To: chess.ParseSquare("e4"), Flags: chess.FlagDoublePush}},
		}},
		{name: "wrong SAN", snap: gameSnapshot{
			InitialFEN: start.FEN(),
			Moves:      []chess.Move{{From: chess.ParseSquare("e2"), To: chess.ParseSquare("e4"), Flags: chess.FlagDoublePush}},
			SAN:        []string{"d4"},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, err := storage.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			payload, _ := json.Marshal(tc.snap)
			if err := store.PutGame(storage.GameRecord{ID: "broken", SnapshotJSON: string(payload)}); err != nil {
				t.Fatal(err)
			}
			mgr := newTestManager()
			mgr.SetStore(store)
			if err := mgr.RestoreGames(); err == nil {
				t.Fatal("corrupt game snapshot was silently accepted")
			}
			if _, found := mgr.Get("broken"); found {
				t.Fatal("corrupt game was installed in the live manager")
			}
		})
	}
}

func TestAuditRestoreRecomputesClaimsUndoAndClockOrigin(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)
	g, id := mgr.Create(Settings{TimeControl: "unlimited", Side: "white"})
	g.multiplayer = true
	for _, uci := range []string{"a2a4", "g8f6", "g1f3", "f6g8", "f3g1", "g8f6", "g1f3", "f6g8", "f3g1"} {
		move, ok := findMove(g.pos, uci[:2], uci[2:4])
		if !ok || !g.applyMove(move) {
			t.Fatalf("could not build repetition fixture with %s", uci)
		}
	}
	rec, _, _ := store.GetGame(id)
	var snap gameSnapshot
	if err := json.Unmarshal([]byte(rec.SnapshotJSON), &snap); err != nil {
		t.Fatal(err)
	}
	snap.ClaimableReason = ""
	snap.Clock = newClockFromSeconds(180, 0)
	snap.Clock.LastTick = time.Now().Add(-24 * time.Hour)
	remaining := snap.Clock.Remaining
	payload, _ := json.Marshal(snap)
	rec.SnapshotJSON = string(payload)
	if err := store.PutGame(rec); err != nil {
		t.Fatal(err)
	}

	restarted := newTestManager()
	restarted.SetStore(store)
	if err := restarted.RestoreGames(); err != nil {
		t.Fatal(err)
	}
	restored, found := restarted.Get(id)
	if !found {
		t.Fatal("game missing after restart")
	}
	if restored.claimableReason != "threefold repetition" {
		t.Fatalf("claim was not recomputed: %q", restored.claimableReason)
	}
	if len(restored.undos) != len(restored.history) || len(restored.san) != len(restored.history) {
		t.Fatalf("derived history is inconsistent: moves=%d undo=%d san=%d", len(restored.history), len(restored.undos), len(restored.san))
	}
	if restored.clock.Remaining != remaining || time.Since(restored.clock.LastTick) > time.Second {
		t.Fatalf("restart charged downtime or retained stale origin: %+v", restored.clock)
	}
	state := restored.stateReadOnlyLocked(restored.playerColor)
	if state.LastMove == nil || state.LastMove.SAN == "" {
		t.Fatalf("restored state has no valid last move: %+v", state.LastMove)
	}
}
