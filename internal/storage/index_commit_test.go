package storage

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestUsernameIndexO1AndReload(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	user := User{ID: "u1", Username: "Alice", CreatedAt: time.Now().UTC()}
	if err := s.PutUser(user); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"alice", "  ALICE  ", "Alice"} {
		got, found, err := s.GetUserByUsername(name)
		if err != nil || !found || got.ID != "u1" {
			t.Fatalf("lookup %q = %+v %v %v", name, got, found, err)
		}
	}
	if _, found, _ := s.GetUserByUsername("bob"); found {
		t.Fatal("unknown username found")
	}
	// Username update: the old key must be removed, the new one indexed.
	updated := user
	updated.Username = "alicia"
	if err := s.PutUser(updated); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := s.GetUserByUsername("alice"); found {
		t.Fatal("stale username index entry survived update")
	}
	if got, found, _ := s.GetUserByUsername("alicia"); !found || got.ID != "u1" {
		t.Fatalf("updated username lookup = %+v %v", got, found)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if got, found, _ := reopened.GetUserByUsername("ALICIA"); !found || got.ID != "u1" {
		t.Fatalf("index not rebuilt on reload: %+v %v", got, found)
	}
}

func TestConcurrentRegistrationsNoLoss(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	const count = 60
	var wg sync.WaitGroup
	errCh := make(chan error, count)
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			name := fmt.Sprintf("user_%03d", i)
			if err := s.PutUser(User{ID: fmt.Sprintf("id-%03d", i), Username: name}); err != nil {
				errCh <- err
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}
	for i := 0; i < count; i++ {
		name := fmt.Sprintf("user_%03d", i)
		got, found, err := s.GetUserByUsername(name)
		if err != nil || !found || got.ID != fmt.Sprintf("id-%03d", i) {
			t.Fatalf("concurrent registration lost %q: %+v %v %v", name, got, found, err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	// Replay the append-only log from scratch to prove no event was lost.
	replayed, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer replayed.Close()
	users, err := replayed.ListUsers()
	if err != nil || len(users) != count {
		t.Fatalf("replayed %d users, want %d (err=%v)", len(users), count, err)
	}
}

func TestConcurrentReadsDuringWrites(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.PutUser(User{ID: "seed", Username: "seed"}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for n := 0; n < 30; n++ {
				if _, found, _ := s.GetUserByUsername("seed"); !found {
					t.Errorf("reader %d lost indexed user", i)
					return
				}
				if err := s.PutSession(Session{Token: fmt.Sprintf("t-%d-%d", i, n), UserID: "seed"}); err != nil {
					t.Errorf("writer %d: %v", i, err)
					return
				}
			}
		}(i)
	}
	wg.Wait()
}

func BenchmarkUsernameLookup(b *testing.B) {
	s, err := Open(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	for i := 0; i < 1000; i++ {
		_ = s.PutUser(User{ID: fmt.Sprintf("u%d", i), Username: fmt.Sprintf("player_%04d", i)})
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _ = s.GetUserByUsername(fmt.Sprintf("player_%04d", i%1000))
	}
}
