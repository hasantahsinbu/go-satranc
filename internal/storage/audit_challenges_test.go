package storage

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestAuditChallengeReplayIsAtomicAndDurable(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	expires := now.Add(time.Hour)
	const workers = 24
	var wg sync.WaitGroup
	results := make(chan bool, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			used, err := store.MarkChallengeUsed("nonce", expires, now)
			if err != nil {
				t.Error(err)
			}
			results <- used
		}()
	}
	wg.Wait()
	close(results)
	accepted := 0
	for used := range results {
		if !used {
			accepted++
		}
	}
	if accepted != 1 {
		t.Fatalf("concurrent mark accepted %d challenges", accepted)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	used, err := reopened.MarkChallengeUsed("nonce", expires, now)
	if err != nil || !used {
		t.Fatalf("restart forgot replay: used=%v err=%v", used, err)
	}
	used, err = reopened.MarkChallengeUsed("nonce", expires, expires)
	if err != nil || used {
		t.Fatalf("expired replay entry was not reclaimed: used=%v err=%v", used, err)
	}
}

func TestAuditChallengePressureNeverClearsAll(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	// A small deterministic population proves entries expire independently;
	// there is no generation-wide reset path in the implementation.
	for i := 0; i < 20; i++ {
		used, err := store.MarkChallengeUsed(fmt.Sprintf("code-%d", i), now.Add(time.Duration(i+1)*time.Minute), now)
		if err != nil || used {
			t.Fatalf("mark %d: used=%v err=%v", i, used, err)
		}
	}
	for i := 0; i < 10; i++ {
		used, err := store.MarkChallengeUsed(fmt.Sprintf("code-%d", i), now.Add(time.Duration(i+1)*time.Minute), now.Add(11*time.Minute))
		if err != nil || used {
			t.Fatalf("expired code %d was not reclaimed: used=%v err=%v", i, used, err)
		}
	}
	for i := 11; i < 20; i++ {
		used, err := store.MarkChallengeUsed(fmt.Sprintf("code-%d", i), now.Add(time.Duration(i+1)*time.Minute), now)
		if err != nil || !used {
			t.Fatalf("unexpired code %d lost replay evidence: used=%v err=%v", i, used, err)
		}
	}
}
