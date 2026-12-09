package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	pathpkg "path"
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

func TestServiceWorkerFallbackPrecacheCoversEveryRouteAndWebAsset(t *testing.T) {
	data, err := webFS.ReadFile("web/sw.js")
	if err != nil {
		t.Fatal(err)
	}
	sw := string(data)
	for _, route := range []string{
		"/", "/analysis", "/puzzles", "/tournaments", "/editor", "/archive",
		"/settings", "/account", "/endgame", "/lessons", "/explorer", "/leaderboard",
		"/studio", "/articles", "/battle", "/simul", "/openings", "/tv",
		"/coordinates", "/studies", "/variant-maker", "/lan", "/leagues",
		"/scanner", "/report", "/puzzle-studio", "/puzzles/create", "/puzzles.json",
	} {
		if !strings.Contains(sw, "'"+route+"'") {
			t.Errorf("service-worker fallback does not precache route %q", route)
		}
	}
	err = fs.WalkDir(webFS, "web", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		name := strings.TrimPrefix(path, "web/")
		switch strings.ToLower(pathpkg.Ext(name)) {
		case ".html", ".js", ".css", ".json", ".svg", ".ico":
			if !strings.Contains(sw, "'/"+name+"'") {
				t.Errorf("service-worker fallback does not precache /%s", name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestAssetManifestEveryEntryIsServed(t *testing.T) {
	h := newHandler(server.NewManagerWithConfig("internal", ""), webFS)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets-manifest.json", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("manifest status %d: %s", rec.Code, rec.Body.String())
	}
	var manifest struct {
		Hash   string   `json:"hash"`
		Assets []string `json:"assets"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Hash == "" || len(manifest.Assets) < 80 {
		t.Fatalf("incomplete manifest: hash=%q assets=%d", manifest.Hash, len(manifest.Assets))
	}
	for _, asset := range manifest.Assets {
		if !strings.HasPrefix(asset, "/") {
			t.Errorf("manifest asset is not root-relative: %q", asset)
			continue
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, asset, nil))
		if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
			t.Errorf("precache asset %s -> %d (%d bytes)", asset, rec.Code, rec.Body.Len())
		}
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
	fileData, err := webFS.ReadFile("web/manifest.json")
	if err != nil {
		t.Fatalf("embedded manifest file missing: %v", err)
	}
	var fileManifest map[string]any
	if err := json.Unmarshal(fileData, &fileManifest); err != nil {
		t.Fatalf("invalid web/manifest.json: %v", err)
	}
	if fileManifest["display"] != "standalone" {
		t.Fatalf("file manifest display: %+v", fileManifest["display"])
	}
	icons, ok := m["icons"].([]any)
	if !ok || len(icons) == 0 {
		t.Fatal("missing PWA icon")
	}
	icon := icons[0].(map[string]any)
	if !strings.HasPrefix(icon["src"].(string), "data:image/svg+xml,") {
		t.Fatal("icon is not an embedded SVG")
	}
	fileIcons, _ := fileManifest["icons"].([]any)
	if len(fileIcons) < 3 {
		t.Fatalf("manifest file needs file icons, got %d", len(fileIcons))
	}
	for _, raw := range fileIcons[1:] {
		entry, _ := raw.(map[string]any)
		src, _ := entry["src"].(string)
		if !strings.HasPrefix(src, "/icons/") {
			t.Fatalf("unexpected icon source %q", src)
		}
		if _, err := webFS.ReadFile("web" + src); err != nil {
			t.Fatalf("missing embedded icon %s: %v", src, err)
		}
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
		"/openings", "/openings.html", "/battle", "/battle.html", "/simul", "/simul.html",
		"/tv", "/tv.html", "/coordinates", "/coordinates.html", "/studies", "/studies.html",
		"/shared.css", "/shared.js", "/shared-shell.js", "/analysis.js", "/endgame.js",
		"/account.js", "/core/dom.js", "/board/render.js", "/pages/analysis.js", "/pages/endgame.js",
		"/tv.js", "/coordinates.js", "/studies.js", "/core/blindfold.js",
		"/pages/tv.js", "/pages/coordinates.js", "/pages/studies.js",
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

// TestE2E drives a real loopback HTTP server backed by an isolated temporary
// data directory. It never touches the production data dir or the checked-in
// binary, and it proves the page shell, config, game creation and state read
// work together end to end.
func TestE2E(t *testing.T) {
	dir := t.TempDir()
	if !strings.HasPrefix(dir, os.TempDir()) {
		t.Fatalf("E2E data dir %q is not isolated under %q", dir, os.TempDir())
	}
	store, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := server.NewManagerWithConfig("internal", "")
	mgr.SetStore(store)
	srv := httptest.NewServer(newHandler(mgr, webFS))
	defer srv.Close()
	client := srv.Client()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client.Jar = jar

	get := func(path string) (int, string) {
		t.Helper()
		resp, err := client.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, string(body)
	}

	if code, body := get("/"); code != http.StatusOK || !strings.Contains(body, "sharedShell") {
		t.Fatalf("GET / -> %d (shell missing: %v)", code, !strings.Contains(body, "sharedShell"))
	}
	if code, _ := get("/healthz"); code != http.StatusOK {
		t.Fatalf("GET /healthz -> %d", code)
	}
	if code, body := get("/api/config"); code != http.StatusOK || !strings.Contains(body, "transportMode") {
		t.Fatalf("GET /api/config -> %d %s", code, body)
	}

	req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/new",
		bytes.NewBufferString(`{"timeControl":"unlimited","side":"white","difficulty":"easy"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	created, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/new -> %d %s", resp.StatusCode, created)
	}
	var game server.GameResponse
	if err := json.Unmarshal(created, &game); err != nil || !game.OK || game.ID == "" {
		t.Fatalf("bad game response: %v %s", err, created)
	}

	if code, body := get("/api/state?gameId=" + game.ID); code != http.StatusOK ||
		!strings.Contains(body, `"ok":true`) {
		t.Fatalf("GET /api/state -> %d %s", code, body)
	}
	if code, body := get("/api/pgn?gameId=" + game.ID); code != http.StatusOK ||
		!strings.Contains(body, "pgn") {
		t.Fatalf("GET /api/pgn -> %d %s", code, body)
	}
}

func TestEmbeddedServiceWorker(t *testing.T) {
	data, err := webFS.ReadFile("web/sw.js")
	if err != nil {
		t.Fatalf("sw.js not embedded: %v", err)
	}
	sw := string(data)
	for _, token := range []string{"install", "activate", "fetch", "/api/", "assets-manifest.json", "url.pathname", "Promise.all(assets.map", "precache asset failed", "safePut"} {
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
