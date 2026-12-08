package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestEvaluatorSubmitAfterStopDoesNotLeak(t *testing.T) {
	mgr := newTestManager()
	g, _ := mgr.Create(Settings{TimeControl: "unlimited", Side: "white", Difficulty: "easy"})
	e := newEvaluator(1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	g.mu.Lock()
	g.evalPending = true
	g.evalGen = 7
	g.mu.Unlock()
	e.Submit(evalJob{game: g, gen: 7, pos: g.pos, fen: g.pos.FEN(), ctx: ctx, cancel: cancel})
	e.Stop()
	// A submission after Stop must be abandoned, not queued.
	lateCtx, lateCancel := context.WithCancel(context.Background())
	defer lateCancel()
	e.Submit(evalJob{game: g, gen: 7, pos: g.pos, fen: g.pos.FEN(), ctx: lateCtx, cancel: lateCancel})
	g.mu.Lock()
	pending := g.evalPending
	g.mu.Unlock()
	if pending {
		t.Fatal("late evaluator submission left the game pending")
	}
	e.Stop() // idempotent
}

func TestAPIRateStrictCoversPhase10Routes(t *testing.T) {
	for _, path := range []string{
		"/api/variant/create", "/api/variant-game/new", "/api/scanner/classify",
		"/api/leagues/join", "/api/quests/claim", "/api/puzzle-studio/publish",
		"/api/cluster/status", "/api/tablebase/tb5/generate",
	} {
		if !apiRateStrict(path) {
			t.Errorf("strict rate limit missing %s", path)
		}
	}
	if apiRateStrict("/api/state") {
		t.Error("normal read route unexpectedly strict")
	}
}

func TestSSEPrepareRejectsNonFlusher(t *testing.T) {
	rec := &nonFlusherWriter{}
	if _, ok := ssePrepare(rec); ok {
		t.Fatal("non-flusher accepted")
	}
}

type nonFlusherWriter struct{ header map[string][]string }

func (n *nonFlusherWriter) Header() http.Header {
	if n.header == nil {
		n.header = map[string][]string{}
	}
	return n.header
}
func (n *nonFlusherWriter) Write(p []byte) (int, error) { return len(p), nil }
func (n *nonFlusherWriter) WriteHeader(int)             {}

func TestArenaRecordResultPublishesOutsideLock(t *testing.T) {
	mgr := newTestManager()
	a, err := mgr.Arenas().Create(ArenaRequest{Name: "lock test", DurationMinutes: 15, IsPublic: true})
	if err != nil {
		t.Skipf("arena create signature changed: %v", err)
	}
	if a == nil {
		t.Skip("arena create returned nil")
	}
	// The regression is structural: RecordResult must return promptly even
	// when the transport is a no-op and no store is attached. A timeout here
	// catches a future lock-held broadcast/persist reintroduction.
	done := make(chan struct{})
	go func() { mgr.Arenas().RecordResult(a, &arenaPairing{}, 0, "test"); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("RecordResult blocked on lock-held work")
	}
}

func TestP10EndpointAdversarialMatrix(t *testing.T) {
	h := APIHandler(newTestManager())
	paths := []string{
		"/api/variant/validate", "/api/variant/create", "/api/variant/get?id=../../etc/passwd",
		"/api/variants", "/api/variant/delete", "/api/variant/encode", "/api/variant/decode",
		"/api/variant-game/new", "/api/variant-game/move", "/api/variant-game/state?gameId=../../",
		"/api/cluster/status", "/api/cluster/jobs", "/api/lan/peers", "/api/lan/status",
		"/api/coach/report", "/api/scanner/classify", "/api/leagues/me", "/api/leagues/standings?tier=-1",
		"/api/leagues/join", "/api/leagues/history", "/api/leagues/config", "/api/quests/today",
		"/api/quests/claim", "/api/puzzle-studio/validate", "/api/puzzle-studio/publish",
		"/api/puzzle-studio/mine", "/api/puzzle-studio/get?id=../", "/api/puzzle-studio/delete",
		"/api/tablebase/tb5/status", "/api/tablebase/tb5/generate",
	}
	methods := []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions, http.MethodHead}
	bodies := []string{"", "{}", "null", "[]", `{"x":`, `{"a":1}{"b":2}`, "\x00\xff"}
	for _, path := range paths {
		for _, method := range methods {
			for _, body := range bodies {
				var req *http.Request
				if body == "" {
					req = httptest.NewRequest(method, path, nil)
				} else {
					req = httptest.NewRequest(method, path, strings.NewReader(body))
					req.Header.Set("Content-Type", "application/json")
				}
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				if rec.Code >= 500 && rec.Code != http.StatusServiceUnavailable && rec.Code != http.StatusRequestTimeout {
					t.Fatalf("%s %s body=%q -> %d: %s", method, path, body, rec.Code, rec.Body.String())
				}
				text := rec.Body.String()
				if strings.Contains(text, "goroutine ") || strings.Contains(text, "panic:") || strings.Contains(text, "stack trace") {
					t.Fatalf("%s %s leaked a stack trace", method, path)
				}
			}
		}
	}
	// Oversized body on new mutating routes.
	big := strings.Repeat("A", MaxRequestBodySize+1)
	for _, path := range []string{"/api/variant/create", "/api/coach/report", "/api/puzzle-studio/publish", "/api/quests/claim"} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(big))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest && rec.Code != http.StatusRequestEntityTooLarge && rec.Code != http.StatusUnauthorized && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("oversized %s -> %d", path, rec.Code)
		}
	}
}
