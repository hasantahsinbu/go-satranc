package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"sort"
	"strings"

	"go-satranc/internal/ai"
)

// pageRoutes maps clean URLs and their .html aliases to embedded file names.
var webAssetFiles = []string{
	"index.html", "analysis.html", "puzzles.html", "tournaments.html",
	"editor.html", "archive.html", "settings.html", "endgame.html", "account.html",
	"lessons.html", "explorer.html", "leaderboard.html", "studio.html", "articles.html", "battle.html", "simul.html", "openings.html", "favicon.ico", "shared.css", "shared.js",
	"shared-shell.js", "analysis.js", "endgame.js", "account.js", "review.js", "openings.js", "charts.js", "sharing.js", "sw.js", "battle.js", "simul.js", "opening-drill.js", "manifest.json", "icons/icon-192.svg", "icons/icon-512.svg",
	"tv.html", "tv.js", "coordinates.html", "coordinates.js", "studies.html", "studies.js", "core/blindfold.js",
	"board/render.js", "core/dom.js", "core/api.js",
	"core/storage.js", "core/events.js", "core/notifier.js", "core/timers.js", "core/difficulty.js",
	"pages/play.js", "pages/puzzles.js", "pages/tournaments.js", "pages/editor.js",
	"pages/archive.js", "pages/settings.js", "pages/analysis.js", "pages/endgame.js", "pages/account.js",
	"pages/lessons.js", "pages/explorer.js", "pages/leaderboard.js", "pages/studio.js", "pages/articles.js", "pages/battle.js", "pages/simul.js", "pages/openings.js", "pages/export.js",
	"pages/tv.js", "pages/coordinates.js", "pages/studies.js",
	"variant-maker.html", "pages/variant-maker.js", "board/custom.js", "p10-variant.css",
	"lan.html", "pages/lan.js", "p10-lan.css",
	"leagues.html", "pages/leagues.js", "puzzle-studio.html", "pages/puzzle-studio.js", "p10-leagues.css",
	"scanner.html", "pages/scanner.js", "p10-scanner.css",
	"report.html", "pages/report.js", "p10-report.css",
	"core/voice.js", "repertoire.js", "study.js", "tactics.js",
}

func assetManifest(fsys fs.FS) (map[string]any, error) {
	h := sha256.New()
	assets := make([]string, 0, len(webAssetFiles)+len(pageRoutes)+1)
	seen := make(map[string]bool, len(webAssetFiles)+len(pageRoutes)+1)
	add := func(path string) {
		if seen[path] {
			return
		}
		seen[path] = true
		assets = append(assets, path)
		_, _ = h.Write([]byte(path))
		_, _ = h.Write([]byte{0})
	}
	for _, name := range webAssetFiles {
		data, err := fs.ReadFile(fsys, "web/"+name)
		if err != nil {
			return nil, fmt.Errorf("asset %s: %w", name, err)
		}
		add("/" + name)
		_, _ = h.Write(data)
	}
	// Clean page URLs are precached alongside their .html files. Without the
	// aliases an offline navigation to e.g. /puzzles/create has no cache hit.
	routes := make([]string, 0, len(pageRoutes))
	for route := range pageRoutes {
		routes = append(routes, route)
	}
	sort.Strings(routes)
	for _, route := range routes {
		add(route)
	}
	// /puzzles.json is generated from the embedded puzzle bank rather than
	// read from web/. Hash its exact bytes so a bank change also rotates the
	// service-worker cache.
	puzzleData, err := json.Marshal(ai.Puzzles)
	if err != nil {
		return nil, err
	}
	add("/puzzles.json")
	_, _ = h.Write(puzzleData)
	digest := hex.EncodeToString(h.Sum(nil))
	if len(digest) > 16 {
		digest = digest[:16]
	}
	return map[string]any{"hash": digest, "assets": assets}, nil
}

var pageRoutes = map[string]string{
	"/":                   "index.html",
	"/index.html":         "index.html",
	"/analysis":           "analysis.html",
	"/analysis.html":      "analysis.html",
	"/puzzles":            "puzzles.html",
	"/puzzles.html":       "puzzles.html",
	"/tournaments":        "tournaments.html",
	"/tournaments.html":   "tournaments.html",
	"/editor":             "editor.html",
	"/editor.html":        "editor.html",
	"/archive":            "archive.html",
	"/archive.html":       "archive.html",
	"/settings":           "settings.html",
	"/settings.html":      "settings.html",
	"/account":            "account.html",
	"/account.html":       "account.html",
	"/endgame":            "endgame.html",
	"/endgame.html":       "endgame.html",
	"/lessons":            "lessons.html",
	"/lessons.html":       "lessons.html",
	"/explorer":           "explorer.html",
	"/explorer.html":      "explorer.html",
	"/leaderboard":        "leaderboard.html",
	"/leaderboard.html":   "leaderboard.html",
	"/studio":             "studio.html",
	"/studio.html":        "studio.html",
	"/articles":           "articles.html",
	"/articles.html":      "articles.html",
	"/articles/new":       "articles.html",
	"/battle":             "battle.html",
	"/battle.html":        "battle.html",
	"/simul":              "simul.html",
	"/simul.html":         "simul.html",
	"/openings":           "openings.html",
	"/openings.html":      "openings.html",
	"/tv":                 "tv.html",
	"/tv.html":            "tv.html",
	"/coordinates":        "coordinates.html",
	"/coordinates.html":   "coordinates.html",
	"/studies":            "studies.html",
	"/studies.html":       "studies.html",
	"/variant-maker":      "variant-maker.html",
	"/variant-maker.html": "variant-maker.html",
	"/lan":                "lan.html",
	"/lan.html":           "lan.html",
	"/leagues":            "leagues.html",
	"/leagues.html":       "leagues.html",
	"/scanner":            "scanner.html",
	"/scanner.html":       "scanner.html",
	"/report":             "report.html",
	"/report.html":        "report.html",
	"/puzzle-studio":      "puzzle-studio.html",
	"/puzzle-studio.html": "puzzle-studio.html",
	"/puzzles/create":     "puzzle-studio.html",
}

// NewWebRouter serves the embedded web/ directory. The caller provides the
// embed.FS (or an os.DirFS in tests); fs.Sub roots it at web/ so every page
// and asset is read with a plain relative name.
func NewWebRouter(fsys fs.FS) http.Handler {
	sub, err := fs.Sub(fsys, "web")
	if err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "web assets unavailable", http.StatusInternalServerError)
		})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if r.URL.Path == "/assets-manifest.json" {
			manifest, err := assetManifest(fsys)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(manifest)
			return
		}
		p := r.URL.Path
		if p == "" {
			p = "/"
		}
		name, ok := pageRoutes[p]
		if !ok && strings.HasPrefix(p, "/articles/") {
			// Article detail routes share one controller which reads the id
			// from the path; no user content is used as a file name.
			name = "articles.html"
			ok = true
		}
		if !ok {
			name = strings.TrimPrefix(path.Clean(p), "/")
			if name == "" || strings.Contains(name, "..") || strings.HasPrefix(name, ".") {
				http.NotFound(w, r)
				return
			}
			if strings.Contains(name, "/") {
				prefixOK := false
				for _, prefix := range []string{"core/", "board/", "pages/", "icons/"} {
					if strings.HasPrefix(name, prefix) {
						prefixOK = true
						break
					}
				}
				ext := strings.ToLower(path.Ext(name))
				if !prefixOK || (ext != ".js" && ext != ".css" && ext != ".svg") {
					http.NotFound(w, r)
					return
				}
			}
		}
		data, err := fs.ReadFile(sub, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		switch {
		case strings.HasSuffix(name, ".html"):
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
		case strings.HasSuffix(name, ".css"):
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
		case strings.HasSuffix(name, ".js"):
			w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		case strings.HasSuffix(name, ".json"):
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
		case strings.HasSuffix(name, ".svg"), name == "favicon.ico":
			w.Header().Set("Content-Type", "image/svg+xml")
		default:
			w.Header().Set("Content-Type", "application/octet-stream")
		}
		_, _ = w.Write(data) // #nosec G705 -- data is an embedded static asset selected by the allowlist above, never user input
	})
}
