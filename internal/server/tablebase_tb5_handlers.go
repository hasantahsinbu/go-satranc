package server

import (
	"context"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/ai/tb5"
)

var tb5GenerateMu sync.Mutex

// HandleTB5Status exposes the table manifest without payloads or secrets.
func HandleTB5Status(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, APIError{Error: "method not allowed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "dir": tb5.TablebaseDir(),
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
	if token == "" || r.Header.Get("X-TB5-Token") != token {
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
		mats = append(mats, tb5.Material(strings.TrimSpace(name)))
	}
	if len(mats) == 0 {
		mats = tb5.Materials()
	}
	tb5GenerateMu.Lock()
	defer tb5GenerateMu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		_, _ = tb5.Generate(ctx, tb5.Config{Materials: mats, Verify: req.Verify, Force: req.Force})
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{"ok": true, "started": true, "materials": mats})
}
