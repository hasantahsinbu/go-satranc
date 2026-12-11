package storage

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// MINIPRO-7: the username uniqueness constraint (case-insensitive, like the
// SQL UNIQUE(lower(username)) this file store replaces) must hold at the
// storage layer itself, not only in AccountService's in-process check.
func TestMinipro7DuplicateUsernameRejected(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	if err := s.PutUser(User{ID: "u1", Username: "Alice", CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	// A different account claiming the same normalised username is rejected
	// before anything is appended to the log.
	if err := s.PutUser(User{ID: "u2", Username: "  alice ", CreatedAt: now}); !errors.Is(err, ErrDuplicateUsername) {
		t.Fatalf("duplicate normalised username accepted: err=%v", err)
	}
	if _, found, _ := s.GetUser("u2"); found {
		t.Fatal("rejected duplicate user was stored")
	}
	got, found, _ := s.GetUserByUsername("ALICE")
	if !found || got.ID != "u1" {
		t.Fatalf("username index hijacked by duplicate: %+v found=%v", got, found)
	}
	// The same account may update its own record (even re-casing its name).
	updated := User{ID: "u1", Username: "ALICE", CreatedAt: now}
	if err := s.PutUser(updated); err != nil {
		t.Fatalf("same-ID update rejected: %v", err)
	}
	// Renaming onto another account's username is rejected too.
	if err := s.PutUser(User{ID: "u3", Username: "bob", CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	bob := User{ID: "u3", Username: "Alice", CreatedAt: now}
	if err := s.PutUser(bob); !errors.Is(err, ErrDuplicateUsername) {
		t.Fatalf("rename onto taken username accepted: err=%v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	users, err := reopened.ListUsers()
	if err != nil || len(users) != 2 {
		t.Fatalf("rejected writes were logged: %d users (%v)", len(users), err)
	}
	if _, found, _ := reopened.GetUser("u2"); found {
		t.Fatal("rejected duplicate survived reopen")
	}
}

// MINIPRO-7: snapshot format versioning. New snapshots carry version 1;
// pre-versioning snapshots (no version field) still open (migration path),
// and a future version is refused instead of being silently misread.
func TestMinipro7SnapshotVersioning(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	if err := s.PutUser(User{ID: "u1", Username: "versioned", CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, snapshotFile)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"version": 1`) {
		t.Fatalf("snapshot carries no version field:\n%.200s", data)
	}
	var snap map[string]any
	if err := json.Unmarshal(data, &snap); err != nil {
		t.Fatal(err)
	}
	// Legacy (pre-versioning) snapshot: drop the field, keep everything else.
	delete(snap, "version")
	legacy, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(dir)
	if err != nil {
		t.Fatalf("legacy unversioned snapshot refused: %v", err)
	}
	if _, found, _ := reopened.GetUser("u1"); !found {
		t.Fatal("legacy snapshot lost its user")
	}
	// Compact so the log becomes a suffix (marker present): from here on a
	// snapshot the build cannot read must be refused, because the log alone
	// is no longer a complete recovery source.
	if err := reopened.Compact(); err != nil {
		t.Fatal(err)
	}
	if err := reopened.Close(); err != nil {
		t.Fatal(err)
	}
	// Future version: refuse loudly.
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &snap); err != nil {
		t.Fatal(err)
	}
	snap["version"] = 99
	future, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, future, 0o600); err != nil {
		t.Fatal(err)
	}
	if refused, err := Open(dir); err == nil {
		refused.Close()
		t.Fatal("snapshot from a future format version was accepted")
	}
}

// MINIPRO-7: a rating pair written through PutRatingsAtomic is one log
// line: after a clean reopen both records are present, and a torn
// (unterminated) batch line replays NEITHER record instead of half a pair.
func TestMinipro7RatingBatchAtomic(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	host := Rating{UserID: "host", Variant: "standard", Rating: 1662.31, Deviation: 250, Volatility: 0.06, UpdatedAt: now}
	guest := Rating{UserID: "guest", Variant: "standard", Rating: 1350.5, Deviation: 250, Volatility: 0.06, UpdatedAt: now}
	if err := s.PutRatingsAtomic(nil); err != nil {
		t.Fatalf("empty batch: %v", err)
	}
	if err := s.PutRatingsAtomic([]Rating{host, guest}); err != nil {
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
	for _, want := range []Rating{host, guest} {
		got, found, err := reopened.GetRating(want.UserID, want.Variant)
		if err != nil || !found || got.Rating != want.Rating {
			t.Fatalf("batch record lost: %+v found=%v err=%v", got, found, err)
		}
	}

	// Torn batch: append a truncated (unterminated) rating.batch line as a
	// crash mid-write would leave it. Recovery must drop the whole line.
	dir2 := t.TempDir()
	s2, err := Open(dir2)
	if err != nil {
		t.Fatal(err)
	}
	if err := s2.PutUser(User{ID: "u1", Username: "survivor", CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := s2.Close(); err != nil {
		t.Fatal(err)
	}
	torn := `{"kind":"rating.batch","payload":{"ratings":[{"UserID":"host","Variant":"standard","Rating":1662.31},{"UserID":"guest","Variant":"standard","Rating":1350.5}`
	f, err := os.OpenFile(filepath.Join(dir2, eventsFile), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(torn); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	recovered, err := Open(dir2)
	if err != nil {
		t.Fatalf("torn batch tail broke recovery: %v", err)
	}
	defer recovered.Close()
	if _, found, _ := recovered.GetUser("u1"); !found {
		t.Fatal("acknowledged user lost around torn batch")
	}
	if _, found, _ := recovered.GetRating("host", "standard"); found {
		t.Fatal("torn batch partially applied (host)")
	}
	if _, found, _ := recovered.GetRating("guest", "standard"); found {
		t.Fatal("torn batch partially applied (guest)")
	}
}

// MINIPRO-7: a corrupt session-epochs file must surface an error instead of
// silently resetting every revocation epoch to zero. A missing file stays a
// legitimate empty map.
func TestMinipro7EpochsCorruptReturnsError(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	epochs, err := s.GetEpochs()
	if err != nil || len(epochs) != 0 {
		t.Fatalf("missing epochs file: %v %v", epochs, err)
	}
	if err := s.PutEpochs(map[string]uint64{"u1": 3}); err != nil {
		t.Fatal(err)
	}
	epochs, err = s.GetEpochs()
	if err != nil || epochs["u1"] != 3 {
		t.Fatalf("round trip: %v %v", epochs, err)
	}
	if err := os.WriteFile(filepath.Join(dir, epochsFile), []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetEpochs(); err == nil {
		t.Fatal("corrupt epochs file silently reset to zero epochs")
	}
}
