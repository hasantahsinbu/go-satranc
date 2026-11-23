package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/server"
)

//go:embed web/*
var webFS embed.FS

const manifestJSON = `{
  "name": "go-satranc · Chess",
  "short_name": "go-satranc",
  "description": "Offline-capable chess with online multiplayer and an adaptive engine.",
  "start_url": "/",
  "scope": "/",
  "display": "standalone",
  "orientation": "any",
  "background_color": "#0e1015",
  "theme_color": "#0e1015",
  "icons": [{
    "src": "data:image/svg+xml,%3Csvg%20xmlns='http://www.w3.org/2000/svg'%20viewBox='0%200%2064%2064'%3E%3Crect%20width='64'%20height='64'%20rx='12'%20fill='%230e1015'/%3E%3Ctext%20x='32'%20y='46'%20font-family='sans-serif'%20font-size='44'%20font-weight='bold'%20text-anchor='middle'%20fill='%235b8cff'%3EN%3C/text%3E%3C/svg%3E",
    "sizes": "any",
    "type": "image/svg+xml",
    "purpose": "any maskable"
  }]
}`

const serviceWorkerJS = `const CACHE='go-satranc-v10';
const PRECACHE=['/','/analysis','/puzzles','/tournaments','/editor','/archive','/settings','/shared.css','/shared.js','/analysis.js','/puzzles.js','/editor.js','/settings.js','/manifest.json','/sw.js','/puzzles.json'];
self.addEventListener('install',e=>{self.skipWaiting();e.waitUntil(caches.open(CACHE).then(c=>Promise.allSettled(PRECACHE.map(u=>c.add(u)))).then(()=>undefined).catch(()=>{}));});
self.addEventListener('activate',e=>{e.waitUntil(Promise.all([
  caches.keys().then(keys=>Promise.all(keys.filter(k=>k.startsWith('go-satranc-')&&k!==CACHE).map(k=>caches.delete(k)))),
  self.clients.claim()
]));});
self.addEventListener('fetch',e=>{
  if(e.request.method!=='GET')return;
  const url=new URL(e.request.url);
  if(url.origin!==self.location.origin||url.pathname.startsWith('/api/'))return;
  if(e.request.mode==='navigate'){
    e.respondWith(fetch(e.request).then(resp=>{
      const copy=resp.clone();caches.open(CACHE).then(c=>c.put('/',copy)).catch(()=>{});return resp;
    }).catch(()=>caches.match('/',{ignoreSearch:true}).then(hit=>hit||Response.error())));
    return;
  }
  e.respondWith(caches.match(e.request).then(hit=>hit||fetch(e.request).then(resp=>{
    const copy=resp.clone();caches.open(CACHE).then(c=>c.put(e.request,copy)).catch(()=>{});return resp;
  }).catch(()=>hit)));
});
`

func main() {
	mgr := server.NewManager()
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = server.DefaultListenAddr
	}
	go func() {
		ticker := time.NewTicker(server.SweepInterval)
		defer ticker.Stop()
		for range ticker.C {
			mgr.Rooms().SweepStale(server.StaleSeatTimeout)
		}
	}()
	// Finished rooms get a five-minute rematch grace period; idle rooms are
	// reclaimed after ten/twenty minutes. Subscriber channels are closed too.
	stopJanitor := mgr.RunRoomJanitor(server.JanitorInterval)

	go func() {
		ticker := time.NewTicker(server.ClockTickInterval)
		defer ticker.Stop()
		for range ticker.C {
			mgr.TickClocks(time.Now())
		}
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("/puzzles.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(ai.Puzzles)
	})
	mux.HandleFunc("/manifest.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/manifest+json")
		_, _ = w.Write([]byte(manifestJSON))
	})
	mux.HandleFunc("/sw.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		w.Header().Set("Service-Worker-Allowed", "/")
		_, _ = w.Write([]byte(serviceWorkerJS))
	})
	pages := map[string]string{
		"/": "/web/index.html", "/analysis": "/web/analysis.html",
		"/puzzles": "/web/puzzles.html", "/tournaments": "/web/tournaments.html",
		"/editor": "/web/editor.html", "/archive": "/web/archive.html",
		"/settings": "/web/settings.html",
	}
	for route, file := range pages {
		r, f := route, file
		mux.HandleFunc(r, func(w http.ResponseWriter, req *http.Request) {
			if r != "/" && req.URL.Path != r {
				http.NotFound(w, req)
				return
			}
			data, err := webFS.ReadFile(f)
			if err != nil {
				http.Error(w, "page not found", http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(data)
		})
	}
	for _, asset := range []string{"/shared.css", "/shared.js", "/analysis.js", "/puzzles.js", "/editor.js", "/settings.js"} {
		a := asset
		mux.HandleFunc(a, func(w http.ResponseWriter, req *http.Request) {
			data, err := webFS.ReadFile("/web" + a)
			if err != nil {
				http.NotFound(w, req)
				return
			}
			if strings.HasSuffix(a, ".css") {
				w.Header().Set("Content-Type", "text/css; charset=utf-8")
			} else {
				w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
			}
			_, _ = w.Write(data)
		})
	}
	mux.Handle("/api/", server.APIHandler(mgr))
	srv := &http.Server{Addr: addr, Handler: mux}
	go func() {
		log.Printf("go-satranc listening on http://%s (transport=%s)", addr, mgr.Mode())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit
	stopJanitor()
	ctx, cancel := context.WithTimeout(context.Background(), server.ShutdownTimeout)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
