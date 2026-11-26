package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestWebRouterServesAllPagesAndAssets(t *testing.T) {
	router := NewWebRouter(os.DirFS("../.."))
	routes := []string{
		"/", "/analysis", "/puzzles", "/tournaments", "/editor", "/archive", "/settings", "/endgame",
		"/index.html", "/analysis.html", "/puzzles.html", "/tournaments.html",
		"/editor.html", "/archive.html", "/settings.html", "/endgame.html",
		"/shared.css", "/shared.js", "/analysis.js", "/puzzles.js", "/editor.js", "/settings.js", "/endgame.js",
		"/account.js", "/core/dom.js", "/core/api.js", "/core/timers.js",
		"/board/render.js", "/pages/analysis.js", "/pages/endgame.js", "/pages/puzzles.js",
	}
	for _, route := range routes {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, route, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s: got %d, want 200", route, rec.Code)
		}
		if rec.Body.Len() == 0 {
			t.Errorf("%s: empty body", route)
		}
	}
}

func TestWebRouterMIMEAnd404(t *testing.T) {
	router := NewWebRouter(os.DirFS("../.."))
	cases := map[string]string{
		"/":           "text/html; charset=utf-8",
		"/shared.css": "text/css; charset=utf-8",
		"/shared.js":  "application/javascript; charset=utf-8",
	}
	for route, want := range cases {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, route, nil))
		if got := rec.Header().Get("Content-Type"); got != want {
			t.Errorf("%s: content-type %q, want %q", route, got, want)
		}
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing.html", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing asset: got %d, want 404", rec.Code)
	}
}

func TestAssetManifestRoute(t *testing.T) {
	router := NewWebRouter(os.DirFS("../.."))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets-manifest.json", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var manifest struct {
		Hash   string   `json:"hash"`
		Assets []string `json:"assets"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.Hash) < 8 || len(manifest.Assets) == 0 {
		t.Fatalf("bad manifest: %s", rec.Body.String())
	}
}
