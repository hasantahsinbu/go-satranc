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
	workers = clampWorkers(workers)
	if workers <= 1 {
		return iterativeDeepening(pos, cfg, deadline, cancel, nil, history)
	}
	root := pos.Clone()
	rootMoves := chess.GenerateLegalMoves(&root)
	if len(rootMoves) == 0 {
		return iterativeDeepening(pos, cfg, deadline, cancel, nil, history)
	}
	index := make(map[chess.Move]int, len(rootMoves))
	for i, m := range rootMoves {
		index[m] = i
	}
	gen := NewTTSearch()
	outcomes := make([]parallelOutcome, workers)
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
			res := iterativeDeepeningWithGen(pos, local, deadline, cancel, nil, history, gen)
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
	if !acquireSearchSlot(cancel, deadline) {
		return SearchResult{Move: legalFallback(pos), Depth: 0}
	}
	defer releaseSearchSlot()
	return parallelSearch(pos, cfg, deadline, cancel, history, workers)
}
