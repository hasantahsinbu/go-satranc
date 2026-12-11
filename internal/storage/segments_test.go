package storage

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCompactReplayAndSegments(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for i := 0; i < 12; i++ {
		id := string(rune('a' + i))
		if err := store.PutUser(User{ID: id, Username: "user-" + id, CreatedAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.RotateSegments(); err != nil {
		t.Fatalf("rotate: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, segmentName(1))); err != nil {
		t.Fatalf("segment missing: %v", err)
	}
	// A corrupt generation must fail loudly rather than being skipped. The
	// complete snapshot still permits recovery after the bad artifact is removed.
	if err := os.WriteFile(filepath.Join(dir, segmentName(2)), []byte("not-a-complete-segment"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if failed, err := Open(dir); err == nil {
		failed.Close()
		t.Fatal("corrupt segment was silently skipped")
	}
	if err := os.Remove(filepath.Join(dir, segmentName(2))); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	users, _ := reopened.ListUsers()
	if len(users) != 12 {
		t.Fatalf("lost acknowledged writes: %d", len(users))
	}
	if reopened.snap.SegmentGen < 1 {
		t.Fatalf("segment generation not tracked: %d", reopened.snap.SegmentGen)
	}
	// Old events.jsonl readers remain valid.
	if _, err := os.Stat(filepath.Join(dir, eventsFile)); err != nil {
		t.Fatal("legacy log removed")
	}
}

func TestBoundedMaps(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for i := 0; i < maxEventsPerGame+20; i++ {
		if err := store.AppendGameEvent(GameEvent{GameID: "g", Seq: uint64(i), Type: "test"}); err != nil {
			t.Fatal(err)
		}
	}
	events, _ := store.GameEvents("g")
	if len(events) != maxEventsPerGame {
		t.Fatalf("unbounded event map: %d", len(events))
	}
}
