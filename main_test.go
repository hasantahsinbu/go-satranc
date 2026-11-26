package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-satranc/internal/server"
)

func TestEmbeddedManifest(t *testing.T) {
	var m map[string]any
	if err := json.Unmarshal([]byte(manifestJSON), &m); err != nil {
		t.Fatalf("invalid manifest JSON: %v", err)
	}
	if m["display"] != "standalone" || m["theme_color"] == nil || m["background_color"] == nil {
		t.Fatalf("missing PWA fields: %+v", m)
	}
	icons, ok := m["icons"].([]any)
	if !ok || len(icons) == 0 {
		t.Fatal("missing PWA icon")
	}
	icon := icons[0].(map[string]any)
	if !strings.HasPrefix(icon["src"].(string), "data:image/svg+xml,") {
		t.Fatal("icon is not an embedded SVG")
	}
}

func TestSecurityHeadersOnEmbeddedPages(t *testing.T) {
	h := newHandler(server.NewManagerWithConfig("internal", ""), webFS)
	for _, path := range []string{
		"/", "/analysis", "/puzzles", "/tournaments", "/editor", "/archive", "/settings", "/endgame",
		"/sw.js", "/shared.css", "/shared.js", "/analysis.js", "/endgame.js", "/api/config",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status %d", path, rec.Code)
		}
		if rec.Header().Get("Content-Security-Policy") == "" {
			t.Errorf("%s: missing CSP", path)
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: missing X-Content-Type-Options", path)
		}
		if strings.HasSuffix(path, ".js") && !strings.Contains(rec.Header().Get("Content-Type"), "javascript") {
			t.Errorf("%s: script content type changed: %s", path, rec.Header().Get("Content-Type"))
		}
	}
}

func TestBackgroundWorkersStopOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := startBackground(ctx, server.NewManagerWithConfig("internal", ""))
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("background workers did not stop after context cancellation")
	}
}

func TestEmbeddedServiceWorker(t *testing.T) {
	data, err := webFS.ReadFile("web/sw.js")
	if err != nil {
		t.Fatalf("sw.js not embedded: %v", err)
	}
	sw := string(data)
	for _, token := range []string{"install", "activate", "fetch", "/api/", "assets-manifest.json", "url.pathname", "allSettled", "safePut"} {
		if !strings.Contains(sw, token) {
			t.Fatalf("service worker missing %q", token)
		}
	}
	for _, route := range []string{"/analysis", "/puzzles", "/tournaments", "/editor", "/archive", "/settings", "/endgame", "/shared.css", "/shared.js", "/analysis.js", "/endgame.js"} {
		if !strings.Contains(sw, "'"+route+"'") {
			t.Fatalf("service worker does not precache %q", route)
		}
	}
}
