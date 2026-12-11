package main

import (
	"context"
	"testing"
	"time"

	"go-satranc/internal/server"
)

// TestMinipro4StartBackgroundStopsOnCancel proves every periodic worker
// owned by startBackground (seat sweeper, clock ticker, room janitor,
// league settler) exits when the server context is cancelled, and that
// the done channel closes within a bounded time. This is the goroutine
// half of the graceful-shutdown contract; the HTTP drain half is covered
// by TestMinipro4GracefulShutdownIntegration in internal/server.
func TestMinipro4StartBackgroundStopsOnCancel(t *testing.T) {
	mgr := server.NewManagerWithConfig("internal", "")
	ctx, cancel := context.WithCancel(context.Background())
	done := startBackground(ctx, mgr)

	// Let the workers start, then cancel like runServer does.
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("startBackground workers did not stop after cancel")
	}
	// A second cancel must be harmless and the channel stays closed.
	cancel()
	select {
	case <-done:
	default:
		t.Fatal("done channel reopened")
	}
}
