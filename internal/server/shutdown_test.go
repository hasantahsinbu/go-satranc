package server

import (
	"context"
	"testing"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

func TestManagerFlushPersistsLiveGamesAndArenas(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	mgr := NewManagerWithConfig("internal", "")
	mgr.SetStore(store)
	g, id := mgr.Create(Settings{Variant: "standard", BaseSeconds: 180, TimeControl: "3+0"})
	g.mu.Lock()
	_, _ = g.snapshotLocked()
	g.mu.Unlock()
	a, err := mgr.Arenas().Create(ArenaRequest{
		Name: "Shutdown", DurationMinutes: 15, BaseSeconds: 180, MaxPlayers: 4,
		HostID: "host", PlayerID: "host",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = mgr.Arenas().Join(a.ID, "p1", "p1")
	if err := mgr.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	if _, found, err := store.GetGame(id); err != nil || !found {
		t.Fatalf("game not flushed: found=%v err=%v", found, err)
	}
	records, err := store.ListTournaments()
	if err != nil || len(records) == 0 {
		t.Fatalf("arena not flushed: %d %v", len(records), err)
	}
	store.Close()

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
	if _, ok := restored.Get(id); !ok {
		t.Fatal("flushed game not restored after restart")
	}
	if err := restored.RestoreArenas(); err != nil {
		t.Fatal(err)
	}
	if _, ok := restored.Arenas().State(a.ID); !ok {
		t.Fatal("flushed arena not restored after restart")
	}
}

func TestEvaluatorStopIsIdempotentAndCancelsQueuedJobs(t *testing.T) {
	e := newEvaluator(0)
	ctx, cancel := context.WithCancel(context.Background())
	e.Submit(evalJob{game: &Game{}, ctx: ctx, cancel: cancel, pos: chess.NewGame(), fen: "start"})
	e.Stop()
	if ctx.Err() == nil {
		t.Fatal("queued job was not cancelled on stop")
	}
	done := make(chan struct{})
	go func() { e.Stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("second Stop blocked")
	}
}

func TestEvaluatorWorkersExitOnStop(t *testing.T) {
	e := newEvaluator(2)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e.Submit(evalJob{game: &Game{}, ctx: ctx, pos: chess.NewGame(), fen: "start"})
	done := make(chan struct{})
	go func() { e.Stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop did not join evaluator workers")
	}
}
