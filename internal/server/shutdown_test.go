package server

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

// TestShutdownEvaluator drains a local pool without touching the process-wide
// evaluator, so other tests keep their worker pool. Stop is idempotent and
// abandoned jobs clear the game's pending flag.
func TestShutdownEvaluator(t *testing.T) {
	e := newEvaluator(1)
	g := newGame("eval-shutdown", Settings{TimeControl: "unlimited", Side: "white", Difficulty: "easy"})
	ctx, cancel := context.WithCancel(context.Background())
	g.mu.Lock()
	g.evalGen++
	g.evalPending = true
	g.mu.Unlock()
	e.Submit(evalJob{game: g, gen: g.evalGen, pos: g.pos.Clone(), fen: g.pos.FEN(), ctx: ctx, cancel: cancel})

	stopped := make(chan struct{})
	go func() {
		e.Stop()
		e.Stop() // idempotent
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("evaluator did not stop")
	}
	g.mu.Lock()
	pending := g.evalPending
	g.mu.Unlock()
	if pending {
		t.Fatal("abandoned evaluation left the game pending")
	}
}

// TestShutdownLateCallbacks cancels in-flight AI work and asserts the stale
// callback cannot apply a move after the game generation advances.
func TestShutdownLateCallbacks(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	// Start from a complex position at the slowest level so the search is
	// still provably in flight when it is cancelled. A mate-in-one at "hard"
	// could finish before the cancellation and made this test load-sensitive.
	created := postJSON(t, h, "/api/new",
		`{"fen":"r1bqkbnr/pppp1ppp/2n5/4p3/4P3/5N2/PPPP1PPP/RNBQKB1R w KQkq - 2 3","variant":"threecheck","timeControl":"3+0","baseSeconds":180,"side":"black","difficulty":"10"}`)
	var game GameResponse
	if err := json.Unmarshal(created.Body.Bytes(), &game); err != nil || !game.OK {
		t.Fatalf("create: %v %s", err, created.Body.String())
	}
	g, ok := mgr.Get(game.ID)
	if !ok {
		t.Fatal("game not found")
	}
	g.mu.Lock()
	g.maybeStartAI()
	g.mu.Unlock()
	mgr.CancelAISearches()
	time.Sleep(150 * time.Millisecond)

	g.mu.Lock()
	plys := len(g.history)
	over := g.result.Over
	g.mu.Unlock()
	if plys != 0 || over {
		t.Fatalf("late callback applied a move: plies=%d over=%v", plys, over)
	}
}

// TestShutdownFlushPersistsGames verifies a shutdown flush makes acknowledged
// game writes recoverable from a fresh store handle.
func TestShutdownFlushPersistsGames(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := NewManagerWithConfig("internal", "")
	mgr.SetStore(store)
	h := APIHandler(mgr)
	created := postJSON(t, h, "/api/new", `{"timeControl":"unlimited","side":"white","difficulty":"easy"}`)
	var game GameResponse
	if err := json.Unmarshal(created.Body.Bytes(), &game); err != nil || !game.OK {
		t.Fatalf("create: %v %s", err, created.Body.String())
	}
	moved := postJSON(t, h, "/api/move", `{"gameId":"`+game.ID+`","from":"e2","to":"e4"}`)
	if !strings.Contains(moved.Body.String(), `"ok":true`) {
		t.Fatalf("move: %s", moved.Body.String())
	}
	mgr.CancelAISearches()
	if err := mgr.Flush(); err != nil {
		t.Fatal(err)
	}

	reopened, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	restored := NewManagerWithConfig("internal", "")
	restored.SetStore(reopened)
	if err := restored.RestoreGames(); err != nil {
		t.Fatal(err)
	}
	g, ok := restored.Get(game.ID)
	if !ok {
		t.Fatal("game lost after shutdown flush")
	}
	g.mu.Lock()
	plys := len(g.history)
	g.mu.Unlock()
	if plys == 0 {
		t.Fatal("flushed game lost its acknowledged move")
	}
}

// TestShutdownSSEDrain closes an httptest server with an open SSE connection
// and asserts the stream is released rather than leaking the handler goroutine.
func TestShutdownSSEDrain(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	room, hostID := mgr.Rooms().CreateWithVisibility(
		Settings{TimeControl: "3+0", BaseSeconds: 180}, chess.White, true)
	_ = hostID
	srv := httptest.NewServer(APIHandler(mgr))
	defer srv.Close()

	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(srv.URL + "/api/room/events?roomId=" + room.ID)
	if err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(resp.Body)
	first, err := reader.ReadString('\n')
	if err != nil || (!strings.HasPrefix(first, ":") && !strings.HasPrefix(first, "event:")) {
		t.Fatalf("first SSE frame = %q (%v)", first, err)
	}
	srv.Close()
	done := make(chan struct{})
	go func() {
		buf := make([]byte, 128)
		_, _ = resp.Body.Read(buf)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		resp.Body.Close()
		t.Fatal("SSE connection did not drain on shutdown")
	}
}
