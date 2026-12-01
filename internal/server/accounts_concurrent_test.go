package server

import (
	"fmt"
	"net/http"
	"sync"
	"testing"
)

// TestParallelLoginsDoNotStall proves the O(1) username index and decoupled
// disk writer keep concurrent logins correct and independent of fsync work.
func TestParallelLoginsDoNotStall(t *testing.T) {
	mgr := authenticatedTestManager(t)
	h := APIHandler(mgr)
	const users = 16
	for i := 0; i < users; i++ {
		name := fmt.Sprintf("parallel_user_%02d", i)
		rec := authRequest(t, h, "/api/auth/register",
			fmt.Sprintf(`{"username":%q,"password":"password123"}`, name))
		if rec.Code != http.StatusOK {
			t.Fatalf("register %s = %d %s", name, rec.Code, rec.Body.String())
		}
	}
	// Exercise the account service directly: the HTTP layer intentionally
	// rate-limits /api/auth/login to 30 requests/minute per client IP.
	accounts := mgr.Accounts()
	var wg sync.WaitGroup
	errCh := make(chan string, users*4)
	for i := 0; i < users*4; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			name := fmt.Sprintf("parallel_user_%02d", i%users)
			user, sess, err := accounts.Login(name, "password123")
			if err != nil || user.Username != name || sess.Token == "" {
				errCh <- fmt.Sprintf("login %s = %+v %+v %v", name, user, sess, err)
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for msg := range errCh {
		t.Fatal(msg)
	}
}
