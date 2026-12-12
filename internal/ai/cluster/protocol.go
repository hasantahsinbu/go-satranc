// Package cluster implements the Phase 10 distributed search protocol. It is
// a small, bounded TCP protocol: length-prefixed JSON frames, an HMAC
// challenge/response handshake, worker heartbeats and deterministic root-split
// merging. It never exposes pprof or a command channel.
package cluster

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
)

const (
	ProtocolVersion = 1
	MaxFrameBytes   = 1 << 20
	MaxPVMoves      = 256
	MaxTTHints      = 4096
	MaxErrorBytes   = 64 << 10
	MaxWorkers      = 256
	MaxJobs         = 1024
)

// Message is the union wire envelope. Exactly one JSON object per frame.
type Message struct {
	V            int           `json:"v"`
	Type         string        `json:"type"`
	WorkerID     string        `json:"workerId,omitempty"`
	Version      string        `json:"version,omitempty"`
	Threads      int           `json:"threads,omitempty"`
	Features     []string      `json:"features,omitempty"`
	Nonce        string        `json:"nonce,omitempty"`
	Algo         string        `json:"algo,omitempty"`
	MAC          string        `json:"mac,omitempty"`
	SessionID    string        `json:"sessionId,omitempty"`
	HeartbeatMS  int           `json:"heartbeatMs,omitempty"`
	JobTimeoutMS int           `json:"jobTimeoutMs,omitempty"`
	MaxInFlight  int           `json:"maxInFlight,omitempty"`
	Seq          uint64        `json:"seq,omitempty"`
	Load         int           `json:"load,omitempty"`
	JobID        string        `json:"jobId,omitempty"`
	FEN          string        `json:"fen,omitempty"`
	Variant      string        `json:"variant,omitempty"`
	Depth        int           `json:"depth,omitempty"`
	TimeMS       int           `json:"timeMs,omitempty"`
	MultiPV      int           `json:"multiPv,omitempty"`
	Alpha        int           `json:"alpha,omitempty"`
	Beta         int           `json:"beta,omitempty"`
	TTHints      []TTEntryWire `json:"ttHints,omitempty"`
	BestMove     string        `json:"bestMove,omitempty"`
	Score        int           `json:"score,omitempty"`
	Nodes        uint64        `json:"nodes,omitempty"`
	PV           []string      `json:"pv,omitempty"`
	TTEntries    []TTEntryWire `json:"ttEntries,omitempty"`
	ElapsedMS    int64         `json:"elapsedMs,omitempty"`
	Code         string        `json:"code,omitempty"`
	Message      string        `json:"message,omitempty"`
	DeadlineMS   int           `json:"deadlineMs,omitempty"`
	InFlight     int           `json:"inFlight,omitempty"`
	Reason       string        `json:"reason,omitempty"`
}

// TTEntryWire is the bounded transposition-table hint representation. Hints
// are optional and are dropped, never trusted, when malformed.
type TTEntryWire struct {
	Key   uint64 `json:"key"`
	Depth int8   `json:"depth"`
	Score int32  `json:"score"`
	Flag  uint8  `json:"flag"`
	Move  string `json:"move,omitempty"`
}

// ReadFrame reads exactly one bounded frame and decodes one JSON object.
func ReadFrame(r io.Reader) (Message, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return Message{}, err
	}
	n := uint32(hdr[0])<<24 | uint32(hdr[1])<<16 | uint32(hdr[2])<<8 | uint32(hdr[3])
	if n == 0 || n > MaxFrameBytes {
		return Message{}, fmt.Errorf("invalid frame length %d", n)
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return Message{}, fmt.Errorf("short frame: %w", err)
	}
	var msg Message
	if !json.Valid(body) {
		return Message{}, errors.New("frame is not valid UTF-8 JSON")
	}
	dec := json.NewDecoder(strings.NewReader(string(body)))
	if err := dec.Decode(&msg); err != nil {
		return Message{}, err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return Message{}, errors.New("trailing bytes in frame")
	}
	if msg.V != ProtocolVersion || msg.Type == "" {
		return Message{}, errors.New("unknown protocol version or empty type")
	}
	if strings.ContainsAny(msg.Type, " \t\r\n") || len(msg.Type) > 32 {
		return Message{}, errors.New("invalid message type")
	}
	if len(msg.PV) > MaxPVMoves || len(msg.TTHints) > MaxTTHints || len(msg.TTEntries) > MaxTTHints {
		return Message{}, errors.New("message exceeds bounded array")
	}
	if len(msg.FEN) > 4096 || len(msg.Message) > MaxErrorBytes {
		return Message{}, errors.New("message field too large")
	}
	return msg, nil
}

// WriteFrame serialises one message. The caller must serialise writes per
// connection; connWriter below does that.
func WriteFrame(w io.Writer, msg Message) error {
	if msg.V == 0 {
		msg.V = ProtocolVersion
	}
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	if len(data) == 0 || len(data) > MaxFrameBytes {
		return errors.New("frame too large")
	}
	var hdr [4]byte
	n := uint32(len(data))
	hdr[0], hdr[1], hdr[2], hdr[3] = byte(n>>24), byte(n>>16), byte(n>>8), byte(n)
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

// Conn serialises frame writes and exposes a bounded read helper.
type Conn struct {
	net.Conn
	writeMu sync.Mutex
}

func (c *Conn) Send(msg Message) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return WriteFrame(c.Conn, msg)
}

func (c *Conn) Recv() (Message, error) { return ReadFrame(c.Conn) }

// AuthMAC is the exact HMAC input: gs-cluster-v1|nonce|workerId.
func AuthMAC(token, nonce, workerID string) string {
	mac := hmac.New(sha256.New, []byte(token))
	_, _ = mac.Write([]byte("gs-cluster-v1|" + nonce + "|" + workerID))
	return hex.EncodeToString(mac.Sum(nil))
}

func verifyMAC(token, nonce, workerID, got string) bool {
	want := AuthMAC(token, nonce, workerID)
	return subtle.ConstantTimeCompare([]byte(want), []byte(got)) == 1
}

func randomNonce() string {
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

func isLoopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// WorkerConfig configures --worker.
type WorkerConfig struct {
	MasterAddr string
	Token      string
	Threads    int
	Version    string
	WorkerID   string
}

// MasterConfig configures the optional cluster listener.
type MasterConfig struct {
	ListenAddr    string
	Token         string
	MaxWorkers    int
	JobTimeout    time.Duration
	LocalFallback bool
}

// Status is the redacted health projection used by /api/cluster/status.
type Status struct {
	Enabled    bool   `json:"enabled"`
	ListenAddr string `json:"listenAddr,omitempty"`
	Workers    int    `json:"workers"`
	ActiveJobs int    `json:"activeJobs"`
	Completed  uint64 `json:"completed"`
	Failed     uint64 `json:"failed"`
	Draining   bool   `json:"draining"`
	LastError  string `json:"lastError,omitempty"`
}

// Result is the merged root result.
type Result struct {
	BestMove string
	Score    int
	Depth    int
	Nodes    uint64
	PV       []string
}

type workerState struct {
	id       string
	conn     *Conn
	features map[string]bool
	inFlight int
	lastSeen time.Time
}

type pendingJob struct {
	rootMove chess.Move
	fen      string
	result   chan Message
	done     bool
}

// Master owns the worker registry and job fan-out. Its mutex is never held
// during socket I/O or search.
type Master struct {
	cfg     MasterConfig
	mu      sync.Mutex
	workers map[string]*workerState
	pending map[string]*pendingJob
	ln      net.Listener
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	closed  bool
	stats   struct {
		completed, failed uint64
		lastError         string
	}
}

// NewMaster validates and constructs a master. A non-loopback listener
// without a token is refused so an open LAN search port cannot be an oracle.
func NewMaster(cfg MasterConfig) (*Master, error) {
	if cfg.MaxWorkers <= 0 || cfg.MaxWorkers > MaxWorkers {
		cfg.MaxWorkers = 16
	}
	if cfg.JobTimeout <= 0 {
		cfg.JobTimeout = 10 * time.Second
	}
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = "127.0.0.1:0"
	}
	if !isLoopback(cfg.ListenAddr) && cfg.Token == "" {
		return nil, errors.New("non-loopback cluster listener requires a token")
	}
	return &Master{cfg: cfg, workers: make(map[string]*workerState), pending: make(map[string]*pendingJob)}, nil
}

// Start binds and starts the accept loop.
func (m *Master) Start(ctx context.Context) error {
	m.mu.Lock()
	if m.ln != nil {
		m.mu.Unlock()
		return errors.New("master already started")
	}
	m.ctx, m.cancel = context.WithCancel(ctx)
	m.mu.Unlock()
	ln, err := net.Listen("tcp", m.cfg.ListenAddr)
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.ln = ln
	m.mu.Unlock()
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			m.mu.Lock()
			if m.closed {
				m.mu.Unlock()
				_ = c.Close()
				return
			}
			m.wg.Add(1)
			m.mu.Unlock()
			go func() {
				defer m.wg.Done()
				m.handleConn(c)
			}()
		}
	}()
	return nil
}

// Addr returns the bound listener address.
func (m *Master) Addr() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ln == nil {
		return ""
	}
	return m.ln.Addr().String()
}

// Close stops accepting, cancels jobs and joins every goroutine.
func (m *Master) Close() error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	m.closed = true
	if m.cancel != nil {
		m.cancel()
	}
	if m.ln != nil {
		_ = m.ln.Close()
	}
	workers := make([]*workerState, 0, len(m.workers))
	for id, w := range m.workers {
		workers = append(workers, w)
		delete(m.workers, id)
	}
	m.mu.Unlock()
	for _, w := range workers {
		_ = w.conn.Close()
	}
	m.wg.Wait()
	return nil
}

// Status returns a redacted snapshot.
func (m *Master) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return Status{Enabled: true, ListenAddr: m.AddrLocked(), Workers: len(m.workers),
		ActiveJobs: len(m.pending), Completed: m.stats.completed, Failed: m.stats.failed,
		Draining: m.closed, LastError: m.stats.lastError}
}

func (m *Master) AddrLocked() string {
	if m.ln == nil {
		return ""
	}
	return m.ln.Addr().String()
}

func (m *Master) handleConn(c net.Conn) {
	conn := &Conn{Conn: c}
	defer func() { _ = conn.Close() }()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	hello, err := conn.Recv()
	if err != nil || hello.Type != "hello" || hello.WorkerID == "" {
		return
	}
	nonce := randomNonce()
	if err := conn.Send(Message{Type: "challenge", Nonce: nonce, Algo: "hmac-sha256"}); err != nil {
		return
	}
	auth, err := conn.Recv()
	if err != nil || auth.Type != "auth" || auth.WorkerID != hello.WorkerID ||
		!verifyMAC(m.cfg.Token, nonce, hello.WorkerID, auth.MAC) {
		_ = conn.Send(Message{Type: "error", Code: "auth", Message: "authentication failed"})
		return
	}
	m.mu.Lock()
	if _, exists := m.workers[hello.WorkerID]; exists {
		m.mu.Unlock()
		_ = conn.Send(Message{Type: "error", Code: "duplicate", Message: "worker already connected"})
		return
	}
	if len(m.workers) >= m.cfg.MaxWorkers {
		m.mu.Unlock()
		_ = conn.Send(Message{Type: "error", Code: "busy", Message: "worker limit reached"})
		return
	}
	w := &workerState{id: hello.WorkerID, conn: conn, features: map[string]bool{}, lastSeen: time.Now()}
	for _, f := range hello.Features {
		w.features[f] = true
	}
	m.workers[hello.WorkerID] = w
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.workers, hello.WorkerID)
		m.mu.Unlock()
	}()
	_ = conn.Send(Message{Type: "welcome", SessionID: randomNonce(), HeartbeatMS: 5000,
		JobTimeoutMS: int(m.cfg.JobTimeout / time.Millisecond), MaxInFlight: 1})
	_ = c.SetDeadline(time.Time{})
	lastHB := time.Now()
	for {
		msg, err := conn.Recv()
		if err != nil {
			return
		}
		w.lastSeen = time.Now()
		switch msg.Type {
		case "heartbeat":
			_ = conn.Send(Message{Type: "heartbeat", Seq: msg.Seq, Load: 0})
		case "accepted":
		case "progress":
			// Progress is informational; bounded PV already validated on read.
		case "result":
			m.deliverResult(hello.WorkerID, msg)
		case "drained":
			return
		case "bye":
			return
		case "error":
			m.mu.Lock()
			m.stats.lastError = msg.Code
			m.mu.Unlock()
		default:
			_ = conn.Send(Message{Type: "error", Code: "unknown", Message: "unknown message type"})
			return
		}
		if time.Since(lastHB) > 15*time.Second && time.Since(w.lastSeen) > 15*time.Second {
			return
		}
	}
}

func (m *Master) deliverResult(workerID string, msg Message) {
	m.mu.Lock()
	j, ok := m.pending[msg.JobID]
	if ok && !j.done {
		j.done = true
		delete(m.pending, msg.JobID)
		j.result <- msg
	}
	m.mu.Unlock()
}

// abandonPending reaps a job whose waiter timed out or was cancelled
// (MINIPRO-4). Without it the pending entry leaked forever when a worker
// never answered, so ActiveJobs grew without bound and a late result
// could still be delivered into a channel nobody reads. Serialised with
// deliverResult by m.mu: whichever runs first wins, the other no-ops.
func (m *Master) abandonPending(jobID string) {
	m.mu.Lock()
	if j, ok := m.pending[jobID]; ok {
		j.done = true
		delete(m.pending, jobID)
	}
	m.mu.Unlock()
}

func (m *Master) acquireWorker(ctx context.Context, forMove string) *workerState {
	deadline := time.Now().Add(m.cfg.JobTimeout)
	for {
		m.mu.Lock()
		var chosen *workerState
		for _, w := range m.workers {
			if w.inFlight == 0 {
				chosen = w
				break
			}
		}
		if chosen != nil {
			chosen.inFlight++
			m.mu.Unlock()
			return chosen
		}
		m.mu.Unlock()
		if time.Now().After(deadline) || ctx.Err() != nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func (m *Master) releaseWorker(w *workerState) {
	m.mu.Lock()
	if w != nil && w.inFlight > 0 {
		w.inFlight--
	}
	m.mu.Unlock()
}

// Search performs a deterministic root split. Each root move becomes a child
// position job; worker scores are from the child's side to move, so the root
// score is their negation. Missing/failed subsets are re-run locally.
func (m *Master) Search(ctx context.Context, fen string, depth int, timeMS int) (Result, error) {
	pos, err := chess.FromFEN(fen)
	if err != nil {
		return Result{}, err
	}
	variant := chess.NormalizeVariant(pos.Variant)
	moves := chess.GenerateLegalMoves(&pos)
	if len(moves) == 0 {
		return Result{}, errors.New("no legal root moves")
	}
	if depth < 1 {
		depth = 1
	}
	if depth > 12 {
		depth = 12
	}
	if timeMS <= 0 || timeMS > 60000 {
		timeMS = 1000
	}
	type candidate struct {
		move  chess.Move
		score int
		nodes uint64
		pv    []string
		local bool
	}
	results := make([]candidate, len(moves))
	var wg sync.WaitGroup
	for i, mv := range moves {
		child := pos.Clone()
		u := chess.MakeMove(&child, mv)
		childFEN := child.FEN()
		_ = u
		worker := m.acquireWorker(ctx, ucify(mv))
		if worker == nil {
			results[i] = candidate{move: mv, local: true}
			continue
		}
		jobID := randomNonce()
		ch := make(chan Message, 1)
		m.mu.Lock()
		if len(m.pending) >= MaxJobs {
			m.mu.Unlock()
			m.releaseWorker(worker)
			results[i] = candidate{move: mv, local: true}
			continue
		}
		m.pending[jobID] = &pendingJob{rootMove: mv, fen: childFEN, result: ch}
		m.mu.Unlock()
		job := Message{Type: "job", JobID: jobID, FEN: childFEN, Variant: variant,
			Depth: depth - 1, TimeMS: timeMS, MultiPV: 1}
		_ = worker.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if err := worker.conn.Send(job); err != nil {
			m.mu.Lock()
			delete(m.pending, jobID)
			m.mu.Unlock()
			m.releaseWorker(worker)
			results[i] = candidate{move: mv, local: true}
			continue
		}
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			defer m.releaseWorker(worker)
			select {
			case res := <-ch:
				if res.Type != "result" || !legalResultMove(childFEN, res.BestMove) {
					results[idx] = candidate{move: moves[idx], local: true}
					return
				}
				results[idx] = candidate{move: moves[idx], score: -res.Score,
					nodes: res.Nodes, pv: append([]string{ucify(moves[idx])}, res.PV...)}
			case <-time.After(m.cfg.JobTimeout):
				m.abandonPending(jobID)
				results[idx] = candidate{move: moves[idx], local: true}
			case <-ctx.Done():
				m.abandonPending(jobID)
				results[idx] = candidate{move: moves[idx], local: true}
			}
		}(i)
	}
	wg.Wait()
	// Local fallback for subsets that could not be searched remotely.
	cfg := ai.Level{Name: "cluster-local", MaxDepth: depth, TimeBudget: time.Duration(timeMS) * time.Millisecond}
	for i := range results {
		if !results[i].local {
			continue
		}
		child := pos.Clone()
		chess.MakeMove(&child, moves[i])
		deadline := time.Now().Add(time.Duration(timeMS) * time.Millisecond)
		r := ai.SearchDetailed(child, cfg, deadline, ctx.Done())
		results[i].score = -r.Score
		results[i].nodes = r.Nodes
		if r.Move.From != 0 || r.Move.To != 0 {
			results[i].pv = []string{ucify(moves[i]), ucify(r.Move)}
		}
	}
	best := 0
	for i := 1; i < len(results); i++ {
		if better(results[i].score, results[i].move, results[best].score, results[best].move) {
			best = i
		}
	}
	m.mu.Lock()
	m.stats.completed++
	m.mu.Unlock()
	return Result{BestMove: ucify(results[best].move), Score: results[best].score,
		Depth: depth, Nodes: results[best].nodes, PV: results[best].pv}, nil
}

func better(score int, move chess.Move, bestScore int, bestMove chess.Move) bool {
	if score != bestScore {
		return score > bestScore
	}
	return ucify(move) < ucify(bestMove)
}

func ucify(m chess.Move) string {
	if m.Flags.Has(chess.FlagDrop) {
		return strings.ToUpper(chess.PieceLetter(m.Promo)) + "@" + chess.SquareName(m.To)
	}
	out := chess.SquareName(m.From) + chess.SquareName(m.To)
	if m.Flags.Has(chess.FlagPromotion) && m.Promo != chess.Empty {
		out += strings.ToLower(chess.PieceLetter(m.Promo))
	}
	return out
}

func legalResultMove(fen, uci string) bool {
	pos, err := chess.FromFEN(fen)
	if err != nil {
		return false
	}
	for _, m := range chess.GenerateLegalMoves(&pos) {
		if ucify(m) == uci {
			return true
		}
	}
	return false
}
