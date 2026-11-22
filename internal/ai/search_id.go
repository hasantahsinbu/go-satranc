package ai

import (
	"math/rand"
	"time"

	"go-satranc/internal/chess"
)

// IterativeDeepening runs alpha-beta search one depth at a time, returning the
// best move from the last fully completed iteration. It checks deadline and
// cancellation at every node so bullet (1+0) searches never overrun clocks.
func IterativeDeepening(pos chess.Position, cfg Level, deadline time.Time, cancel <-chan struct{}) SearchResult {
	StartSearch()
	root := pos.Clone()
	moves := chess.GenerateLegalMoves(&root)
	if len(moves) == 0 {
		return SearchResult{}
	}
	if len(moves) == 1 {
		score := Evaluate(&root)
		u := chess.MakeMove(&root, moves[0])
		if chess.InCheck(&root) && root.NoLegalMoves() {
			score = MATE - 1
		}
		if w := chess.ThreeCheckResult(&root); w != 0 && w == root.STM.Opponent() {
			score = MATE - 1
		}
		chess.UnmakeMove(&root, moves[0], u)
		return SearchResult{Move: moves[0], Score: score, Depth: 1, Nodes: 1}
	}

	s := &searchCtx{deadline: deadline, cancel: cancel, cfg: cfg}
	if deadline.IsZero() {
		s.deadline = time.Now().Add(cfg.TimeBudget)
	}
	if s.timeUp() {
		return SearchResult{Move: moves[0], Depth: 0}
	}

	best := moves[0]
	bestScore := Evaluate(&root)
	finishedDepth := 0

	for depth := 1; depth <= cfg.MaxDepth; depth++ {
		if s.timeUp() {
			break
		}
		ordered := append([]chess.Move(nil), moves...)
		for i, m := range ordered {
			if m == best {
				ordered[0], ordered[i] = ordered[i], ordered[0]
				break
			}
		}
		ttMove, _, _, _ := TTProbe(root.Hash, depth, -INF, INF, 0)
		orderMoves(s, &root, ordered[1:], 0, ttMove)

		alpha, beta := -INF, INF
		curBest, curScore := ordered[0], -INF
		for _, m := range ordered {
			if s.timeUp() {
				break
			}
			u := chess.MakeMove(&root, m)
			score := -negamax(s, &root, depth-1, -beta, -alpha, 1)
			chess.UnmakeMove(&root, m, u)
			if s.stopped {
				break
			}
			if score > curScore {
				curScore, curBest = score, m
			}
			if score > alpha {
				alpha = score
			}
		}
		if s.stopped {
			break
		}
		best, bestScore, finishedDepth = curBest, curScore, depth
		if bestScore >= mateThreshold || time.Now().After(s.deadline) {
			break
		}
	}

	if cfg.Randomness > 0 && rand.Float64() < cfg.Randomness {
		best = moves[rand.Intn(len(moves))]
	}
	return SearchResult{Move: best, Score: bestScore, Depth: finishedDepth, Nodes: s.nodes}
}
