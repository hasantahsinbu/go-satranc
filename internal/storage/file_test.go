package storage

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestSnapshotOnClosePreservesAcknowledgedWrite(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	user := User{ID: "crash-1", Username: "durable", CreatedAt: now}
	if err := s.PutUser(user); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, found, err := reopened.GetUser(user.ID)
	if err != nil || !found || got.Username != user.Username {
		t.Fatalf("write lost after close/reopen: %+v %v %v", got, found, err)
	}
}

func TestFileStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	if err := s.PutUser(User{ID: "u1", Username: "alice", CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutSession(Session{Token: "tok", UserID: "u1", ExpiresAt: now.Add(time.Hour), CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutGame(GameRecord{ID: "g1", Variant: "standard", PGN: "1. e4", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := s.AppendGameEvent(GameEvent{ID: "e1", GameID: "g1", Seq: 1, Type: "move", Payload: `{"from":"e2"}`, CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRating(Rating{UserID: "u1", Variant: "standard", Rating: 1500, Deviation: 350, Volatility: 0.06, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutTournament(TournamentRecord{ID: "t1", HostID: "u1", Format: "arena", Status: "open", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutAnalysis(AnalysisRecord{ID: "a1", UserID: "u1", Name: "Line", Tree: `{"root":{}}`, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := s.Snapshot(); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	u, ok, err := s2.GetUser("u1")
	if err != nil || !ok || u.Username != "alice" {
		t.Fatalf("user round trip: %+v %v %v", u, ok, err)
	}
	evs, err := s2.GameEvents("g1")
	if err != nil || len(evs) != 1 || evs[0].Payload != `{"from":"e2"}` {
		t.Fatalf("event round trip: %+v %v", evs, err)
	}
	r, ok, err := s2.GetRating("u1", "standard")
	if err != nil || !ok || r.Rating != 1500 {
		t.Fatalf("rating round trip: %+v %v %v", r, ok, err)
	}
}

func TestFileStoreIgnoresTruncatedEventTail(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.PutUser(User{ID: "u1", Username: "alice", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	s.Close()
	f, err := os.OpenFile(filepath.Join(dir, "events.jsonl"), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"kind":"user.put"`)
	f.Close()
	s2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if _, ok, _ := s2.GetUser("u1"); !ok {
		t.Fatal("valid event before truncated tail was lost")
	}
}

func TestFileStoreFallsBackToEventsWhenSnapshotCorrupt(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.PutUser(User{ID: "u1", Username: "alice", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := s.Snapshot(); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if err := os.WriteFile(filepath.Join(dir, "snapshot.json"), []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	s2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if _, ok, _ := s2.GetUser("u1"); !ok {
		t.Fatal("event replay did not recover from corrupt snapshot")
	}
}

// TestRecoveryMissingSnapshot proves the append-only log alone is sufficient
// to rebuild state: no snapshot file means replay from offset zero.
func TestRecoveryMissingSnapshot(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	if err := s.PutUser(User{ID: "u1", Username: "alice", CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutTournament(TournamentRecord{ID: "a1", HostID: "u1", Format: "arena", Status: "open", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	// Deliberately skip Close(): acknowledged writes must already be durable.
	if err := os.Remove(filepath.Join(dir, "snapshot.json")); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}

	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	u, found, err := reopened.GetUser("u1")
	if err != nil || !found || u.Username != "alice" {
		t.Fatalf("user lost without snapshot: %+v %v %v", u, found, err)
	}
	tr, found, err := reopened.GetTournament("a1")
	if err != nil || !found || tr.HostID != "u1" {
		t.Fatalf("tournament lost without snapshot: %+v %v %v", tr, found, err)
	}
}

// TestRecoveryCorruptSnapshotReplaysAllEvents extends the existing corrupt
// snapshot case: writes made *after* the broken snapshot must also be recovered,
// so recovery replays the whole log rather than trusting a stale offset.
func TestRecoveryCorruptSnapshotReplaysAllEvents(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.PutUser(User{ID: "before", Username: "before", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := s.Snapshot(); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "snapshot.json"), []byte(`{"logOffset":9999,`), 0o600); err != nil {
		t.Fatal(err)
	}

	// Append a write after the corrupt snapshot with a fresh store handle.
	appender, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := appender.PutUser(User{ID: "after", Username: "after", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	appender.Close()

	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	for _, id := range []string{"before", "after"} {
		u, found, err := reopened.GetUser(id)
		if err != nil || !found || u.Username != id {
			t.Fatalf("%s not recovered from log: %+v %v %v", id, u, found, err)
		}
	}
}

// TestRecoverySurfacesReadError ensures a broken log is an Open error rather
// than a silently empty store.
func TestRecoverySurfacesReadError(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "events.jsonl"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir); err == nil {
		t.Fatal("Open swallowed the event-log read error")
	}
}

func TestCompactionPreservesState(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	s.SetSnapshotCadence(10)
	for i := 0; i < 100; i++ {
		id := "c" + strconv.Itoa(i)
		if err := s.PutUser(User{ID: id, Username: "user" + id, CreatedAt: time.Now().UTC()}); err != nil {
			t.Fatal(err)
		}
	}
	info, err := os.Stat(filepath.Join(dir, eventsFile))
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() > 4096 {
		t.Fatalf("event log not compacted: %d bytes", info.Size())
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	for i := 0; i < 100; i++ {
		id := "c" + strconv.Itoa(i)
		u, found, err := reopened.GetUser(id)
		if err != nil || !found || u.Username != "user"+id {
			t.Fatalf("compaction lost %s: %+v %v %v", id, u, found, err)
		}
	}
}

func TestSnapshotAtomicInterruption(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.PutUser(User{ID: "u1", Username: "alice", CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	// Crash simulation: the snapshot was renamed, the log still holds the
	// original event plus a truncated tail written after the snapshot.
	if err := s.Snapshot(); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(dir, eventsFile), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"kind":"user.put","payload":{"id":"broken"`)
	f.Close()
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	u, found, err := reopened.GetUser("u1")
	if err != nil || !found || u.Username != "alice" {
		t.Fatalf("acknowledged write lost after interrupted compaction: %+v %v %v", u, found, err)
	}
	if _, found, _ := reopened.GetUser("broken"); found {
		t.Fatal("truncated tail was applied")
	}
}

func TestWritesAfterCompactionSurviveCrash(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	s.SetSnapshotCadence(5)
	for i := 0; i < 10; i++ {
		if err := s.PutUser(User{ID: "a" + strconv.Itoa(i), Username: "a", CreatedAt: time.Now().UTC()}); err != nil {
			t.Fatal(err)
		}
	}
	// Post-compaction acknowledged writes must be replayable from offset zero.
	for i := 0; i < 3; i++ {
		if err := s.PutUser(User{ID: "b" + strconv.Itoa(i), Username: "b", CreatedAt: time.Now().UTC()}); err != nil {
			t.Fatal(err)
		}
	}
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	for i := 0; i < 3; i++ {
		id := "b" + strconv.Itoa(i)
		u, found, err := reopened.GetUser(id)
		if err != nil || !found || u.Username != "b" {
			t.Fatalf("post-compaction write lost: %s %+v %v %v", id, u, found, err)
		}
	}
}
