package server

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// pageRoutes maps clean URLs and their .html aliases to embedded file names.
var pageRoutes = map[string]string{
	"/":                 "index.html",
	"/index.html":       "index.html",
	"/analysis":         "analysis.html",
	"/analysis.html":    "analysis.html",
	"/puzzles":          "puzzles.html",
	"/puzzles.html":     "puzzles.html",
	"/tournaments":      "tournaments.html",
	"/tournaments.html": "tournaments.html",
	"/editor":           "editor.html",
	"/editor.html":      "editor.html",
	"/archive":          "archive.html",
	"/archive.html":     "archive.html",
	"/settings":         "settings.html",
	"/settings.html":    "settings.html",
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
		p := r.URL.Path
		if p == "" {
			p = "/"
		}
		name, ok := pageRoutes[p]
		if !ok {
			name = strings.TrimPrefix(path.Clean(p), "/")
			if name == "" || strings.Contains(name, "/") || strings.HasPrefix(name, ".") {
				http.NotFound(w, r)
				return
			}
		}
		data, err := fs.ReadFile(sub, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		switch {
		case strings.HasSuffix(name, ".html"):
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
		case strings.HasSuffix(name, ".css"):
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
		case strings.HasSuffix(name, ".js"):
			w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		case strings.HasSuffix(name, ".json"):
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
		case strings.HasSuffix(name, ".svg"):
			w.Header().Set("Content-Type", "image/svg+xml")
		default:
			w.Header().Set("Content-Type", "application/octet-stream")
		}
		_, _ = w.Write(data)
	})
}
