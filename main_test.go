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
	"go-satranc/internal/storage"
)

func TestServerTimeouts(t *testing.T) {
	srv := newHTTPServer(":0", http.NewServeMux())
	if srv.ReadHeaderTimeout <= 0 || srv.ReadTimeout <= 0 || srv.IdleTimeout <= 0 {
		t.Fatalf("missing request timeouts: %+v", srv)
	}
	if srv.MaxHeaderBytes <= 0 {
		t.Fatalf("missing MaxHeaderBytes: %+v", srv)
	}
	// SSE needs an open write window; a bounded WriteTimeout would drop streams.
	if srv.WriteTimeout != 0 {
		t.Fatalf("WriteTimeout = %s, want 0 for long-lived SSE", srv.WriteTimeout)
	}
}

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

func TestReleaseHTTPSmoke(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := server.NewManagerWithConfig("internal", "")
	mgr.SetStore(store)
	h := newHandler(mgr, webFS)
	routes := []string{
		"/", "/index.html", "/analysis", "/analysis.html", "/puzzles", "/puzzles.html",
		"/tournaments", "/tournaments.html", "/editor", "/editor.html",
		"/archive", "/archive.html", "/settings", "/settings.html", "/endgame", "/endgame.html",
		"/shared.css", "/shared.js", "/shared-shell.js", "/analysis.js", "/endgame.js",
		"/account.js", "/core/dom.js", "/board/render.js", "/pages/analysis.js", "/pages/endgame.js",
		"/sw.js", "/puzzles.json", "/manifest.json", "/assets-manifest.json",
		"/api/config", "/api/ratings?username=nobody", "/api/endgame/drills?variant=koth",
		"/healthz", "/api/metrics",
	}
	for _, path := range routes {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			if strings.HasPrefix(path, "/api/ratings") && rec.Code == http.StatusNotFound {
				continue
			}
			t.Errorf("GET %s -> %d: %s", path, rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Content-Security-Policy") == "" {
			t.Errorf("GET %s: missing security headers", path)
		}
	}
	postRoutes := []string{
		"/api/new", "/api/analyze/mistakes", "/api/analyze/position",
		"/api/auth/register", "/api/auth/login", "/api/auth/me", "/api/auth/logout",
		"/api/endgame/verify", "/api/matchmaking/join", "/api/matchmaking/poll", "/api/matchmaking/leave",
	}
	for _, path := range postRoutes {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusMethodNotAllowed || strings.TrimSpace(rec.Body.String()) == "404 page not found" {
			t.Errorf("POST %s -> %d: route missing", path, rec.Code)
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
