package server

import (
	"testing"
	"time"

	"go-satranc/internal/storage"
)

func TestAuditCleanupGamesEvictsAbandonedActiveGame(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)
	stale, staleID := mgr.Create(Settings{TimeControl: "unlimited"})
	recent, recentID := mgr.Create(Settings{TimeControl: "unlimited"})
	now := time.Now()
	stale.mu.Lock()
	stale.LastActivityAt = now.Add(-time.Hour)
	stale.mu.Unlock()
	recent.mu.Lock()
	recent.LastActivityAt = now
	recent.mu.Unlock()
	if removed := mgr.CleanupGames(now, 30*time.Minute); removed != 1 {
		t.Fatalf("removed = %d, want one stale active game", removed)
	}
	if _, found := mgr.Get(staleID); found {
		t.Fatal("stale active game was not evicted")
	}
	if _, found := mgr.Get(recentID); !found {
		t.Fatal("recent active game was evicted")
	}
	stale.mu.Lock()
	result := stale.result
	stale.mu.Unlock()
	if !result.Over || result.Reason != "game aborted" {
		t.Fatalf("abandoned game was not safely aborted: %+v", result)
	}
	record, found, _ := store.GetGame(staleID)
	if !found || record.Result != "1/2-1/2" {
		t.Fatalf("aborted active game was not persisted before eviction: %+v, found=%v", record, found)
	}
}

func TestAuditJanitorStopIsJoinedAndIdempotent(t *testing.T) {
	mgr := newTestManager()
	stop := mgr.RunRoomJanitor(time.Millisecond)
	stopped := make(chan struct{})
	go func() {
		stop()
		stop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("janitor stop did not join the worker")
	}
	game, id := mgr.Create(Settings{TimeControl: "unlimited"})
	game.LastActivityAt = time.Now().Add(-time.Hour)
	time.Sleep(10 * time.Millisecond)
	if _, found := mgr.Get(id); !found {
		t.Fatal("janitor performed cleanup after Stop returned")
	}
}
