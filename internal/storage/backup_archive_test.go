package storage

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
)

func TestBackupArchive(t *testing.T) {
	src := t.TempDir()
	store, err := Open(src)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	_ = store.PutUser(User{ID: "u1", Username: "ali", PasswordHash: "secret-hash", CreatedAt: now})
	_ = store.PutSession(Session{Token: "secret-token", UserID: "u1", CreatedAt: now})
	_ = store.PutGame(GameRecord{ID: "g1", WhiteID: "u1", Result: "1-0", CreatedAt: now, UpdatedAt: now})
	_ = store.PutRating(Rating{UserID: "u1", Variant: "standard", Rating: 1500, UpdatedAt: now})
	_ = store.PutRepertoire(RepertoireRecord{ID: "r1", OwnerID: "u1", PGN: "1. e4", CreatedAt: now})
	_ = store.PutCustomPuzzle(CustomPuzzle{ID: "c1", OwnerID: "u1", FEN: "8/8/8/8/8/8/8/4K3 w - - 0 1", CreatedAt: now})
	archive, err := CreateBackup(store, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyBackup(archive); err != nil {
		t.Fatalf("archive failed verification: %v", err)
	}
	data, _ := marshalArchive(archive)
	for _, secret := range []string{"secret-token", "secret-hash"} {
		if contains(data, secret) {
			t.Fatalf("archive leaked %q", secret)
		}
	}
	if len(archive.Users) != 1 || len(archive.Games) != 1 || len(archive.Ratings) != 1 ||
		len(archive.Repertoires) != 1 || len(archive.CustomPuzzles) != 1 {
		t.Fatalf("incomplete archive: %+v", archive)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(t.TempDir(), "restored")
	if err := RestoreBackup(target, archive); err != nil {
		t.Fatalf("restore: %v", err)
	}
	restored, err := Open(target)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if found, ok, _ := restored.GetSession("secret-token"); ok || found.Token != "" {
		t.Fatal("session token was restored")
	}
	game, found, _ := restored.GetGame("g1")
	if !found || game.Result != "1-0" {
		t.Fatalf("game not restored: %+v", found)
	}
	// A corrupt checksum is rejected.
	bad := archive
	bad.Checksum = "deadbeef"
	if err := VerifyBackup(bad); err == nil {
		t.Fatal("corrupt archive accepted")
	}
}

func marshalArchive(a BackupArchive) ([]byte, error) { return json.Marshal(a) }
func contains(data []byte, needle string) bool       { return bytes.Contains(data, []byte(needle)) }
