package realtime

import (
	"io"
	"net/http"
	"runtime"
	"strings"
	"testing"
	"time"
)

type minipro4RoundTripper func(*http.Request) (*http.Response, error)

func (f minipro4RoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestMinipro4AblyTransportCloseStopsGoroutine is the regression test for
// the Ably REST mirror goroutine: it ranged over restQ forever because
// nothing ever closed the channel or stopped the loop, leaking one
// goroutine per Ably transport. Close must join it promptly, stay
// idempotent, and Publish after Close must not panic (local hub delivery
// keeps working; only the external mirror stops).
func TestMinipro4AblyTransportCloseStopsGoroutine(t *testing.T) {
	baseline := runtime.NumGoroutine()
	transport := NewAbly("app.key:secret")
	transport.client = &http.Client{Transport: minipro4RoundTripper(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{}")),
			Header: make(http.Header)}, nil
	})}

	ch, cancel := transport.Subscribe("room1")
	defer cancel()

	transport.Publish("room1", NewEvent("state", "room1", map[string]string{"x": "1"}))
	select {
	case ev := <-ch:
		if ev.Seq != 1 {
			t.Fatalf("seq=%d want 1", ev.Seq)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("local hub delivery broken before Close")
	}

	closed := make(chan struct{})
	go func() {
		defer close(closed)
		transport.Close()
		transport.Close() // idempotent
	}()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("Ably Close did not join the mirror goroutine")
	}

	// Publish after Close: no panic, local delivery still works.
	transport.Publish("room1", NewEvent("state", "room1", map[string]string{"x": "2"}))
	select {
	case ev := <-ch:
		if ev.Seq != 2 {
			t.Fatalf("post-close seq=%d want 2", ev.Seq)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("local hub delivery broken after Close")
	}

	deadline := time.Now().Add(3 * time.Second)
	for runtime.NumGoroutine() > baseline+1 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if n := runtime.NumGoroutine(); n > baseline+1 {
		t.Fatalf("goroutine leak: baseline=%d now=%d", baseline, n)
	}
}
