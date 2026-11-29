package ai

import (
	"math/rand"
	"time"

	"go-satranc/internal/chess"
)

// searchRand is injectable so match runs are reproducible. Production uses a
// fixed seed; callers that need variety may reseed explicitly.
var searchRand = rand.New(rand.NewSource(1))

// SetSearchSeed resets the engine's deterministic random source.
func SetSearchSeed(seed int64) { searchRand = rand.New(rand.NewSource(seed)) }

// IterativeDeepening runs alpha-beta search one depth at a time, returning the
// best move from the last fully completed iteration. It checks deadline and
// cancellation at every node so bullet (1+0) searches never overrun clocks.
func IterativeDeepening(pos chess.Position, cfg Level, deadline time.Time, cancel <-chan struct{}) SearchResult {
	return iterativeDeepening(pos, cfg, deadline, cancel, nil, nil)
}

// iterativeDeepening is the shared implementation. excluded root moves are
// skipped so multi-PV analysis can request distinct candidate lines.
func iterativeDeepening(pos chess.Position, cfg Level, deadline time.Time, cancel <-chan struct{}, excluded map[chess.Move]bool, history map[uint64]int) SearchResult {
	gen := NewTTSearch()
	root := pos.Clone()
	all := chess.GenerateLegalMoves(&root)
	moves := make([]chess.Move, 0, len(all))
	for _, m := range all {
		if !excluded[m] {
			moves = append(moves, m)
		}
	}
	if len(moves) == 0 {
		return SearchResult{}
	}
	if len(moves) == 1 {
		var score int
		u := chess.MakeMove(&root, moves[0])
		if terminalScore, terminal := variantTerminalScore(&root, 1); terminal {
			// After the move it is the opponent's turn, so a terminal score
			// must be negated back into the original mover's perspective.
			score = -terminalScore
		} else if chess.InCheck(&root) && root.NoLegalMoves() {
			score = MATE - 1
		} else {
			score = Evaluate(&root)
		}
		chess.UnmakeMove(&root, moves[0], u)
		return SearchResult{Move: moves[0], Score: score, Depth: 1, Nodes: 1}
	}

	repeats := make(map[uint64]int, len(history)+1)
	for k, v := range history {
		repeats[k] = v
	}
	// The root counts as one occurrence. Rule-aware draw thresholds live in
	// repetitionDraw: a single prior occurrence is not a draw.
	repeats[root.Hash]++
	s := &searchCtx{deadline: deadline, cancel: cancel, cfg: cfg, repeats: repeats, gen: gen}
	if deadline.IsZero() {
		s.deadline = time.Now().Add(cfg.TimeBudget)
	}
	if s.timeUp() {
		return SearchResult{Move: moves[0], Depth: 0}
	}

	best := moves[0]
	bestScore := Evaluate(&root)
	finishedDepth := 0
	prevScore := bestScore
	useAspiration := false
	const aspirationWindow = 50

	searchRoot := func(ordered []chess.Move, depth, alpha, beta int) (chess.Move, int, bool, bool) {
		originalAlpha, originalBeta := alpha, beta
		curBest, curScore := ordered[0], -INF
		for i, m := range ordered {
			if s.timeUp() {
				break
			}
			u := chess.MakeMove(&root, m)
			s.repeats[root.Hash]++
			var score int
			if i == 0 {
				score = -negamax(s, &root, depth-1, -beta, -alpha, 1, 0)
			} else {
				score = -negamax(s, &root, depth-1, -alpha-1, -alpha, 1, 0)
				if score > alpha && score < beta {
					score = -negamax(s, &root, depth-1, -beta, -alpha, 1, 0)
				}
			}
			s.repeats[root.Hash]--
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
			if alpha >= beta {
				break
			}
		}
		return curBest, curScore, curScore <= originalAlpha, curScore >= originalBeta
	}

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
		ttMove, _, _, _ := TTProbeGen(RuleAwareKey(root.Hash, root.Halfmove, repeats[root.Hash]), depth, -INF, INF, 0, gen)
		orderMoves(s, &root, ordered[1:], 0, ttMove)

		alpha, beta := -INF, INF
		if useAspiration && prevScore < mateThreshold && prevScore > -mateThreshold {
			alpha = prevScore - aspirationWindow
			beta = prevScore + aspirationWindow
		}
		curBest, curScore, failLow, failHigh := searchRoot(ordered, depth, alpha, beta)
		if s.stopped {
			break
		}
		if useAspiration && (failLow || failHigh) {
			curBest, curScore, _, _ = searchRoot(ordered, depth, -INF, INF)
			if s.stopped {
				break
			}
		}
		best, bestScore, finishedDepth = curBest, curScore, depth
		prevScore = bestScore
		useAspiration = true
		if bestScore >= mateThreshold || time.Now().After(s.deadline) {
			break
		}
	}

	if cfg.Randomness > 0 && searchRand.Float64() < cfg.Randomness {
		best = moves[searchRand.Intn(len(moves))]
	}
	return SearchResult{Move: best, Score: bestScore, Depth: finishedDepth, Nodes: s.nodes}
}
