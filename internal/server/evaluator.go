package server

import (
	"context"
	"sync"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
)

// evalJob is one asynchronous analysis request. gen identifies the position
// generation on the owning game; a newer move invalidates older jobs.
type evalJob struct {
	game   *Game
	gen    uint64
	pos    chess.Position
	fen    string
	ctx    context.Context
	cancel context.CancelFunc
}

// Evaluator is a small worker pool that runs deep searches off the request
// goroutine. Moves are applied immediately and the evaluation bar is updated
// when a search completes.
type Evaluator struct {
	jobs    chan evalJob
	workers int
	once    sync.Once
}

func newEvaluator(workers int) *Evaluator {
	return &Evaluator{jobs: make(chan evalJob, 64), workers: workers}
}

var defaultEvaluator = newEvaluator(2)

// abandonJob cancels a job that will never run and clears the game's pending
// flag so the evaluation bar does not report "analyzing" forever.
func abandonJob(job evalJob) {
	if job.cancel != nil {
		job.cancel()
	}
	if job.game == nil {
		return
	}
	job.game.mu.Lock()
	if job.gen == job.game.evalGen {
		job.game.evalPending = false
	}
	job.game.mu.Unlock()
}

// Submit queues a job. When the queue is full the oldest pending job is
// dropped and cancelled so the worker always prefers fresh positions.
func (e *Evaluator) Submit(job evalJob) {
	e.once.Do(e.start)
	select {
	case e.jobs <- job:
		return
	default:
	}
	select {
	case old := <-e.jobs:
		abandonJob(old)
	default:
	}
	select {
	case e.jobs <- job:
	default:
		abandonJob(job)
	}
}

func (e *Evaluator) start() {
	for i := 0; i < e.workers; i++ {
		go func() {
			for job := range e.jobs {
				if job.ctx.Err() != nil {
					abandonJob(job)
					continue
				}
				deadline := time.Now().Add(ai.Analysis.TimeBudget)
				ev, result := ai.Analyze(job.pos, ai.Analysis, deadline, job.ctx.Done())
				if job.ctx.Err() != nil {
					abandonJob(job)
					continue
				}
				job.game.mu.Lock()
				if job.gen == job.game.evalGen && job.fen == job.game.pos.FEN() {
					job.game.deepEval = ev
					job.game.deepEvalHash = job.pos.Hash
					job.game.deepEvalDepth = result.Depth
					job.game.deepBestMove = result.Move
					job.game.evalPending = false
				}
				job.game.mu.Unlock()
			}
		}()
	}
}
