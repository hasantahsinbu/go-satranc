package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/server"
	"go-satranc/internal/storage"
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

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run keeps the process entry point testable: --uci and --help never open
// storage or start HTTP, while every other invocation keeps the server path.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	for _, arg := range args {
		switch arg {
		case "--uci", "-uci":
			return ai.RunUCI(stdin, stdout, stderr)
		case "--help", "-h", "help":
			fmt.Fprint(stderr, "go-satranc "+ai.Version+"\n\n"+
				"Usage:\n"+
				"  go-satranc            start the HTTP server\n"+
				"  go-satranc --uci      run the UCI engine on stdin/stdout\n"+
				"  go-satranc --help     show this help\n\n"+
				"Server environment: ADDR, GO_SATRANC_DATA_DIR, TRANSPORT_MODE,\n"+
				"GO_SATRANC_BOOK. See README.md for details.\n")
			return 0
		}
	}
	mgr := server.NewManager()
	store, err := storage.Open(storage.DataDir())
	if err != nil {
		log.Fatalf("storage: %v", err)
	}
	defer store.Close()
	mgr.SetStore(store)
	if err := mgr.RestoreGames(); err != nil {
		log.Printf("game restore: %v", err)
	}
	if err := mgr.RestoreArenas(); err != nil {
		log.Printf("arena restore: %v", err)
	}
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = server.DefaultListenAddr
	}
	bgCtx, stopBackground := context.WithCancel(context.Background())
	backgroundDone := startBackground(bgCtx, mgr)

	srv := newHTTPServer(addr, newHandler(mgr, webFS, bgCtx))
	go func() {
		log.Printf("go-satranc listening on http://%s (transport=%s)", addr, mgr.Mode())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit
	log.Printf("shutdown: draining HTTP requests")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), server.ShutdownTimeout)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	stopBackground()
	<-backgroundDone
	// Cancel engine work before draining the evaluator: a search that finishes
	// during shutdown must not apply a late move or write to a closed store.
	mgr.CancelAISearches()
	server.ShutdownEvaluator()
	log.Printf("shutdown: flushing durable state")
	if err := mgr.Flush(); err != nil {
		log.Printf("shutdown flush: %v", err)
	}
	return 0
}

// newHTTPServer bounds slow-header and idle connections. WriteTimeout stays at
// zero so SSE streams can stay open while still sending periodic frames.
func newHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		IdleTimeout:       2 * time.Minute,
		WriteTimeout:      0,
		MaxHeaderBytes:    1 << 20,
	}
}

// startBackground owns every periodic worker. Cancelling ctx stops the seat
// sweeper, clock ticker and room/arena janitor; the returned channel closes
// once all three have exited.
func startBackground(ctx context.Context, mgr *server.Manager) <-chan struct{} {
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(server.SweepInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				mgr.Rooms().SweepStale(server.StaleSeatTimeout)
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(server.ClockTickInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				mgr.TickClocks(time.Now())
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		stopJanitor := mgr.RunRoomJanitor(server.JanitorInterval)
		<-ctx.Done()
		stopJanitor()
	}()
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	return done
}

// newHandler builds the full HTTP handler including browser security headers.
func newHandler(mgr *server.Manager, assets embed.FS, ctxs ...context.Context) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/healthz", server.HealthzHandler(mgr))
	mux.HandleFunc("/puzzles.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(ai.Puzzles)
	})
	mux.HandleFunc("/manifest.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/manifest+json")
		if data, err := assets.ReadFile("web/manifest.json"); err == nil {
			_, _ = w.Write(data)
			return
		}
		_, _ = w.Write([]byte(manifestJSON))
	})
	mux.HandleFunc("/sw.js", func(w http.ResponseWriter, r *http.Request) {
		data, err := assets.ReadFile("web/sw.js")
		if err != nil {
			http.Error(w, "sw.js not embedded", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("Service-Worker-Allowed", "/")
		_, _ = w.Write(data)
	})
	mux.Handle("/", server.NewWebRouter(assets))
	mux.Handle("/api/", server.APIHandler(mgr, ctxs...))
	return server.SecurityHeaders(mgr.Metrics().Middleware(mux))
}
