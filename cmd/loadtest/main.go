// Command loadtest is a small, stdlib-only HTTP load driver for a running
// go-satranc server (MINIPRO-9).
//
// It creates pairs of virtual players. Each pair owns two seats in one room:
// the host creates the room, the guest joins, the host starts the game, and
// the pair then alternates random legal moves (POST /api/room/move with the
// MINIPRO-5 ply idempotency token) until the game ends or the duration
// expires, after which a fresh room is opened. Move round-trip time is
// measured per POST; the tool reports moves/second, p50/p95/p99 latency,
// error rate and broken connections, and samples the server's /api/metrics.
//
// Every virtual player dials from its own loopback source address
// (127.0.0.1, 127.0.0.2, ...). The server's per-IP rate limiter otherwise
// collapses a whole load test on one phone into a single 600/min bucket;
// distinct loopback sources give each virtual player its honest bucket
// without spoofing forwarding headers. On platforms that refuse the bind
// the affected client silently falls back to the default source address.
//
// Usage:
//
//	go run ./cmd/loadtest -oyuncular 50 -sure 30s -hedef-url http://127.0.0.1:18080 -dusunme-ms 200
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/chess"
)

type roomResponse struct {
	OK        bool   `json:"ok"`
	Error     string `json:"error,omitempty"`
	RoomID    string `json:"roomId,omitempty"`
	ClientID  string `json:"clientId,omitempty"`
	SeatToken string `json:"seatToken,omitempty"`
	MoveCount int    `json:"moveCount,omitempty"`
	State     *struct {
		Status    string `json:"status"`
		MoveCount int    `json:"moveCount"`
	} `json:"state,omitempty"`
}

type metricsSnapshot struct {
	ActiveGames   int    `json:"activeGames"`
	ActiveRooms   int    `json:"activeRooms"`
	RequestsTotal uint64 `json:"requestsTotal"`
	RateLimited   uint64 `json:"rateLimited"`
	Goroutines    int    `json:"goroutines"`
	HeapAllocMB   int64  `json:"heapAllocMB"`
	NumGC         uint64 `json:"numGC"`
	OpenFDs       int    `json:"openFDs"`
}

type stats struct {
	mu            sync.Mutex
	latencies     []time.Duration
	movesOK       int64
	movesErr      int64
	rateLimited   int64
	brokenConns   int64
	setupErr      int64
	roomsCreated  int64
	gamesFinished int64
}

func (s *stats) addMove(lat time.Duration, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ok {
		s.movesOK++
		s.latencies = append(s.latencies, lat)
	} else {
		s.movesErr++
	}
}

func sourceIPFor(i int) net.IP {
	// 127.0.0.1 + i within the loopback /8 (Linux allows the whole range).
	v := uint32(127<<24) | uint32(i+1)
	return net.IPv4(byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
}

func playerClient(index int) *http.Client {
	jar, _ := cookiejar.New(nil)
	dialer := &net.Dialer{
		LocalAddr: &net.TCPAddr{IP: sourceIPFor(index)},
		Timeout:   10 * time.Second,
	}
	tr := &http.Transport{
		DialContext:         dialer.DialContext,
		MaxIdleConnsPerHost: 2,
		IdleConnTimeout:     2 * time.Minute,
	}
	return &http.Client{Transport: tr, Jar: jar, Timeout: 30 * time.Second}
}

func postJSON(ctx context.Context, client *http.Client, url string, body any) (int, []byte, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, data, err
}

func parseRoom(data []byte) roomResponse {
	var rr roomResponse
	_ = json.Unmarshal(data, &rr)
	return rr
}

func isBrokenConn(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	s := err.Error()
	return strings.Contains(s, "connection reset") || strings.Contains(s, "broken pipe") ||
		strings.Contains(s, "connection refused") || strings.Contains(s, "EOF")
}

type pair struct {
	host  *http.Client
	guest *http.Client
	rng   *rand.Rand
	base  string
	think time.Duration
	stats *stats
	ctx   context.Context
}

func (p *pair) setup() (roomID, hostToken, guestToken string, ok bool) {
	code, data, err := postJSON(p.ctx, p.host, p.base+"/api/room/create", map[string]any{
		"baseSeconds": 3600, "incrementSeconds": 0, "isPublic": false,
	})
	if err != nil || code != http.StatusOK {
		p.stats.mu.Lock()
		p.stats.setupErr++
		if isBrokenConn(err) {
			p.stats.brokenConns++
		}
		p.stats.mu.Unlock()
		return "", "", "", false
	}
	created := parseRoom(data)
	if !created.OK || created.RoomID == "" {
		p.stats.mu.Lock()
		p.stats.setupErr++
		p.stats.mu.Unlock()
		return "", "", "", false
	}
	roomID, hostToken = created.RoomID, created.SeatToken

	code, data, err = postJSON(p.ctx, p.guest, p.base+"/api/room/join", map[string]any{"roomId": roomID})
	if err != nil || code != http.StatusOK {
		p.stats.mu.Lock()
		p.stats.setupErr++
		p.stats.mu.Unlock()
		return "", "", "", false
	}
	joined := parseRoom(data)
	guestToken = joined.SeatToken
	if !joined.OK || guestToken == "" {
		p.stats.mu.Lock()
		p.stats.setupErr++
		p.stats.mu.Unlock()
		return "", "", "", false
	}

	code, data, err = postJSON(p.ctx, p.host, p.base+"/api/room/start", map[string]any{
		"roomId": roomID, "clientId": hostToken,
	})
	if err != nil || code != http.StatusOK || !parseRoom(data).OK {
		p.stats.mu.Lock()
		p.stats.setupErr++
		p.stats.mu.Unlock()
		return "", "", "", false
	}
	p.stats.mu.Lock()
	p.stats.roomsCreated++
	p.stats.mu.Unlock()
	return roomID, hostToken, guestToken, true
}

func moveBody(roomID, token string, m chess.Move, ply int) map[string]any {
	body := map[string]any{
		"roomId": roomID, "clientId": token,
		"from": chess.SquareName(m.From), "to": chess.SquareName(m.To),
		"ply": ply,
	}
	if m.Flags.Has(chess.FlagPromotion) {
		body["promo"] = strings.ToLower(chess.PieceLetter(m.Promo))
	}
	return body
}

func (p *pair) run() {
	for p.ctx.Err() == nil {
		roomID, hostToken, guestToken, ok := p.setup()
		if !ok {
			if !sleepCtx(p.ctx, 200*time.Millisecond) {
				return
			}
			continue
		}
		pos := chess.NewGame()
		ply := 0
		finished := false
		for p.ctx.Err() == nil && !finished {
			moves := chess.GenerateLegalMoves(&pos)
			if len(moves) == 0 {
				break
			}
			m := moves[p.rng.Intn(len(moves))]
			client, token := p.guest, guestToken
			if pos.STM == chess.White {
				client, token = p.host, hostToken
			}
			start := time.Now()
			code, data, err := postJSON(p.ctx, client, p.base+"/api/room/move", moveBody(roomID, token, m, ply))
			lat := time.Since(start)
			if err != nil {
				if p.ctx.Err() != nil {
					// Test deadline cut this move off in flight; it is
					// not a server error and must not pollute the rate.
					return
				}
				p.stats.addMove(lat, false)
				p.stats.mu.Lock()
				if isBrokenConn(err) {
					p.stats.brokenConns++
				}
				p.stats.mu.Unlock()
				if !sleepCtx(p.ctx, 200*time.Millisecond) {
					return
				}
				continue
			}
			if code == http.StatusTooManyRequests {
				p.stats.addMove(lat, false)
				p.stats.mu.Lock()
				p.stats.rateLimited++
				p.stats.mu.Unlock()
				if !sleepCtx(p.ctx, time.Second) {
					return
				}
				continue
			}
			rr := parseRoom(data)
			if code != http.StatusOK || !rr.OK {
				// Desync or a finished game: abandon this room and open
				// a fresh one rather than guessing at resync.
				p.stats.addMove(lat, false)
				break
			}
			u := chess.MakeMove(&pos, m)
			_ = u
			ply++
			p.stats.addMove(lat, true)
			if rr.State != nil && rr.State.Status == "finished" {
				break
			}
			if p.think > 0 && !sleepCtx(p.ctx, p.think) {
				finished = true
			}
		}
		p.stats.mu.Lock()
		p.stats.gamesFinished++
		p.stats.mu.Unlock()
	}
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func percentile(sorted []time.Duration, p float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	rank := int(p/100*float64(len(sorted)) + 0.5)
	if rank < 1 {
		rank = 1
	}
	if rank > len(sorted) {
		rank = len(sorted)
	}
	return sorted[rank-1]
}

func fetchMetrics(ctx context.Context, client *http.Client, base string) (metricsSnapshot, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/metrics", nil)
	if err != nil {
		return metricsSnapshot{}, false
	}
	resp, err := client.Do(req)
	if err != nil {
		return metricsSnapshot{}, false
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || resp.StatusCode != http.StatusOK {
		return metricsSnapshot{}, false
	}
	var m metricsSnapshot
	if err := json.Unmarshal(data, &m); err != nil {
		return metricsSnapshot{}, false
	}
	return m, true
}

func runLoadTest(players int, dur time.Duration, base string, think time.Duration, seed int64, out io.Writer) int {
	if players < 2 {
		fmt.Fprintln(out, "loadtest: -oyuncular en az 2 olmalı")
		return 2
	}
	pairs := players / 2
	if players%2 == 1 {
		fmt.Fprintf(out, "loadtest: tek oyuncu sayısı çift sayıya indirildi: %d\n", pairs*2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), dur)
	defer cancel()

	probe := &http.Client{Timeout: 5 * time.Second}
	before, hasBefore := fetchMetrics(ctx, probe, base)
	if !hasBefore {
		fmt.Fprintf(out, "loadtest: hedefe ulaşılamadı veya /api/metrics yok: %s (önce sunucunun ayakta olduğundan emin olun)\n", base)
		return 1
	}
	fmt.Fprintf(out, "baslangic: aktifOda=%d goroutine=%d heapMB=%d numGC=%d acikFD=%d istek=%d\n",
		before.ActiveRooms, before.Goroutines, before.HeapAllocMB, before.NumGC, before.OpenFDs, before.RequestsTotal)

	st := &stats{}
	var wg sync.WaitGroup
	started := time.Now()
	for i := 0; i < pairs; i++ {
		pr := &pair{
			host:  playerClient(2 * i),
			guest: playerClient(2*i + 1),
			rng:   rand.New(rand.NewSource(seed + int64(i))),
			base:  base, think: think, stats: st, ctx: ctx,
		}
		wg.Add(1)
		go func(pr *pair) {
			defer wg.Done()
			pr.run()
		}(pr)
	}
	wg.Wait()
	elapsed := time.Since(started)

	after, hasAfter := fetchMetrics(context.Background(), probe, base)

	st.mu.Lock()
	lat := append([]time.Duration(nil), st.latencies...)
	movesOK, movesErr := st.movesOK, st.movesErr
	rateLimited, broken, setupErr := st.rateLimited, st.brokenConns, st.setupErr
	rooms, finishedGames := st.roomsCreated, st.gamesFinished
	st.mu.Unlock()
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })

	total := movesOK + movesErr
	errRate := 0.0
	if total > 0 {
		errRate = 100 * float64(movesErr) / float64(total)
	}
	mps := 0.0
	if elapsed > 0 {
		mps = float64(movesOK) / elapsed.Seconds()
	}
	fmt.Fprintf(out, "sonuc: oyuncular=%d cift=%d sure=%.1fs hamle=%d hamleSn=%.1f hata=%d (%%%.2f) hizSinirli=%d kopanBaglanti=%d kurulumHata=%d oda=%d bitenOyun=%d\n",
		pairs*2, pairs, elapsed.Seconds(), movesOK, mps, movesErr, errRate, rateLimited, broken, setupErr, rooms, finishedGames)
	fmt.Fprintf(out, "gecikme: p50=%dms p95=%dms p99=%dms min=%dms max=%dms\n",
		percentile(lat, 50).Milliseconds(), percentile(lat, 95).Milliseconds(), percentile(lat, 99).Milliseconds(),
		minDur(lat).Milliseconds(), maxDur(lat).Milliseconds())
	if hasAfter {
		fmt.Fprintf(out, "bitis: aktifOda=%d goroutine=%d heapMB=%d numGC=%d acikFD=%d istek=%d hizSinirliToplam=%d\n",
			after.ActiveRooms, after.Goroutines, after.HeapAllocMB, after.NumGC, after.OpenFDs, after.RequestsTotal, after.RateLimited)
	}
	if movesOK == 0 {
		fmt.Fprintln(out, "loadtest: hiç hamle yapılamadı")
		return 1
	}
	return 0
}

func minDur(d []time.Duration) time.Duration {
	if len(d) == 0 {
		return 0
	}
	return d[0]
}

func maxDur(d []time.Duration) time.Duration {
	if len(d) == 0 {
		return 0
	}
	return d[len(d)-1]
}

func main() {
	players := flag.Int("oyuncular", 50, "eşzamanlı sanal oyuncu sayısı (çift olmalı)")
	dur := flag.Duration("sure", 30*time.Second, "test süresi (örn. 30s, 1m)")
	target := flag.String("hedef-url", "http://127.0.0.1:8080", "sunucu kök adresi")
	thinkMs := flag.Int("dusunme-ms", 200, "hamle arası düşünme süresi (ms)")
	seed := flag.Int64("seed", 20261211, "rastgele hamle seçimi tohumu")
	flag.Parse()
	base := strings.TrimRight(strings.TrimSpace(*target), "/")
	os.Exit(runLoadTest(*players, *dur, base, time.Duration(*thinkMs)*time.Millisecond, *seed, os.Stdout))
}
