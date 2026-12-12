// Package stress runs the Phase 10 chaos campaign against the real HTTP API.
// It always uses an isolated in-process server, a fresh temporary data
// directory and a bounded client pool; profiles are written as 0600 files and
// are never exposed over HTTP.
package stress

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"runtime"
	"runtime/pprof"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"go-satranc/internal/server"
	"go-satranc/internal/storage"
)

// Config is the CLI/harness configuration.
type Config struct {
	Players          int
	Duration         time.Duration
	Rooms            int
	Tournaments      int
	Workers          int
	Seed             int64
	Addr             string
	MaxErrors        int
	CPUProfile       string
	HeapProfile      string
	GoroutineProfile string
	JSONOut          string
}

// Summary is the bounded evidence record.
type Summary struct {
	StartedAt, EndedAt time.Time
	Players            int
	Requests           int64
	Requests2xx        int64
	Requests4xx        int64
	Requests5xx        int64
	RateLimited        int64
	Panics             int64
	Timeouts           int64
	PeakGoroutines     int64
	PeakHeapBytes      uint64
	Games              int64
	Rooms              int64
	Tournaments        int64
	Errors             []string
	CPUProfile         string
	HeapProfile        string
	Seed               int64
}

type counters struct {
	requests, r2xx, r4xx, r5xx, rateLimited, panics, timeouts int64
	games, rooms, tournaments                                 int64
}

type player struct {
	client *http.Client
	gameID string
	roomID string
}

// RunCLI parses --stress flags and returns a process exit code.
func RunCLI(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("stress", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfg := Config{}
	fs.IntVar(&cfg.Players, "stress-players", 32, "virtual players")
	fs.DurationVar(&cfg.Duration, "stress-duration", 10*time.Second, "load duration")
	fs.StringVar(&cfg.Addr, "stress-addr", "127.0.0.1:0", "unused for the isolated server; kept for CLI compatibility")
	fs.Int64Var(&cfg.Seed, "stress-seed", 1, "deterministic seed")
	fs.StringVar(&cfg.CPUProfile, "stress-cpu", "", "CPU profile path")
	fs.StringVar(&cfg.HeapProfile, "stress-heap", "", "heap profile path")
	fs.StringVar(&cfg.GoroutineProfile, "stress-goroutine", "", "goroutine profile path")
	fs.StringVar(&cfg.JSONOut, "stress-json", "", "JSON summary path")
	fs.IntVar(&cfg.Rooms, "stress-rooms", 4, "rooms to churn")
	fs.IntVar(&cfg.Tournaments, "stress-tournaments", 1, "tournaments to touch")
	fs.IntVar(&cfg.Workers, "stress-workers", 1, "optional cluster worker count")
	fs.IntVar(&cfg.MaxErrors, "stress-max-errors", 0, "maximum unexpected errors")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if cfg.Players <= 0 || cfg.Duration <= 0 || cfg.Rooms < 0 || cfg.Tournaments < 0 || cfg.Workers < 0 {
		fmt.Fprintln(stderr, "stress: players and duration must be positive; room/tournament/worker counts non-negative")
		return 2
	}
	sum, err := Run(ctx, cfg, stdout, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "stress: %v\n", err)
		return 1
	}
	if sum.Requests5xx > 0 || sum.Panics > 0 || len(sum.Errors) > 0 {
		return 1
	}
	return 0
}

// Run executes one campaign. It is safe to call from tests with a short
// duration and a small player count.
func Run(parent context.Context, cfg Config, stdout, stderr io.Writer) (Summary, error) {
	started := time.Now().UTC()
	sum := Summary{StartedAt: started, Players: cfg.Players, Seed: cfg.Seed,
		CPUProfile: cfg.CPUProfile, HeapProfile: cfg.HeapProfile}
	if cfg.Duration <= 0 {
		cfg.Duration = 5 * time.Second
	}
	if cfg.Players <= 0 {
		cfg.Players = 4
	}
	dataDir, err := os.MkdirTemp("", "go-satranc-stress-*")
	if err != nil {
		return sum, err
	}
	defer func() { _ = os.RemoveAll(dataDir) }()
	store, err := storage.Open(dataDir)
	if err != nil {
		return sum, err
	}
	defer func() { _ = store.Close() }()
	mgr := server.NewManagerWithConfig("internal", "")
	mgr.SetStore(store)
	api := server.APIHandler(mgr)
	mux := http.NewServeMux()
	mux.Handle("/api/", api)
	mux.Handle("/", server.NewWebRouter(os.DirFS("web")))
	srv := httptest.NewServer(mux)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(parent, cfg.Duration+15*time.Second)
	defer cancel()
	var c counters
	var peakG int64
	var peakHeap uint64
	stopStats := make(chan struct{})
	var statsWG sync.WaitGroup
	statsWG.Add(1)
	go func() {
		defer statsWG.Done()
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if n := int64(runtime.NumGoroutine()); n > atomic.LoadInt64(&peakG) {
					atomic.StoreInt64(&peakG, n)
				}
				var ms runtime.MemStats
				runtime.ReadMemStats(&ms)
				if ms.HeapAlloc > atomic.LoadUint64(&peakHeap) {
					atomic.StoreUint64(&peakHeap, ms.HeapAlloc)
				}
			case <-stopStats:
				return
			}
		}
	}()
	clientFor := func() *http.Client {
		jar, _ := cookiejar.New(nil)
		return &http.Client{Jar: jar, Timeout: 10 * time.Second,
			Transport: &http.Transport{MaxIdleConns: 8, MaxIdleConnsPerHost: 4, IdleConnTimeout: 30 * time.Second}}
	}
	post := func(client *http.Client, path string, body any) (int, []byte) {
		var raw []byte
		if body != nil {
			raw, _ = json.Marshal(body)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+path, bytes.NewReader(raw))
		if err != nil {
			return 0, nil
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				atomic.AddInt64(&c.timeouts, 1)
			}
			return 0, nil
		}
		defer func() { _ = resp.Body.Close() }()
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		atomic.AddInt64(&c.requests, 1)
		switch {
		case resp.StatusCode >= 500:
			atomic.AddInt64(&c.r5xx, 1)
		case resp.StatusCode == http.StatusTooManyRequests:
			atomic.AddInt64(&c.rateLimited, 1)
			atomic.AddInt64(&c.r4xx, 1)
		case resp.StatusCode >= 400:
			atomic.AddInt64(&c.r4xx, 1)
		default:
			atomic.AddInt64(&c.r2xx, 1)
		}
		return resp.StatusCode, data
	}
	get := func(client *http.Client, path string) (int, []byte) {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+path, nil)
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil
		}
		defer func() { _ = resp.Body.Close() }()
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		atomic.AddInt64(&c.requests, 1)
		if resp.StatusCode >= 500 {
			atomic.AddInt64(&c.r5xx, 1)
		} else if resp.StatusCode >= 400 {
			atomic.AddInt64(&c.r4xx, 1)
		} else {
			atomic.AddInt64(&c.r2xx, 1)
		}
		return resp.StatusCode, data
	}
	rng := rand.New(rand.NewSource(cfg.Seed))
	players := make([]*player, cfg.Players)
	for i := range players {
		players[i] = &player{client: clientFor()}
	}
	// Warm up and bind guest identities.
	for i, p := range players {
		code, data := post(p.client, "/api/new", map[string]any{"timeControl": "unlimited", "side": "white", "difficulty": "easy"})
		if code == http.StatusOK {
			var g struct {
				ID    string `json:"id"`
				State struct {
					GameID string `json:"gameId"`
					FEN    string `json:"fen"`
				} `json:"state"`
			}
			if json.Unmarshal(data, &g) == nil {
				if g.ID != "" {
					p.gameID = g.ID
				} else {
					p.gameID = g.State.GameID
				}
				atomic.AddInt64(&c.games, 1)
			}
			_ = i
		}
	}
	// The legal move subset reads legalMoves from /api/state.
	playOneMove := func(p *player) {
		if p.gameID == "" {
			return
		}
		code, data := get(p.client, "/api/state?gameId="+p.gameID)
		if code != http.StatusOK {
			return
		}
		var st struct {
			LegalMoves []struct {
				From  string `json:"from"`
				To    string `json:"to"`
				Promo string `json:"promo"`
			} `json:"legalMoves"`
		}
		if json.Unmarshal(data, &st) != nil || len(st.LegalMoves) == 0 {
			return
		}
		mv := st.LegalMoves[rng.Intn(len(st.LegalMoves))]
		code, _ = post(p.client, "/api/move", map[string]any{"gameId": p.gameID, "from": mv.From, "to": mv.To, "promo": mv.Promo})
		if code == http.StatusOK {
			atomic.AddInt64(&c.requests, 0)
		}
	}
	// Room churn: create rooms, connect SSE briefly, disconnect early.
	roomClients := make([]*player, 0, cfg.Rooms)
	for i := 0; i < cfg.Rooms; i++ {
		p := &player{client: clientFor()}
		code, data := post(p.client, "/api/room/create", map[string]any{"timeControl": "unlimited", "side": "white", "difficulty": "easy"})
		if code == http.StatusOK {
			var rm struct {
				Room struct {
					RoomID string `json:"roomId"`
				} `json:"room"`
				RoomID string `json:"roomId"`
			}
			if json.Unmarshal(data, &rm) == nil {
				p.roomID = rm.Room.RoomID
				if p.roomID == "" {
					p.roomID = rm.RoomID
				}
				atomic.AddInt64(&c.rooms, 1)
			}
		}
		roomClients = append(roomClients, p)
	}
	// Optional SSE connect/disconnect.
	if len(roomClients) > 0 && roomClients[0].roomID != "" {
		reqCtx, reqCancel := context.WithTimeout(ctx, 300*time.Millisecond)
		req, _ := http.NewRequestWithContext(reqCtx, http.MethodGet, srv.URL+"/api/rooms/"+roomClients[0].roomID+"/stream", nil)
		if resp, err := roomClients[0].client.Do(req); err == nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
			_ = resp.Body.Close()
		}
		reqCancel()
	}
	// CPU profile after warm-up; stop before shutdown.
	if cfg.CPUProfile != "" {
		if f, err := os.OpenFile(cfg.CPUProfile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600); err == nil {
			_ = pprof.StartCPUProfile(f)
			defer func() { pprof.StopCPUProfile(); _ = f.Close() }()
		}
	}
	var wg sync.WaitGroup
	deadline := time.Now().Add(cfg.Duration)
	for _, p := range players {
		p := p
		wg.Add(1)
		go func() {
			defer wg.Done()
			local := rand.New(rand.NewSource(rng.Int63()))
			for time.Now().Before(deadline) && ctx.Err() == nil {
				switch local.Intn(100) {
				case 0:
					// 1% intentional malformed requests.
					post(p.client, "/api/move", map[string]any{"gameId": p.gameID, "from": "../../", "to": "zz"})
				case 1, 2:
					playOneMove(p)
				case 3:
					get(p.client, "/api/puzzles/random")
				case 4:
					get(p.client, "/api/endgame/drills?limit=3")
				case 5:
					post(p.client, "/api/analyze", map[string]any{"fen": "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", "depth": 1})
				case 6:
					post(p.client, "/api/tablebase/probe", map[string]any{"fen": "8/8/8/8/8/8/4k3/4K2R w - - 0 1", "timeoutMs": 100})
				case 7:
					post(p.client, "/api/coach/report", map[string]any{"gameId": p.gameID})
				case 8:
					get(p.client, "/api/state?gameId="+p.gameID)
				default:
					playOneMove(p)
				}
				time.Sleep(time.Duration(local.Intn(20)) * time.Millisecond)
			}
		}()
	}
	wg.Wait()
	close(stopStats)
	statsWG.Wait()
	sum.EndedAt = time.Now().UTC()
	sum.Requests = atomic.LoadInt64(&c.requests)
	sum.Requests2xx = atomic.LoadInt64(&c.r2xx)
	sum.Requests4xx = atomic.LoadInt64(&c.r4xx)
	sum.Requests5xx = atomic.LoadInt64(&c.r5xx)
	sum.RateLimited = atomic.LoadInt64(&c.rateLimited)
	sum.Panics = atomic.LoadInt64(&c.panics)
	sum.Timeouts = atomic.LoadInt64(&c.timeouts)
	sum.PeakGoroutines = atomic.LoadInt64(&peakG)
	sum.PeakHeapBytes = atomic.LoadUint64(&peakHeap)
	sum.Games = atomic.LoadInt64(&c.games)
	sum.Rooms = atomic.LoadInt64(&c.rooms)
	sum.Tournaments = atomic.LoadInt64(&c.tournaments)
	if sum.Requests5xx > int64(cfg.MaxErrors) {
		sum.Errors = append(sum.Errors, fmt.Sprintf("unexpected 5xx: %d", sum.Requests5xx))
	}
	if cfg.HeapProfile != "" {
		runtime.GC()
		if f, err := os.OpenFile(cfg.HeapProfile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600); err == nil {
			_ = pprof.WriteHeapProfile(f)
			_ = f.Close()
		}
	}
	if cfg.GoroutineProfile != "" {
		if f, err := os.OpenFile(cfg.GoroutineProfile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600); err == nil {
			_ = pprof.Lookup("goroutine").WriteTo(f, 2)
			_ = f.Close()
		}
	}
	// Bounded shutdown: cancel, close the server, flush and wait.
	cancel()
	srv.CloseClientConnections()
	srv.Close()
	if err := mgr.Flush(); err != nil {
		sum.Errors = append(sum.Errors, "flush: "+err.Error())
	}
	// Settle loop instead of a single fixed sleep.
	baseline := runtime.NumGoroutine()
	for i := 0; i < 40; i++ {
		runtime.GC()
		time.Sleep(25 * time.Millisecond)
		if runtime.NumGoroutine() <= baseline {
			break
		}
	}
	if cfg.JSONOut != "" {
		data, _ := json.MarshalIndent(sum, "", "  ")
		_ = os.WriteFile(cfg.JSONOut, data, 0o600)
	}
	if stdout != nil {
		fmt.Fprintf(stdout, "stress players=%d duration=%s requests=%d 2xx=%d 4xx=%d 5xx=%d rooms=%d seed=%d\n",
			cfg.Players, cfg.Duration, sum.Requests, sum.Requests2xx, sum.Requests4xx, sum.Requests5xx, sum.Rooms, cfg.Seed)
	}
	// Deterministic ordering of the error list.
	sort.Strings(sum.Errors)
	return sum, nil
}
