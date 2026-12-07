package ai

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/chess"
)

// MaxSearchWorkers caps Lazy SMP helper threads. Above four workers the shared
// transposition table contention outweighs the extra nodes on typical phones.
const MaxSearchWorkers = 4

// ConfiguredSearchWorkers resolves the worker count from an explicit profile
// value or CHESS_THREADS, clamped to [1, min(4, NumCPU)].
func ConfiguredSearchWorkers(cfg Level) int {
	n := cfg.Workers
	if n <= 0 {
		if value := strings.TrimSpace(os.Getenv("CHESS_THREADS")); value != "" {
			if parsed, err := strconv.Atoi(value); err == nil {
				n = parsed
			}
		}
	}
	return clampWorkers(n)
}

func clampWorkers(n int) int {
	if n < 1 {
		return 1
	}
	if n > MaxSearchWorkers {
		n = MaxSearchWorkers
	}
	if cores := runtime.NumCPU(); cores > 0 && n > cores {
		n = cores
	}
	return n
}

// parallelOutcome is one worker's completed iterative-deepening result.
type parallelOutcome struct {
	res SearchResult
	idx int
}

// parallelSearch runs independent Lazy SMP workers over the same root and a
// shared transposition-table generation. Selection is deterministic: deepest
// completed iteration, then highest score, then earliest root move.
func parallelSearch(pos chess.Position, cfg Level, deadline time.Time, cancel <-chan struct{}, history map[uint64]int, workers int) SearchResult {
	return parallelSearchWithOptions(pos, cfg, deadline, cancel, history, workers, searchRunOptions{})
}

func parallelSearchWithOptions(pos chess.Position, cfg Level, deadline time.Time, cancel <-chan struct{}, history map[uint64]int, workers int, opts searchRunOptions) SearchResult {
	workers = clampWorkers(workers)
	if opts.maxNodes > 0 && uint64(workers) > opts.maxNodes {
		workers = int(opts.maxNodes)
		if workers < 1 {
			workers = 1
		}
	}
	if workers <= 1 {
		return iterativeDeepeningWithOptions(pos, cfg, deadline, cancel, nil, history, NewTTSearch(), opts)
	}
	root := pos.Clone()
	rootMoves := chess.GenerateLegalMoves(&root)
	if len(rootMoves) == 0 {
		return iterativeDeepeningWithOptions(pos, cfg, deadline, cancel, nil, history, NewTTSearch(), opts)
	}
	index := make(map[chess.Move]int, len(rootMoves))
	for i, m := range rootMoves {
		index[m] = i
	}
	gen := NewTTSearch()
	searchStart := time.Now()
	outcomes := make([]parallelOutcome, workers)
	// Reporters are serialised and forward only increasing completed depths.
	// This keeps `info` lines monotonic even though workers finish out of order.
	var reportMu sync.Mutex
	reportedDepth := -1
	workerReporter := func(info SearchInfo) {
		if opts.reporter == nil {
			return
		}
		reportMu.Lock()
		if info.Depth > reportedDepth {
			reportedDepth = info.Depth
			opts.reporter(info)
		}
		reportMu.Unlock()
	}
	// Split the aggregate node budget. Each worker checks its own share in the
	// hot path, so the total never exceeds MaxNodes by more than rounding.
	perWorkerNodes := uint64(0)
	if opts.maxNodes > 0 {
		perWorkerNodes = opts.maxNodes / uint64(workers)
		if perWorkerNodes == 0 {
			perWorkerNodes = 1
		}
	}
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(worker int) {
			defer wg.Done()
			local := cfg
			// Vary only harmless ordering noise. Workers still share the same
			// authoritative deadline, cancellation channel and TT generation.
			if local.Seed == 0 {
				local.Seed = int64(worker + 1)
			} else {
				local.Seed += int64(worker)
			}
			localOpts := opts
			localOpts.maxNodes = perWorkerNodes
			localOpts.reporter = workerReporter
			localOpts.reportFinal = false
			res := iterativeDeepeningWithOptions(pos, local, deadline, cancel, nil, history, gen, localOpts)
			outcomes[worker] = parallelOutcome{res: res, idx: worker}
		}(i)
	}
	wg.Wait()
	best := outcomes[0]
	for _, candidate := range outcomes[1:] {
		if betterParallelResult(candidate.res, best.res, index) {
			best = candidate
		}
	}
	if opts.reporter != nil && opts.reportFinal {
		elapsed := time.Since(searchStart).Milliseconds()
		nps := uint64(0)
		if elapsed > 0 {
			nps = best.res.Nodes * 1000 / uint64(elapsed)
		}
		opts.reporter(SearchInfo{
			Depth: best.res.Depth, SelDepth: best.res.Depth, Score: best.res.Score,
			Mate: mateInFromScore(best.res.Score), Nodes: best.res.Nodes,
			TimeMS: elapsed, NPS: nps, HashFull: ttHashFullPermill(),
			PV: rootPV(&root, best.res.Move, gen, 8),
		})
	}
	return best.res
}

func betterParallelResult(a, b SearchResult, index map[chess.Move]int) bool {
	if a.Depth != b.Depth {
		return a.Depth > b.Depth
	}
	if a.Score != b.Score {
		return a.Score > b.Score
	}
	ai, aok := index[a.Move]
	bi, bok := index[b.Move]
	if aok && bok {
		return ai < bi
	}
	if aok != bok {
		return aok
	}
	return chess.SquareName(a.Move.From) < chess.SquareName(b.Move.From)
}

// SearchParallelWithHistory is the public Lazy SMP entry point used by the
// server when a profile requests more than one worker.
func SearchParallelWithHistory(pos chess.Position, cfg Level, deadline time.Time, cancel <-chan struct{}, history map[uint64]int, workers int) SearchResult {
	return SearchParallelWithOptions(pos, cfg, deadline, cancel, history, workers, SearchOptions{})
}

// SearchParallelWithOptions is the additive Lazy SMP entry point used by UCI.
// The final report always uses the deepest completed worker, never a partial
// sweep, and node limits are divided across the worker pool.
func SearchParallelWithOptions(pos chess.Position, cfg Level, deadline time.Time, cancel <-chan struct{}, history map[uint64]int, workers int, opts SearchOptions) SearchResult {
	if !acquireSearchSlot(cancel, deadline) {
		if opts.Reporter != nil {
			opts.Reporter(SearchInfo{Depth: 0, HashFull: ttHashFullPermill()})
		}
		return SearchResult{Move: legalFallback(pos), Depth: 0}
	}
	defer releaseSearchSlot()
	run := searchRunOptions{maxNodes: opts.MaxNodes, reporter: opts.Reporter, reportFinal: true}
	return parallelSearchWithOptions(pos, cfg, deadline, cancel, history, workers, run)
}
