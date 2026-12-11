package server

import (
	"context"
	"crypto/subtle"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/ai/tb5"
)

// tb5Jobs owns at most one background generation. A process-wide context and
// WaitGroup let shutdown join the writer before the process exits.
var tb5Jobs = struct {
	mu      sync.Mutex
	running bool
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}{}

// StopTB5Generation cancels and joins a background generation. It is safe to
// call more than once.
func StopTB5Generation() {
	tb5Jobs.mu.Lock()
	cancel := tb5Jobs.cancel
	tb5Jobs.cancel = nil
	tb5Jobs.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	tb5Jobs.wg.Wait()
}

// HandleTB5Status exposes the table manifest without payloads or secrets.
func HandleTB5Status(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, APIError{Error: "method not allowed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "dir": filepath.Base(tb5.TablebaseDir()),
		"materials": tb5.Materials(), "entries": tb5.ManifestStats()})
}

// HandleTB5Generate is a loopback-only administrative trigger. The CLI is the
// preferred path; this endpoint requires the local operator token and never
// blocks the request on the full generation.
func HandleTB5Generate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, APIError{Error: "method not allowed"})
		return
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		writeJSON(w, http.StatusForbidden, APIError{Error: "local operator only"})
		return
	}
	token := strings.TrimSpace(os.Getenv("GO_SATRANC_TB5_TOKEN"))
	if token == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-TB5-Token")), []byte(token)) != 1 {
		writeJSON(w, http.StatusForbidden, APIError{Error: "local operator token required"})
		return
	}
	var req struct {
		Materials []string `json:"materials"`
		Verify    bool     `json:"verify"`
		Force     bool     `json:"force"`
	}
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid JSON"})
		return
	}
	mats := []tb5.Material{}
	for _, name := range req.Materials {
		name = strings.TrimSpace(name)
		if !tb5.IsMaterial(name) {
			writeJSON(w, http.StatusBadRequest, APIError{Error: "unknown material " + name})
			return
		}
		mats = append(mats, tb5.Material(name))
	}
	if len(mats) == 0 {
		mats = tb5.Materials()
	}
	tb5Jobs.mu.Lock()
	if tb5Jobs.running {
		tb5Jobs.mu.Unlock()
		writeJSON(w, http.StatusConflict, APIError{Error: "generation already running"})
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	tb5Jobs.running = true
	tb5Jobs.cancel = cancel
	tb5Jobs.wg.Add(1)
	tb5Jobs.mu.Unlock()
	go func() {
		defer tb5Jobs.wg.Done()
		defer cancel()
		_, runErr := tb5.Generate(ctx, tb5.Config{Materials: mats, Verify: req.Verify, Force: req.Force})
		tb5Jobs.mu.Lock()
		tb5Jobs.running = false
		tb5Jobs.cancel = nil
		tb5Jobs.mu.Unlock()
		if runErr != nil && !errors.Is(runErr, context.Canceled) && !errors.Is(runErr, context.DeadlineExceeded) {
			// The status endpoint and manifest remain authoritative; no secret
			// or payload is logged.
			Audit("system", "tb5.generate.failed", map[string]any{"materials": mats})
		}
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{"ok": true, "started": true, "materials": mats})
}
