package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/ai/cluster"
	"go-satranc/internal/ai/tb5"
	"go-satranc/internal/lan"
	"go-satranc/internal/server"
	"go-satranc/internal/storage"
	"go-satranc/internal/stress"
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
	// Deterministic mode dispatch before any storage or HTTP side effect.
	// More than one mutually exclusive mode is a usage error; silently picking
	// the first one would make scripts behave differently after reordering.
	mode := ""
	for _, arg := range args {
		name := ""
		switch arg {
		case "--gen-tb5":
			name = arg
		case "--stress":
			name = arg
		case "--worker":
			name = arg
		case "--uci", "-uci":
			name = "--uci"
		case "--help", "-h", "help":
			name = "--help"
		}
		if name != "" {
			if mode != "" && mode != name {
				fmt.Fprintln(stderr, "go-satranc: conflicting modes "+mode+" and "+name)
				return 2
			}
			mode = name
		}
	}
	if mode != "" {
		switch mode {
		case "--gen-tb5", "--stress":
			modeCtx, stopMode := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stopMode()
			if mode == "--gen-tb5" {
				return tb5.RunCLI(modeCtx, stripModeArg(args, mode), stdout, stderr)
			}
			return stress.RunCLI(modeCtx, stripModeArg(args, mode), stdout, stderr)
		case "--worker":
			return runWorkerMode(stripModeArg(args, mode), stdout, stderr)
		case "--uci":
			return ai.RunUCI(stdin, stdout, stderr)
		case "--help":
			// fall through to the help printer below
		}
	}
	for _, arg := range args {
		switch arg {
		case "--help", "-h", "help":
			fmt.Fprint(stderr, "go-satranc "+ai.Version+"\n\n"+
				"Usage:\n"+
				"  go-satranc                      start the HTTP server\n"+
				"  go-satranc --uci                run the UCI engine on stdin/stdout\n"+
				"  go-satranc --gen-tb5 [flags]    generate exact tablebase files\n"+
				"  go-satranc --worker --master h:p  join a search cluster\n"+
				"  go-satranc --master-listen h:p  enable the cluster listener\n"+
				"  go-satranc --stress [flags]     run the isolated chaos harness\n"+
				"  go-satranc --help               show this help\n\n"+
				"Server environment: ADDR, GO_SATRANC_DATA_DIR, TRANSPORT_MODE,\n"+
				"GO_SATRANC_BOOK, GO_SATRANC_TB_DIR, GO_SATRANC_LAN,\n"+
				"GO_SATRANC_LAN_SECRET, GO_SATRANC_CLUSTER_TOKEN. See README.md.\n")
			return 0
		}
	}
	ctx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	return runServer(ctx, args, stdout, stderr)
}

// runServer is the testable server lifecycle. The caller owns the context; a
// cancelled context performs the same drain/join/flush sequence as SIGINT.
func runServer(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	clusterCfg, err := parseMasterFlags(args)
	if err != nil {
		fmt.Fprintln(stderr, "go-satranc:", err)
		return 2
	}
	mgr := server.NewManager()
	store, err := storage.Open(storage.DataDir())
	if err != nil {
		fmt.Fprintln(stderr, "storage:", err)
		return 1
	}
	defer func() { _ = store.Close() }()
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
	lanSvc := startLAN(bgCtx, mgr, addr)
	if lanSvc != nil {
		mgr.SetLAN(lanSvc)
	}
	var master *cluster.Master
	if clusterCfg != nil {
		master, err = cluster.NewMaster(*clusterCfg)
		if err != nil {
			fmt.Fprintln(stderr, "cluster:", err)
			stopBackground()
			<-backgroundDone
			return 2
		}
		if err := master.Start(bgCtx); err != nil {
			fmt.Fprintln(stderr, "cluster listen:", err)
			stopBackground()
			<-backgroundDone
			return 2
		}
		mgr.SetCluster(master)
		log.Printf("cluster listener on %s", master.Addr())
	}

	srv := newHTTPServer(addr, newHandler(mgr, webFS, bgCtx))
	serveErr := make(chan error, 1)
	go func() {
		log.Printf("go-satranc listening on http://%s (transport=%s)", addr, mgr.Mode())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
	}()
	exitCode := 0
	select {
	case <-ctx.Done():
	case err := <-serveErr:
		fmt.Fprintln(stderr, "listen:", err)
		exitCode = 1
	}
	log.Printf("shutdown: draining HTTP requests")
	// Cancel the background/server context BEFORE draining HTTP
	// (MINIPRO-4): it stops the periodic workers and the rate-limiter
	// janitor, and SSE stream handlers select on it (via
	// Manager.shutdownCtx), so http.Server.Shutdown drains open streams
	// promptly instead of waiting out the full timeout on them. The
	// workers are joined right after the drain.
	stopBackground()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), server.ShutdownTimeout)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	<-backgroundDone
	if lanSvc != nil {
		_ = lanSvc.Close()
	}
	if master != nil {
		_ = master.Close()
	}
	// Cancel engine work before draining the evaluator: a search that finishes
	// during shutdown must not apply a late move or write to a closed store.
	mgr.CancelAISearches()
	ai.StopTablebaseGeneration()
	server.StopTB5Generation()
	server.ShutdownEvaluator()
	log.Printf("shutdown: flushing durable state")
	if err := mgr.Flush(); err != nil {
		log.Printf("shutdown flush: %v", err)
		if exitCode == 0 {
			exitCode = 1
		}
	}
	return exitCode
}

func stripModeArg(args []string, mode string) []string {
	out := make([]string, 0, len(args)-1)
	for _, arg := range args {
		if arg == mode {
			continue
		}
		out = append(out, arg)
	}
	return out
}

func parseMasterFlags(args []string) (*cluster.MasterConfig, error) {
	var cfg *cluster.MasterConfig
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--master-listen":
			if i+1 >= len(args) {
				return nil, errors.New("--master-listen requires an address")
			}
			cfg = &cluster.MasterConfig{ListenAddr: args[i+1], MaxWorkers: 16,
				JobTimeout: 10 * time.Second, LocalFallback: true}
			i++
		case arg == "--master-token-file":
			if cfg == nil || i+1 >= len(args) {
				return nil, errors.New("--master-token-file requires --master-listen and a path")
			}
			data, err := os.ReadFile(args[i+1]) // #nosec G703 -- operator-supplied CLI path for the local token file, not request input
			if err != nil {
				return nil, fmt.Errorf("master token file: %w", err)
			}
			cfg.Token = strings.TrimSpace(string(data))
			i++
		case arg == "--master-max-workers":
			if cfg == nil || i+1 >= len(args) {
				return nil, errors.New("--master-max-workers requires --master-listen and a value")
			}
			n, err := strconv.Atoi(args[i+1])
			if err != nil || n < 1 || n > cluster.MaxWorkers {
				return nil, errors.New("invalid --master-max-workers")
			}
			cfg.MaxWorkers = n
			i++
		case arg == "--master-job-timeout":
			if cfg == nil || i+1 >= len(args) {
				return nil, errors.New("--master-job-timeout requires --master-listen and a duration")
			}
			d, err := time.ParseDuration(args[i+1])
			if err != nil || d < time.Second || d > 5*time.Minute {
				return nil, errors.New("invalid --master-job-timeout")
			}
			cfg.JobTimeout = d
			i++
		case arg == "--cluster-local-fallback":
			if cfg == nil {
				return nil, errors.New("--cluster-local-fallback requires --master-listen")
			}
			cfg.LocalFallback = true
		case strings.HasPrefix(arg, "-"):
			return nil, fmt.Errorf("unknown flag %s", arg)
		default:
			return nil, fmt.Errorf("unexpected argument %s", arg)
		}
	}
	if cfg != nil {
		if cfg.Token == "" {
			cfg.Token = strings.TrimSpace(os.Getenv("GO_SATRANC_CLUSTER_TOKEN"))
		}
		if !strings.Contains(cfg.ListenAddr, ":") {
			return nil, errors.New("master listen address must be host:port")
		}
	}
	return cfg, nil
}

func runWorkerMode(args []string, stdout, stderr io.Writer) int {
	masterAddr := ""
	tokenFile := ""
	threads := 1
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--master":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "--worker: --master requires host:port")
				return 2
			}
			masterAddr = args[i+1]
			i++
		case "--worker-token-file":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "--worker: --worker-token-file requires a path")
				return 2
			}
			tokenFile = args[i+1]
			i++
		case "--worker-threads":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "--worker: --worker-threads requires a value")
				return 2
			}
			n, err := strconv.Atoi(args[i+1])
			if err != nil || n < 1 || n > 64 {
				fmt.Fprintln(stderr, "--worker: invalid thread count")
				return 2
			}
			threads = n
			i++
		default:
			if strings.HasPrefix(args[i], "-") {
				fmt.Fprintln(stderr, "--worker: unknown flag", args[i])
				return 2
			}
		}
	}
	if masterAddr == "" {
		fmt.Fprintln(stderr, "--worker requires --master host:port")
		return 2
	}
	token := strings.TrimSpace(os.Getenv("GO_SATRANC_CLUSTER_TOKEN"))
	if tokenFile != "" {
		data, err := os.ReadFile(tokenFile)
		if err != nil {
			fmt.Fprintln(stderr, "--worker: token file:", err)
			return 2
		}
		token = strings.TrimSpace(string(data))
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)
	go func() {
		<-sig
		cancel()
	}()
	if err := cluster.RunWorker(ctx, cluster.WorkerConfig{MasterAddr: masterAddr, Token: token,
		Threads: threads, Version: ai.Version}); err != nil {
		fmt.Fprintln(stderr, "--worker:", err)
		return 1
	}
	return 0
}

func startLAN(ctx context.Context, mgr *server.Manager, addr string) *lan.Service {
	if strings.TrimSpace(os.Getenv("GO_SATRANC_LAN")) == "0" {
		return nil
	}
	port := 8080
	if _, p, err := net.SplitHostPort(addr); err == nil {
		if n, err := strconv.Atoi(p); err == nil && n > 0 {
			port = n
		}
	}
	name := strings.TrimSpace(os.Getenv("GO_SATRANC_LAN_NAME"))
	svc, err := lan.New(lan.Config{Name: name, Port: port, Scheme: "http",
		Features: []string{"rooms", "tournaments", "cluster"}, DataDir: storage.DataDir(),
		Secret: os.Getenv("GO_SATRANC_LAN_SECRET"), AllowLoopback: true})
	if err != nil {
		log.Printf("lan: %v", err)
		return nil
	}
	if err := svc.Start(ctx); err != nil {
		log.Printf("lan: discovery disabled: %v", err)
		_ = svc.Close()
		return nil
	}
	return svc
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
	wg.Add(4)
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
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				mgr.League().SettleIfDue(time.Now().UTC())
			case <-ctx.Done():
				return
			}
		}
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
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(ai.Puzzles)
	})
	mux.HandleFunc("/manifest.json", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/manifest+json")
		if data, err := assets.ReadFile("web/manifest.json"); err == nil {
			_, _ = w.Write(data)
			return
		}
		_, _ = w.Write([]byte(manifestJSON))
	})
	mux.HandleFunc("/sw.js", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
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
