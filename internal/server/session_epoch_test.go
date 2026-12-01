package server

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"go-satranc/internal/storage"
)

// TestSessionEpochConcurrentStress is a deterministic replacement for the
// unavailable race detector: Go's runtime aborts the process on concurrent
// map access even with CGO disabled. 120 goroutines hammer Issue/RevokeAll/
// Validate for two seconds; the old unsynchronised epoch read crashed here.
func TestSessionEpochConcurrentStress(t *testing.T) {
	sm := NewSessionManager(nil)
	deadline := time.Now().Add(2 * time.Second)
	var wg sync.WaitGroup
	errCh := make(chan string, 16)
	for i := 0; i < 120; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			user := fmt.Sprintf("stress-user-%d", id%9)
			mine := make([]string, 0, 8)
			for time.Now().Before(deadline) {
				switch id % 3 {
				case 0:
					sess, err := sm.Issue(user, "")
					if err != nil {
						select {
						case errCh <- err.Error():
						default:
						}
						return
					}
					mine = append(mine, sess.Token)
					if len(mine) > 8 {
						mine = mine[1:]
					}
				case 1:
					sm.RevokeAll(user)
				default:
					for _, token := range mine {
						sm.Validate(token)
					}
				}
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for msg := range errCh {
		t.Fatalf("issue failed under stress: %s", msg)
	}
}

// TestSessionEpochPersistsAcrossRestart proves revocation epochs survive a
// store reload; sessions issued before the revocation stay invalid.
func TestSessionEpochPersistsAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	sm := NewSessionManager(store)
	first, err := sm.Issue("alice", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := sm.Validate(first.Token); !ok {
		t.Fatal("fresh session rejected")
	}
	sm.RevokeAll("alice")
	if _, ok := sm.Validate(first.Token); ok {
		t.Fatal("revoked session still valid")
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	restored := NewSessionManager(reopened)
	if got := restored.epochOf("alice"); got != 1 {
		t.Fatalf("epoch after restart = %d, want 1", got)
	}
	if _, ok := restored.Validate(first.Token); ok {
		t.Fatal("revoked session revived after restart")
	}
	second, err := restored.Issue("alice", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := restored.Validate(second.Token); !ok {
		t.Fatal("new session after restart rejected")
	}
}
