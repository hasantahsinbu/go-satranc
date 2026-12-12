package cluster

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"net"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
)

// RunWorker connects, authenticates and serves search jobs until ctx is
// cancelled or the master drains it. It never opens storage or HTTP.
func RunWorker(ctx context.Context, cfg WorkerConfig) error {
	if _, _, err := net.SplitHostPort(cfg.MasterAddr); err != nil {
		return fmt.Errorf("invalid master address: %w", err)
	}
	cfg.MasterAddr = strings.TrimSpace(cfg.MasterAddr)
	if strings.Contains(cfg.MasterAddr, "://") {
		return errors.New("master address must be host:port, not a URL")
	}
	if cfg.Threads <= 0 {
		cfg.Threads = 1
	}
	if cfg.WorkerID == "" {
		cfg.WorkerID = "w-" + randomNonce()[:12]
	}
	backoff := 250 * time.Millisecond
	for {
		if ctx.Err() != nil {
			return nil
		}
		err := runWorkerSession(ctx, cfg)
		if ctx.Err() != nil {
			return nil
		}
		if err == errDrained {
			return nil
		}
		// Exponential backoff with jitter; never busy-loop on a dead master.
		jitter := time.Duration(rand.Int63n(int64(backoff/2 + 1)))
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(backoff + jitter):
		}
		backoff *= 2
		if backoff > 30*time.Second {
			backoff = 30 * time.Second
		}
	}
}

var errDrained = errors.New("worker drained")

func runWorkerSession(ctx context.Context, cfg WorkerConfig) error {
	d := net.Dialer{Timeout: 10 * time.Second}
	c, err := d.DialContext(ctx, "tcp", cfg.MasterAddr)
	if err != nil {
		return err
	}
	conn := &Conn{Conn: c}
	defer func() { _ = conn.Close() }()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	if err := conn.Send(Message{Type: "hello", WorkerID: cfg.WorkerID, Version: cfg.Version,
		Threads: cfg.Threads, Features: []string{"standard", "chess960", "threecheck", "koth", "atomic", "crazyhouse", "antichess"},
		Nonce: randomNonce()}); err != nil {
		return err
	}
	challenge, err := conn.Recv()
	if err != nil || challenge.Type != "challenge" || challenge.Nonce == "" {
		return errors.New("invalid cluster challenge")
	}
	if err := conn.Send(Message{Type: "auth", WorkerID: cfg.WorkerID,
		MAC: AuthMAC(cfg.Token, challenge.Nonce, cfg.WorkerID)}); err != nil {
		return err
	}
	welcome, err := conn.Recv()
	if err != nil || welcome.Type != "welcome" {
		return errors.New("cluster authentication rejected")
	}
	_ = c.SetDeadline(time.Time{})
	maxInFlight := welcome.MaxInFlight
	if maxInFlight < 1 || maxInFlight > 2 {
		maxInFlight = 1
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	inFlight := 0
	cache := make(map[string]Message)
	cancelJobs := make(map[string]context.CancelFunc)
	sessionCtx, cancel := context.WithCancel(ctx)
	defer func() {
		cancel()
		wg.Wait()
	}()
	heartbeatMs := welcome.HeartbeatMS
	if heartbeatMs < 1000 || heartbeatMs > 60000 {
		heartbeatMs = 5000
	}
	hbDone := make(chan struct{})
	go func() {
		defer close(hbDone)
		ticker := time.NewTicker(time.Duration(heartbeatMs) * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				mu.Lock()
				load := inFlight
				mu.Unlock()
				_ = conn.Send(Message{Type: "heartbeat", Load: load})
			case <-sessionCtx.Done():
				return
			}
		}
	}()
	defer func() { cancel(); <-hbDone }()
	for {
		msg, err := conn.Recv()
		if err != nil {
			return err
		}
		switch msg.Type {
		case "heartbeat":
			// The master's heartbeat is answered by our own ticker; echo the
			// sequence so the master can observe liveness.
			_ = conn.Send(Message{Type: "heartbeat", Seq: msg.Seq})
		case "job":
			mu.Lock()
			if prior, ok := cache[msg.JobID]; ok {
				mu.Unlock()
				_ = conn.Send(prior)
				continue
			}
			if inFlight >= maxInFlight {
				mu.Unlock()
				_ = conn.Send(Message{Type: "error", JobID: msg.JobID, Code: "busy", Message: "worker busy"})
				continue
			}
			inFlight++
			jobCtx, jobCancel := context.WithCancel(sessionCtx)
			cancelJobs[msg.JobID] = jobCancel
			mu.Unlock()
			_ = conn.Send(Message{Type: "accepted", JobID: msg.JobID})
			wg.Add(1)
			go func(job Message) {
				defer wg.Done()
				defer func() {
					mu.Lock()
					inFlight--
					delete(cancelJobs, job.JobID)
					mu.Unlock()
					jobCancel()
				}()
				res := searchJob(jobCtx, job, cfg.Threads)
				mu.Lock()
				cache[job.JobID] = res
				if len(cache) > 64 {
					for k := range cache {
						if k != job.JobID {
							delete(cache, k)
							break
						}
					}
				}
				mu.Unlock()
				_ = conn.Send(res)
			}(msg)
		case "cancel":
			mu.Lock()
			if cancel, ok := cancelJobs[msg.JobID]; ok {
				cancel()
			}
			mu.Unlock()
		case "drain":
			deadline := time.Duration(msg.DeadlineMS) * time.Millisecond
			if deadline <= 0 {
				deadline = 5 * time.Second
			}
			done := make(chan struct{})
			go func() {
				wg.Wait()
				close(done)
			}()
			select {
			case <-done:
			case <-time.After(deadline):
				cancel()
			}
			mu.Lock()
			n := inFlight
			mu.Unlock()
			_ = conn.Send(Message{Type: "drained", InFlight: n})
			return errDrained
		case "bye":
			return nil
		case "error":
			if msg.Code == "auth" || msg.Code == "duplicate" {
				return errors.New("master rejected worker: " + msg.Code)
			}
		}
	}
}

// applyJobVariant makes the FEN and the explicit wire variant agree. A child
// FEN normally carries its own marker; the explicit field is still checked so
// a worker can never silently analyse an Atomic/Three-Check position under
// orthodox rules.
func applyJobVariant(pos *chess.Position, variant string) error {
	variant = strings.TrimSpace(variant)
	if variant == "" {
		return nil
	}
	normalized := chess.NormalizeVariant(variant)
	if !chess.IsVariantValid(normalized) {
		return errors.New("unknown variant")
	}
	fromFEN := chess.NormalizeVariant(pos.Variant)
	if fromFEN != string(chess.VariantStandard) && fromFEN != normalized {
		return errors.New("FEN/variant mismatch")
	}
	if normalized == string(chess.VariantAntichess) {
		// Antichess FENs never carry castling rights; normalising an explicit
		// variant must not leave orthodox castling moves reachable.
		pos.Castling = 0
	}
	pos.Variant = normalized
	pos.Hash = pos.ComputeHash()
	return nil
}

func searchJob(ctx context.Context, job Message, threads int) Message {
	started := time.Now()
	pos, err := chess.FromFEN(job.FEN)
	if err != nil {
		return Message{Type: "error", JobID: job.JobID, Code: "fen", Message: "invalid FEN"}
	}
	if err := applyJobVariant(&pos, job.Variant); err != nil {
		return Message{Type: "error", JobID: job.JobID, Code: "variant", Message: err.Error()}
	}
	moves := chess.GenerateLegalMoves(&pos)
	if len(moves) == 0 {
		return Message{Type: "error", JobID: job.JobID, Code: "nomove", Message: "no legal moves"}
	}
	depth := job.Depth
	if depth < 1 {
		depth = 1
	}
	if depth > 12 {
		depth = 12
	}
	timeMS := job.TimeMS
	if timeMS <= 0 || timeMS > 60000 {
		timeMS = 1000
	}
	cfg := ai.Level{Name: "cluster-worker", MaxDepth: depth, TimeBudget: time.Duration(timeMS) * time.Millisecond}
	deadline := time.Now().Add(time.Duration(timeMS) * time.Millisecond)
	r := ai.SearchDetailed(pos, cfg, deadline, ctx.Done())
	if r.Move.From == 0 && r.Move.To == 0 && r.Move.Promo == 0 {
		r.Move = moves[0]
	}
	pv := []string{ucify(r.Move)}
	return Message{Type: "result", JobID: job.JobID, BestMove: ucify(r.Move), Score: r.Score,
		Depth: r.Depth, Nodes: r.Nodes, PV: pv, ElapsedMS: time.Since(started).Milliseconds()}
}
