package ai

import (
	"math"
	"math/rand"
	"sort"
	"sync"
	"time"

	"go-satranc/internal/chess"
)

// The engine's random source is shared by concurrent searches and must not be
// used without synchronisation. All draws go through the helpers below; the
// seed remains injectable so test runs are reproducible.
var searchRNG = struct {
	mu sync.Mutex
	r  *rand.Rand
}{r: rand.New(rand.NewSource(1))}

// SetSearchSeed resets the engine's deterministic random source.
func SetSearchSeed(seed int64) {
	searchRNG.mu.Lock()
	searchRNG.r = rand.New(rand.NewSource(seed))
	searchRNG.mu.Unlock()
}

func rngFloat64() float64 {
	searchRNG.mu.Lock()
	v := searchRNG.r.Float64()
	searchRNG.mu.Unlock()
	return v
}

func rngIntn(n int) int {
	if n <= 0 {
		return 0
	}
	searchRNG.mu.Lock()
	v := searchRNG.r.Intn(n)
	searchRNG.mu.Unlock()
	return v
}

func randomFloat64(local *rand.Rand) float64 {
	if local != nil {
		return local.Float64()
	}
	return rngFloat64()
}

func randomIntn(local *rand.Rand, n int) int {
	if local != nil && n > 0 {
		return local.Intn(n)
	}
	return rngIntn(n)
}

// chooseRootMove applies a level's controlled inaccuracies to the engine's
// final choice. It only ever selects from the legal move list, so randomness
// cannot bypass chess rules. Scores come from the last fully searched depth.
func chooseRootMove(cfg Level, moves []chess.Move, best chess.Move, scores map[chess.Move]int) chess.Move {
	return chooseRootMoveWithRNG(cfg, moves, best, scores, nil)
}

func chooseRootMoveWithRNG(cfg Level, moves []chess.Move, best chess.Move, scores map[chess.Move]int, localRNG *rand.Rand) chess.Move {
	if len(moves) == 0 {
		return best
	}
	if cfg.RandomLegalRate > 0 && randomFloat64(localRNG) < cfg.RandomLegalRate {
		return moves[randomIntn(localRNG, len(moves))]
	}
	if cfg.NoiseCP <= 0 || cfg.SelectionMode == "" || len(scores) == 0 {
		return best
	}
	type scored struct {
		move  chess.Move
		real  int
		noisy int
	}
	candidates := make([]scored, 0, len(moves))
	maxScore := -INF
	for _, m := range moves {
		s, ok := scores[m]
		if !ok {
			s = -INF
		}
		if s > maxScore {
			maxScore = s
		}
		candidates = append(candidates, scored{move: m, real: s})
	}
	for i := range candidates {
		candidates[i].noisy = candidates[i].real + randomIntn(localRNG, 2*cfg.NoiseCP+1) - cfg.NoiseCP
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].noisy != candidates[j].noisy {
			return candidates[i].noisy > candidates[j].noisy
		}
		return candidates[i].real > candidates[j].real
	})

	pool := candidates
	switch cfg.SelectionMode {
	case SelectBounded:
		bounded := make([]scored, 0, len(candidates))
		for _, c := range candidates {
			if c.real >= maxScore-cfg.AccuracyCap {
				bounded = append(bounded, c)
			}
		}
		if len(bounded) > 0 {
			pool = bounded
		}
	case SelectTop3, SelectSoftmax3, SelectSoftmax2:
		if cfg.SampleRate <= 0 || randomFloat64(localRNG) >= cfg.SampleRate {
			return pool[0].move
		}
		n := 2
		if cfg.SelectionMode == SelectTop3 {
			n = 3
		}
		if len(pool) > n {
			pool = pool[:n]
		}
		if cfg.SelectionMode == SelectTop3 {
			return pool[randomIntn(localRNG, len(pool))].move
		}
		temperature := float64(cfg.NoiseCP)
		if temperature < 8 {
			temperature = 8
		}
		weights := make([]float64, len(pool))
		total := 0.0
		for i := range pool {
			w := math.Exp(float64(pool[i].noisy-pool[0].noisy) / temperature)
			weights[i], total = w, total+w
		}
		if total <= 0 {
			return pool[0].move
		}
		pick := randomFloat64(localRNG) * total
		for i, w := range weights {
			pick -= w
			if pick <= 0 {
				return pool[i].move
			}
		}
		return pool[len(pool)-1].move
	}
	// Deterministic modes (best/bounded) prefer the highest noisy score.
	return pool[0].move
}

// IterativeDeepening runs alpha-beta search one depth at a time, returning the
// best move from the last fully completed iteration. It checks deadline and
// cancellation at every node so bullet (1+0) searches never overrun clocks.
func IterativeDeepening(pos chess.Position, cfg Level, deadline time.Time, cancel <-chan struct{}) SearchResult {
	return iterativeDeepening(pos, cfg, deadline, cancel, nil, nil)
}

// iterativeDeepening is the shared implementation. excluded root moves are
// skipped so multi-PV analysis can request distinct candidate lines.
func iterativeDeepening(pos chess.Position, cfg Level, deadline time.Time, cancel <-chan struct{}, excluded map[chess.Move]bool, history map[uint64]int) SearchResult {
	return iterativeDeepeningWithOptions(pos, cfg, deadline, cancel, excluded, history, NewTTSearch(), searchRunOptions{})
}

// iterativeDeepeningWithGen is the shared implementation with an explicit TT
// generation so Lazy SMP workers can reuse each other's entries safely.
func iterativeDeepeningWithGen(pos chess.Position, cfg Level, deadline time.Time, cancel <-chan struct{}, excluded map[chess.Move]bool, history map[uint64]int, gen uint32) SearchResult {
	return iterativeDeepeningWithOptions(pos, cfg, deadline, cancel, excluded, history, gen, searchRunOptions{})
}

// iterativeDeepeningWithOptions is the options-aware implementation. A zero
// searchRunOptions value is byte-for-byte equivalent to the legacy behaviour:
// no node cap and no reporter.
func iterativeDeepeningWithOptions(pos chess.Position, cfg Level, deadline time.Time, cancel <-chan struct{}, excluded map[chess.Move]bool, history map[uint64]int, gen uint32, opts searchRunOptions) SearchResult {
	root := pos.Clone()
	if score, terminal := variantTerminalScore(&root, 0); terminal {
		if opts.reporter != nil {
			opts.reporter(SearchInfo{Depth: 0, Score: score, Mate: mateInFromScore(score), HashFull: ttHashFullPermill()})
		}
		return SearchResult{Score: score}
	}
	all := chess.GenerateLegalMoves(&root)
	moves := make([]chess.Move, 0, len(all))
	for _, m := range all {
		if !excluded[m] {
			moves = append(moves, m)
		}
	}
	if len(moves) == 0 {
		if root.IsAntichess() {
			// A moveless Antichess position is a win for the side to move.
			if opts.reporter != nil {
				opts.reporter(SearchInfo{Depth: 0, Score: MATE, Mate: mateInFromScore(MATE), HashFull: ttHashFullPermill()})
			}
			return SearchResult{Score: MATE}
		}
		// Excluding every root candidate is not checkmate. A genuinely
		// moveless checked position has already been lost by the side to move.
		if len(all) == 0 && chess.InCheck(&root) {
			return SearchResult{Score: -MATE}
		}
		return SearchResult{}
	}

	repeats := make(map[uint64]int, len(history)+1)
	for k, v := range history {
		repeats[k] = v
	}
	// The root counts as one occurrence. Rule-aware draw thresholds live in
	// repetitionDraw: a single prior occurrence is not a draw.
	repeats[root.Hash]++
	var localRNG *rand.Rand
	if cfg.Seed != 0 {
		localRNG = rand.New(rand.NewSource(cfg.Seed))
	}
	s := &searchCtx{deadline: deadline, start: time.Now(), cancel: cancel, cfg: cfg, repeats: repeats, gen: gen,
		nodeLimit: opts.maxNodes}
	if deadline.IsZero() {
		s.deadline = time.Now().Add(cfg.TimeBudget)
	}
	if s.timeUp() {
		return SearchResult{Move: moves[0], Depth: 0}
	}
	if len(moves) == 1 {
		var score int
		u := chess.MakeMove(&root, moves[0])
		s.repeats[root.Hash]++
		noMoves := root.NoLegalMoves()
		inCheck := chess.InCheck(&root)
		if terminalScore, terminal := variantTerminalScore(&root, 1); terminal {
			// After the move it is the opponent's turn, so a terminal score
			// must be negated back into the original mover's perspective.
			score = -terminalScore
		} else if root.IsAntichess() && noMoves {
			// The opponent has no reply, so the opponent wins in Antichess.
			score = -(MATE - 1)
		} else if inCheck && noMoves {
			score = MATE - 1
		} else if noMoves || root.Halfmove >= chess.SeventyFiveMovePlies ||
			(root.IsStandardChess() && chess.InsufficientMaterial(&root)) || repetitionDraw(s.repeats[root.Hash]) {
			score = 0
		} else {
			score = -evaluateForSearch(&root, cfg)
		}
		s.repeats[root.Hash]--
		chess.UnmakeMove(&root, moves[0], u)
		res := SearchResult{Move: moves[0], Score: score, Depth: 1, Nodes: 1}
		if opts.reporter != nil {
			opts.reporter(SearchInfo{Depth: 1, SelDepth: 1, Score: score, Mate: mateInFromScore(score),
				Nodes: 1, TimeMS: time.Since(s.start).Milliseconds(), HashFull: ttHashFullPermill(),
				PV: []string{moveUCI(moves[0])}})
		}
		return res
	}

	best := moves[0]
	bestScore := Evaluate(&root)
	finishedDepth := 0
	prevScore := bestScore
	useAspiration := false
	// Weak and medium levels need comparable scores for every root move so
	// noise/selection can be applied without ever leaving the legal move list.
	rootScores := make(map[chess.Move]int, len(moves))
	exactRoot := cfg.ExactRootScores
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
			if exactRoot {
				// Full window for every move: scores are exact and comparable.
				score = -negamax(s, &root, depth-1, -INF, INF, 1, 0)
			} else if i == 0 {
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
			if exactRoot {
				rootScores[m] = score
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
		clear(rootScores)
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
		useAspiration = !exactRoot
		if opts.reporter != nil {
			opts.reporter(s.info(depth, curScore, rootPV(&root, curBest, gen, 8)))
		}
		if bestScore >= mateThreshold || time.Now().After(s.deadline) {
			break
		}
	}

	// Preserve the legacy flat randomness knob for named profiles, then apply
	// the calibrated ten-level selection on top. Both paths return a move from
	// the legal list only.
	if cfg.Randomness > 0 && randomFloat64(localRNG) < cfg.Randomness {
		best = moves[randomIntn(localRNG, len(moves))]
	}
	if len(rootScores) == len(moves) {
		best = chooseRootMoveWithRNG(cfg, moves, best, rootScores, localRNG)
	}
	if opts.reporter != nil && opts.reportFinal {
		opts.reporter(s.info(finishedDepth, bestScore, rootPV(&root, best, gen, 8)))
	}
	return SearchResult{Move: best, Score: bestScore, Depth: finishedDepth, Nodes: s.nodes}
}
