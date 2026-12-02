package server

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"go-satranc/internal/storage"
)

func TestAuditChallengeMemoryPressureEvictsOnlyOldest(t *testing.T) {
	challengeReplayMu.Lock()
	previous := challengeUsed
	challengeUsed = make(map[string]time.Time)
	challengeReplayMu.Unlock()
	defer func() {
		challengeReplayMu.Lock()
		challengeUsed = previous
		challengeReplayMu.Unlock()
	}()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for i := 0; i < 1025; i++ {
		if err := markChallengeMemory(fmt.Sprintf("code-%d", i), now.Add(time.Duration(i+1)*time.Second), now); err != nil {
			t.Fatal(err)
		}
	}
	challengeReplayMu.Lock()
	defer challengeReplayMu.Unlock()
	if len(challengeUsed) != 1024 {
		t.Fatalf("cache size = %d, want bounded 1024", len(challengeUsed))
	}
	if _, found := challengeUsed["code-0"]; found {
		t.Fatal("earliest-expiring entry was not evicted")
	}
	for _, code := range []string{"code-1", "code-512", "code-1024"} {
		if _, found := challengeUsed[code]; !found {
			t.Fatalf("unrelated replay entry %s was cleared", code)
		}
	}
}

func TestAuditSignedChallengeReplaySurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	key := []byte("audit-challenge-key")
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	code, err := ChallengeEncode(ChallengePayload{Version: challengeVersion, Nonce: "once", ExpiresAt: now.Add(time.Hour).Unix()}, key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ChallengeDecodeWithStore(code, key, now, store); err != nil {
		t.Fatal(err)
	}
	if _, err := ChallengeDecodeWithStore(code, key, now, store); !errors.Is(err, ErrChallengeReplay) {
		t.Fatalf("second use = %v, want replay rejection", err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if _, err := ChallengeDecodeWithStore(code, key, now, reopened); !errors.Is(err, ErrChallengeReplay) {
		t.Fatalf("restart replay = %v, want replay rejection", err)
	}
}
