//go:build integration

package storage

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestMinipro7FileStoreEndToEndIntegration exercises the real on-disk
// FileStore across crash, compaction, segment rotation and a portable
// backup restore — the file-based analogue of a database integration test
// (MINIPRO-7 §5). There is no SQL driver in this stdlib-only project, so
// MINIPRO_TEST_DB_URL does not apply; the "real database" here is the
// project's own durable directory layout in a fresh temp dir.
//
// Run: go test -tags=integration ./internal/storage/ -run TestMinipro7FileStoreEndToEndIntegration -count=1 -v
func TestMinipro7FileStoreEndToEndIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test")
	}
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	if err := s.PutUser(User{ID: "u1", Username: "integrated", PasswordHash: "h", CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutSession(Session{Token: "tok", UserID: "u1", CreatedAt: now, ExpiresAt: now.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutGame(GameRecord{ID: "g1", Variant: "standard", WhiteID: "u1", Result: "1-0", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := s.AppendGameEvent(GameEvent{GameID: "g1", Seq: 1, Type: "move", Payload: "e2e4", CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRatingsAtomic([]Rating{
		{UserID: "u1", Variant: "standard", Rating: 1510, Deviation: 300, Volatility: 0.06, UpdatedAt: now},
		{UserID: "u2", Variant: "standard", Rating: 1490, Deviation: 300, Volatility: 0.06, UpdatedAt: now},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutEpochs(map[string]uint64{"u1": 2}); err != nil {
		t.Fatal(err)
	}

	// Crash: no Close; the snapshot file disappears. The log alone must
	// rebuild every acknowledged write.
	if err := os.Remove(filepath.Join(dir, snapshotFile)); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	s2, err := Open(dir)
	if err != nil {
		t.Fatalf("crash recovery: %v", err)
	}
	if _, found, _ := s2.GetUser("u1"); !found {
		t.Fatal("user lost in crash recovery")
	}
	if r, found, _ := s2.GetRating("u2", "standard"); !found || r.Rating != 1490 {
		t.Fatalf("rating pair lost in crash recovery: %+v found=%v", r, found)
	}
	if epochs, err := s2.GetEpochs(); err != nil || epochs["u1"] != 2 {
		t.Fatalf("epochs lost: %v %v", epochs, err)
	}

	// Compaction then more writes then segment rotation: state must
	// survive every layout change.
	if err := s2.Compact(); err != nil {
		t.Fatal(err)
	}
	if err := s2.PutGame(GameRecord{ID: "g2", Variant: "standard", WhiteID: "u1", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := s2.RotateSegments(); err != nil {
		t.Fatal(err)
	}
	if err := s2.Close(); err != nil {
		t.Fatal(err)
	}
	s3, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen after compact+rotate: %v", err)
	}
	defer s3.Close()
	for _, id := range []string{"g1", "g2"} {
		if _, found, _ := s3.GetGame(id); !found {
			t.Fatalf("game %s lost after compact+rotate", id)
		}
	}

	// Portable backup → fresh directory restore, checksum-identical.
	archive, err := CreateBackup(s3, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyBackup(archive); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "restored")
	if err := RestoreBackup(target, archive); err != nil {
		t.Fatal(err)
	}
	restored, err := Open(target)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	again, err := CreateBackup(restored, now)
	if err != nil {
		t.Fatal(err)
	}
	if again.Checksum != archive.Checksum {
		t.Fatal("backup round trip changed the checksum")
	}
	if _, found, _ := restored.GetSession("tok"); found {
		t.Fatal("session credential leaked into portable backup")
	}
}
