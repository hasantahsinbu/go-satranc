package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestWebRouterServesAllPagesAndAssets(t *testing.T) {
	router := NewWebRouter(os.DirFS("../.."))
	routes := []string{
		"/", "/analysis", "/puzzles", "/tournaments", "/editor", "/archive", "/settings", "/endgame", "/account",
		"/index.html", "/analysis.html", "/puzzles.html", "/tournaments.html",
		"/editor.html", "/archive.html", "/settings.html", "/endgame.html", "/account.html",
		"/tv", "/tv.html", "/coordinates", "/coordinates.html", "/studies", "/studies.html",
		"/shared.css", "/shared.js", "/analysis.js", "/endgame.js",
		"/account.js", "/core/dom.js", "/core/api.js", "/core/timers.js", "/core/blindfold.js",
		"/board/render.js", "/pages/analysis.js", "/pages/endgame.js", "/pages/puzzles.js", "/pages/account.js",
		"/pages/tv.js", "/pages/coordinates.js", "/pages/studies.js", "/tv.js", "/coordinates.js", "/studies.js",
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

func TestRemovedStubAssetsReturn404(t *testing.T) {
	router := NewWebRouter(os.DirFS("../.."))
	for _, route := range []string{"/puzzles.js", "/editor.js", "/settings.js"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, route, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: got %d, want 404", route, rec.Code)
		}
	}
}

func TestAccountAndSettingsPagesAreSeparate(t *testing.T) {
	read := func(name string) string {
		data, err := os.ReadFile("../../web/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	account, settings, shell := read("account.html"), read("settings.html"), read("shared-shell.js")
	if !strings.Contains(account, `id="accountPanel"`) || !strings.Contains(account, `id="accountRatings"`) {
		t.Fatal("account page is missing account profile or ratings markup")
	}
	if !strings.Contains(account, `/pages/account.js`) {
		t.Fatal("account page does not load its controller")
	}
	if strings.Contains(settings, `id="accountPanel"`) || strings.Contains(settings, `id="accountRegisterBtn"`) {
		t.Fatal("settings page still contains account controls")
	}
	if !strings.Contains(settings, `id="boardPresets"`) || !strings.Contains(settings, `id="soundPresets"`) {
		t.Fatal("settings page is missing appearance/sound preferences")
	}
	if !strings.Contains(shell, `'/account'`) || !strings.Contains(shell, `id="accountBadge"`) {
		t.Fatal("shared navigation is missing the account link or header badge")
	}
}

func TestEndgamePageLoadsSharedBoardAssets(t *testing.T) {
	read := func(name string) string {
		data, err := os.ReadFile("../../web/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	endgame := read("endgame.html")
	reference := read("analysis.html")
	if !strings.Contains(endgame, `href="/shared.css"`) {
		t.Fatal("endgame.html does not load shared.css")
	}
	scriptTag := regexp.MustCompile(`<script[^>]*\bsrc="([^"]+)"[^>]*></script>`)
	srcs := func(page string) []string {
		var out []string
		for _, m := range scriptTag.FindAllStringSubmatch(page, -1) {
			out = append(out, m[1])
		}
		return out
	}
	want, got := srcs(reference), srcs(endgame)
	if len(want) == 0 || len(got) == 0 {
		t.Fatal("no script tags found")
	}
	shared := want[:len(want)-2]
	if len(got) < len(shared) {
		t.Fatalf("endgame loads %d scripts, want at least %d shared scripts", len(got), len(shared))
	}
	have := make(map[string]bool, len(got))
	for _, src := range got {
		have[src] = true
	}
	for _, src := range shared {
		// Optional shared controllers may be omitted by a page that has no use
		// for them, but every core board asset must still be present.
		if src == "/openings.js" || src == "/core/blindfold.js" {
			continue
		}
		if !have[src] {
			t.Fatalf("endgame is missing shared script %q", src)
		}
	}
	css := read("shared.css")
	if !strings.Contains(css, "#endgameOverlay") {
		t.Fatal("shared.css does not position #endgameOverlay over the board")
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

func TestAccountAssetsAreFreshAndLogoutButtonIsSafe(t *testing.T) {
	router := NewWebRouter(os.DirFS("../.."))
	for _, route := range []string{"/account", "/account.html", "/account.js", "/pages/account.js", "/core/api.js"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, route, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d", route, rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("%s: Cache-Control = %q, want no-store", route, got)
		}
	}
	html, err := os.ReadFile("../../web/account.html")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(html), `id="accountLogoutBtn"`) != 1 {
		t.Fatal("account page must contain exactly one logout button")
	}
	if !strings.Contains(string(html), `id="accountLogoutBtn" type="button"`) {
		t.Fatal("logout button must be type=button")
	}
}

func TestServiceWorkerNeverCachesAPIResponses(t *testing.T) {
	data, err := os.ReadFile("../../web/sw.js")
	if err != nil {
		t.Fatal(err)
	}
	sw := string(data)
	if !strings.Contains(sw, "url.pathname.startsWith('/api/')") {
		t.Fatal("service worker does not bypass /api/ requests")
	}
	if strings.Contains(sw, "'/api/me'") || strings.Contains(sw, "cache.put('/api/") {
		t.Fatal("service worker caches an API response")
	}
	if strings.Contains(sw, "return hit||network") {
		t.Fatal("service worker serves stale JS/CSS from cache before the network")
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
	have := map[string]bool{}
	for _, asset := range manifest.Assets {
		have[asset] = true
	}
	for _, want := range []string{"/", "/puzzles", "/puzzles/create", "/puzzles.json", "/sw.js", "/analysis.html"} {
		if !have[want] {
			t.Errorf("asset manifest missing %q", want)
		}
	}
}
