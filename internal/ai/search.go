package ai

import (
	"sort"
	"time"

	"go-satranc/internal/chess"
)

const (
	INF           = 1_000_000
	MATE          = 30_000
	mateThreshold = MATE - 1000
)

type searchCtx struct {
	deadline  time.Time
	start     time.Time
	stopped   bool
	nodes     uint64
	nodeLimit uint64 // 0 = unlimited
	maxPly    int
	ttHits    uint64
	cfg       Level
	cancel    <-chan struct{}
	killers   [128][2]chess.Move
	history   [2][128][128]int32
	counter   [2][128]chess.Move
	repeats   map[uint64]int
	gen       uint32 // this search's TT generation token
}

func (s *searchCtx) timeUp() bool {
	if s.stopped {
		return true
	}
	if s.nodeLimit > 0 && s.nodes >= s.nodeLimit {
		s.stopped = true
		return true
	}
	if s.cancel != nil {
		select {
		case <-s.cancel:
			s.stopped = true
			return true
		default:
		}
	}
	if time.Now().After(s.deadline) {
		s.stopped = true
	}
	return s.stopped
}

func (s *searchCtx) notePly(ply int) {
	if ply > s.maxPly {
		s.maxPly = ply
	}
}

func scoreMove(s *searchCtx, p *chess.Position, m, ttMove chess.Move, ply int) int {
	if m == ttMove {
		return 1 << 20
	}
	score := 0
	if m.IsDrop() {
		score = 8000 + pieceValue(m.Promo)
		if s.cfg.UseKillers && ply < len(s.killers) {
			if s.killers[ply][0] == m {
				score += 80000
			} else if s.killers[ply][1] == m {
				score += 70000
			}
		}
		return score
	}
	if m.Flags.Has(chess.FlagCapture) || m.Flags.Has(chess.FlagEnPassant) {
		victimPiece := pieceTypeOf(p.Board[m.To])
		if victimPiece == chess.Empty {
			victimPiece = chess.Pawn
		}
		attacker := pieceValue(pieceTypeOf(p.Board[m.From]))
		scale := s.cfg.CaptureScale
		if scale <= 0 {
			scale = 16
		}
		score = 100000 + pieceValue(victimPiece)*scale - attacker + StaticExchange(p, m)*scale/16
	}
	if m.Flags.Has(chess.FlagPromotion) {
		score += 90000 + pieceValue(m.Promo)
	}
	if m.IsDrop() {
		// Drops are quiet moves, but restoring a strong piece to an active
		// square is usually better than shuffling an existing one.
		score += 8000 + pieceValue(m.Promo)
	}
	if s.cfg.UseKillers && ply < len(s.killers) {
		if s.killers[ply][0] == m {
			score += 80000
		} else if s.killers[ply][1] == m {
			score += 70000
		}
	}
	ci := colorIndex(p.STM)
	if s.cfg.UseHistory {
		score += int(s.history[ci][m.From][m.To])
	}
	if s.counter[ci][m.To] == m {
		score += 60000
	}
	return score
}

type scoredMove struct {
	move  chess.Move
	score int
}

func orderMoves(s *searchCtx, p *chess.Position, moves []chess.Move, ply int, ttMove chess.Move) {
	scored := make([]scoredMove, len(moves))
	for i, m := range moves {
		scored[i] = scoredMove{move: m, score: scoreMove(s, p, m, ttMove, ply)}
	}
	sort.Slice(scored, func(i, j int) bool { return scored[i].score > scored[j].score })
	for i := range moves {
		moves[i] = scored[i].move
	}
}

func (s *searchCtx) recordCutoff(p *chess.Position, m chess.Move, ply, depth int) {
	if m.IsDrop() || m.Flags.Has(chess.FlagCapture) || m.Flags.Has(chess.FlagEnPassant) || m.Flags.Has(chess.FlagPromotion) {
		return
	}
	if s.cfg.UseKillers && ply < len(s.killers) {
		if s.killers[ply][0] != m {
			s.killers[ply][1] = s.killers[ply][0]
			s.killers[ply][0] = m
		}
	}
	ci := colorIndex(p.STM)
	s.counter[ci][m.To] = m
	if s.cfg.UseHistory {
		scale := s.cfg.HistoryScale
		if scale <= 0 {
			scale = 1
		}
		s.history[ci][m.From][m.To] += int32(depth * depth * scale)
	}
}

func hasNonPawnMaterial(p *chess.Position, c chess.Color) bool {
	for sq := chess.Square(0); sq < 128; sq++ {
		if !validSq(sq) {
			continue
		}
		pc := p.Board[sq]
		if pc == chess.Empty || pieceColorOf(pc) != c {
			continue
		}
		t := pieceTypeOf(pc)
		if t == chess.Knight || t == chess.Bishop || t == chess.Rook || t == chess.Queen {
			return true
		}
	}
	return false
}

func givesCheck(p *chess.Position, m chess.Move) bool {
	u := chess.MakeMove(p, m)
	check := chess.InCheck(p)
	chess.UnmakeMove(p, m, u)
	return check
}

// variantTerminalScore returns a mate score for a variant win and a draw score
// for an Atomic double explosion, whose terminal state has no winning colour.
func variantTerminalScore(p *chess.Position, ply int) (int, bool) {
	if chess.AtomicDraw(p) {
		return 0, true
	}
	if p.IsAntichess() &&
		chess.AntichessPieceCount(p, chess.White) == 0 &&
		chess.AntichessPieceCount(p, chess.Black) == 0 {
		// Both sides are empty: a rare draw, not a no-move win.
		return 0, true
	}
	winner := chess.VariantWinner(p)
	if winner == 0 {
		return 0, false
	}
	if winner == p.STM {
		return MATE - ply, true
	}
	return -MATE + ply, true
}

// deltaMargin keeps a capture that is marginally short of alpha; it prevents
// pruning a promising exchange because of an evaluation rounding error.
const deltaMargin = 150

// repetitionDraw reports whether a position's occurrence count is a draw for
// search purposes. FIDE distinguishes claimable threefold from automatic
// fivefold; a single prior occurrence (count 2) is never a draw. Both claimable
// and forced counts score as a draw for a rational player, but callers can tell
// them apart with automaticRepetitionDraw. TT keys mix in the count via
// RuleAwareKey, so a draw score cannot leak into a different repetition history.
func repetitionDraw(count int) bool {
	return chess.ClaimableThreefold(count) || chess.AutomaticFivefold(count)
}

func automaticRepetitionDraw(count int) bool { return chess.AutomaticFivefold(count) }

func quiescence(s *searchCtx, p *chess.Position, alpha, beta, qdepth, ply int, allowCheck bool, checkPlies int) int {
	if s.timeUp() {
		return 0
	}
	s.nodes++
	s.notePly(ply)
	if score, terminal := variantTerminalScore(p, ply); terminal {
		return score
	}
	// Quiescence observes the same rule-aware repetition threshold as the main
	// search but deliberately never increments the map: the bounded q-search
	// tree is not a game history. Seeding comes from the caller's real moves.
	if s.repeats != nil && repetitionDraw(s.repeats[p.Hash]) {
		return 0
	}
	// A moveless Antichess position is a terminal win for the side to move.
	// Resolve it before stand-pat so quiescence never publishes an evaluation
	// for a position whose game is already over.
	antichessMoves := []chess.Move(nil)
	antichessMovesReady := false
	if p.IsAntichess() {
		antichessMoves = chess.GenerateLegalMoves(p)
		antichessMovesReady = true
		if len(antichessMoves) == 0 {
			return MATE - ply
		}
	}
	inCheck := chess.InCheck(p)
	if p.Halfmove >= chess.SeventyFiveMovePlies || (p.IsStandardChess() && chess.InsufficientMaterial(p)) {
		// Automatic draws yield to checkmate, just as they do in negamax.
		if inCheck && p.NoLegalMoves() {
			return -MATE + ply
		}
		return 0
	}
	if tb, ok := TablebaseCached(p); ok {
		if score, usable := TablebaseScore(tb); usable {
			return score
		}
	}
	maxChecks := s.cfg.MaxCheckPlies
	if maxChecks <= 0 {
		maxChecks = 4
	}
	if qdepth <= -s.cfg.QuiescenceDepth-4 || (inCheck && checkPlies >= maxChecks) {
		penalty := s.cfg.Weights.CheckPenalty
		if inCheck {
			penalty += s.cfg.Weights.CheckPenalty
		}
		return evaluateForSearch(p, s.cfg) - penalty
	}
	standPat := 0
	if !inCheck {
		standPat = evaluateForSearch(p, s.cfg)
		if standPat >= beta {
			return standPat
		}
		if standPat > alpha {
			alpha = standPat
		}
		if qdepth <= 0 {
			return standPat
		}
	}

	moves := antichessMoves
	if !antichessMovesReady {
		moves = chess.GenerateLegalMoves(p)
	}
	if len(moves) == 0 {
		if inCheck {
			return -MATE + ply
		}
		return 0
	}
	candidates := make([]chess.Move, 0, len(moves))
	if inCheck {
		candidates = append(candidates, moves...)
	} else {
		for _, m := range moves {
			capture := m.Flags.Has(chess.FlagCapture) || m.Flags.Has(chess.FlagEnPassant) || m.Flags.Has(chess.FlagPromotion)
			if !capture {
				if allowCheck && givesCheck(p, m) {
					candidates = append(candidates, m)
				}
				continue
			}
			// Delta pruning: if even the victim's value cannot raise stand-pat
			// to alpha, the capture cannot affect the result.
			if s.cfg.UseDeltaPruning {
				victim := chess.Pawn
				if p.Board[m.To] != chess.Empty {
					victim = pieceTypeOf(p.Board[m.To])
				}
				gain := pieceValue(victim)
				if m.Flags.Has(chess.FlagPromotion) {
					gain += pieceValue(chess.Queen) - pieceValue(chess.Pawn)
				}
				if standPat+gain+deltaMargin < alpha {
					continue
				}
			}
			// SEE pruning: a losing capture is only worth searching when it
			// gives check (a sacrifice with forcing consequences).
			if s.cfg.UseSEEPruning && !m.Flags.Has(chess.FlagPromotion) &&
				!givesCheck(p, m) && StaticExchange(p, m) < 0 {
				continue
			}
			candidates = append(candidates, m)
		}
	}
	if len(candidates) == 0 {
		return alpha
	}
	orderMoves(s, p, candidates, 0, chess.Move{})
	for _, m := range candidates {
		nextChecks := checkPlies
		if inCheck {
			nextChecks++
		}
		u := chess.MakeMove(p, m)
		score := -quiescence(s, p, -beta, -alpha, qdepth-1, ply+1, false, nextChecks)
		chess.UnmakeMove(p, m, u)
		if s.stopped {
			return 0
		}
		if score >= beta {
			return score
		}
		if score > alpha {
			alpha = score
		}
	}
	return alpha
}

func negamax(s *searchCtx, p *chess.Position, depth, alpha, beta, ply, checkPlies int) int {
	if s.timeUp() {
		return 0
	}
	s.nodes++
	s.notePly(ply)
	if score, terminal := variantTerminalScore(p, ply); terminal {
		return score
	}
	if s.repeats != nil && repetitionDraw(s.repeats[p.Hash]) {
		return 0
	}
	inCheck := chess.InCheck(p)
	// A check forces a reply, so extending that ply avoids truncating tactical
	// lines at the horizon. Only consecutive checks are extended, and the count
	// is capped by the profile so a checking sequence cannot explode the tree.
	extension := 0
	if inCheck && depth >= 3 && s.cfg.MaxCheckPlies > 0 && checkPlies < s.cfg.MaxCheckPlies {
		extension = 1
		checkPlies++
	}
	childDepth := depth - 1 + extension
	moves := chess.GenerateLegalMoves(p)
	if len(moves) == 0 {
		if p.IsAntichess() {
			// Antichess: stalemate (no legal move) wins for the side to move.
			return MATE - ply
		}
		if inCheck {
			return -MATE + ply
		}
		return 0
	}
	if p.Halfmove >= chess.SeventyFiveMovePlies || (p.IsStandardChess() && chess.InsufficientMaterial(p)) {
		return 0
	}
	if depth <= 8 {
		if tb, ok := TablebaseCached(p); ok {
			if score, usable := TablebaseScore(tb); usable {
				return score
			}
		}
	}
	if depth <= 0 {
		if s.cfg.UseQuiescence {
			qd := s.cfg.QuiescenceDepth
			if qd <= 0 {
				qd = 2
			}
			return quiescence(s, p, alpha, beta, qd, ply, true, 0)
		}
		return evaluateForSearch(p, s.cfg)
	}

	key := RuleAwareKey(p.Hash, p.Halfmove, s.repeats[p.Hash])
	ttMove, ttScore, usable, _ := TTProbeGen(key, depth, alpha, beta, ply, s.gen)
	if usable {
		s.ttHits++
		return ttScore
	}

	if !inCheck && s.cfg.UseNullMove && depth >= 3 && beta < mateThreshold && hasNonPawnMaterial(p, p.STM) {
		nu := chess.MakeNullMove(p)
		reduction := s.cfg.NullReduction
		if reduction <= 0 {
			reduction = 3
		}
		score := -negamax(s, p, depth-reduction, -beta, -beta+1, ply+1, checkPlies)
		chess.UnmakeNullMove(p, nu)
		if s.stopped {
			return 0
		}
		if score >= beta {
			// A null move assumes passing is the best available move. In
			// zugzwang every real move is worse than passing, so the null
			// cutoff can be false. Re-search with a full window at a reduced
			// but deeper-than-null depth and only cut when it also fails high.
			verifyDepth := depth - 1
			if verifyDepth < 1 {
				verifyDepth = 1
			}
			verify := negamax(s, p, verifyDepth, alpha, beta, ply, checkPlies)
			if s.stopped {
				return 0
			}
			if verify >= beta {
				toStore := beta
				if toStore >= mateThreshold {
					toStore += ply
				} else if toStore <= -mateThreshold {
					toStore -= ply
				}
				TTStoreGen(ttEntry{key: key, depth: int8(depth), score: int32(toStore), flag: ttLower, move: chess.Move{}}, s.gen)
				return beta
			}
			// Verification failed: do not trust the null cutoff. Fall through
			// to the ordinary move loop below.
		}
	}

	orderMoves(s, p, moves, ply, ttMove)

	best, bestMove := -INF, chess.Move{}
	originalAlpha := alpha
	for i, m := range moves {
		quiet := !m.Flags.Has(chess.FlagCapture) && !m.Flags.Has(chess.FlagEnPassant) && !m.Flags.Has(chess.FlagPromotion)
		reduction := 0
		if quiet && !inCheck && depth >= s.cfg.LMRMinDepth && i >= s.cfg.LMRMinMove {
			reduction = s.cfg.LMRReduction1
			if reduction <= 0 {
				reduction = 1
			}
			if i >= s.cfg.LMRDeepMove && depth >= s.cfg.LMRDeepDepth && s.cfg.LMRReduction2 > 0 {
				reduction = s.cfg.LMRReduction2
			}
		}
		u := chess.MakeMove(p, m)
		if s.repeats != nil {
			s.repeats[p.Hash]++
		}
		var score int
		if i == 0 {
			score = -negamax(s, p, childDepth-reduction, -beta, -alpha, ply+1, checkPlies)
		} else {
			score = -negamax(s, p, childDepth-reduction, -alpha-1, -alpha, ply+1, checkPlies)
			if score > alpha && (score < beta || reduction > 0) {
				score = -negamax(s, p, childDepth, -beta, -alpha, ply+1, checkPlies)
			}
		}
		if s.repeats != nil {
			s.repeats[p.Hash]--
		}
		chess.UnmakeMove(p, m, u)
		if s.stopped {
			return 0
		}
		if score > best {
			best, bestMove = score, m
		}
		if best > alpha {
			alpha = best
		}
		if alpha >= beta {
			s.recordCutoff(p, m, ply, depth)
			break
		}
	}
	flag := ttExact
	if best <= originalAlpha {
		flag = ttUpper
	} else if best >= beta {
		flag = ttLower
	}
	toStore := best
	if toStore >= mateThreshold {
		toStore += ply
	} else if toStore <= -mateThreshold {
		toStore -= ply
	}
	depthToStore := depth
	if depthToStore > 127 {
		depthToStore = 127
	}
	TTStoreGen(ttEntry{key: key, depth: int8(depthToStore), score: int32(toStore), flag: uint8(flag), move: bestMove}, s.gen)
	return best
}

// SearchResult carries the move, the score from the side-to-move's point of
// view and the search statistics of the last completed iteration.
type SearchResult struct {
	Move  chess.Move
	Score int
	Depth int
	Nodes uint64
}

// SearchInfo is the snapshot reported after a completed iterative-deepening
// depth. Scores and mate distances are from the side to move's perspective.
type SearchInfo struct {
	Depth    int
	SelDepth int
	Score    int
	Mate     int
	Nodes    uint64
	TimeMS   int64
	NPS      uint64
	HashFull int
	PV       []string
}

// SearchOptions is the additive search-control surface used by the UCI layer.
// MaxNodes is a hard aggregate cap (0 = unlimited); Reporter is invoked only
// after fully completed depths and once for the final line.
type SearchOptions struct {
	MaxNodes uint64
	Reporter func(SearchInfo)
}

// searchRunOptions is the internal form. reportFinal is disabled for Lazy SMP
// workers because the coordinator reports the deepest completed worker's line.
type searchRunOptions struct {
	maxNodes    uint64
	reporter    func(SearchInfo)
	reportFinal bool
}

func mateInFromScore(score int) int {
	if score >= mateThreshold {
		plies := MATE - score
		if plies < 1 {
			plies = 1
		}
		return (plies + 1) / 2
	}
	if score <= -mateThreshold {
		plies := MATE + score
		if plies < 1 {
			plies = 1
		}
		return -((plies + 1) / 2)
	}
	return 0
}

func (s *searchCtx) info(depth int, score int, pv []string) SearchInfo {
	ms := time.Since(s.start).Milliseconds()
	if ms < 0 {
		ms = 0
	}
	nps := uint64(0)
	if ms > 0 {
		nps = s.nodes * 1000 / uint64(ms)
	}
	return SearchInfo{
		Depth: depth, SelDepth: s.maxPly, Score: score, Mate: mateInFromScore(score),
		Nodes: s.nodes, TimeMS: ms, NPS: nps, HashFull: ttHashFullPermill(), PV: pv,
	}
}

// rootPV returns the principal variation beginning with best. It reads only
// entries stored by this search generation, so it can never leak another
// search's line.
func rootPV(root *chess.Position, best chess.Move, gen uint32, plies int) []string {
	if best == (chess.Move{}) || plies <= 0 {
		return nil
	}
	out := make([]string, 0, plies)
	out = append(out, moveUCI(best))
	pos := root.Clone()
	u := chess.MakeMove(&pos, best)
	if !pos.NoLegalMoves() {
		out = append(out, pvFromTT(&pos, plies-1, gen)...)
	}
	chess.UnmakeMove(&pos, best, u)
	return out
}

// SearchDetailed performs iterative-deepening alpha-beta with a hard deadline
// and an optional cancellation channel. Stale analyses close their channel so
// the search unwinds at the next node.
func SearchDetailed(pos chess.Position, cfg Level, deadline time.Time, cancel <-chan struct{}) SearchResult {
	return SearchDetailedWithHistory(pos, cfg, deadline, cancel, nil)
}

// SearchDetailedWithHistory runs iterative deepening with prior position hash
// counts so repetition can be detected inside the search tree.
func SearchDetailedWithHistory(pos chess.Position, cfg Level, deadline time.Time, cancel <-chan struct{}, history map[uint64]int) SearchResult {
	return SearchDetailedWithOptions(pos, cfg, deadline, cancel, history, SearchOptions{})
}

// SearchDetailedWithOptions is the additive, options-aware entry point used by
// the UCI engine. A zero-value SearchOptions preserves the legacy behaviour.
func SearchDetailedWithOptions(pos chess.Position, cfg Level, deadline time.Time, cancel <-chan struct{}, history map[uint64]int, opts SearchOptions) SearchResult {
	workers := ConfiguredSearchWorkers(cfg)
	if workers > 1 {
		return SearchParallelWithOptions(pos, cfg, deadline, cancel, history, workers, opts)
	}
	// Bound CPU use across concurrent games. Waiting respects both the
	// cancellation channel and the search deadline; a cancelled game still
	// receives a legal fallback move so it never drops its turn.
	if !acquireSearchSlot(cancel, deadline) {
		if opts.Reporter != nil {
			opts.Reporter(SearchInfo{Depth: 0, HashFull: ttHashFullPermill()})
		}
		return SearchResult{Move: legalFallback(pos), Depth: 0}
	}
	defer releaseSearchSlot()
	run := searchRunOptions{maxNodes: opts.MaxNodes, reporter: opts.Reporter, reportFinal: true}
	return iterativeDeepeningWithOptions(pos, cfg, deadline, cancel, nil, history, NewTTSearch(), run)
}

// Analyze converts a search score into a White-perspective Evaluation.
func applyTempoFallback(ev Evaluation, cfg Level, stm chess.Color) Evaluation {
	// Tempo is already applied at the leaves. Fabricating a nonzero score here
	// would report a false advantage for a genuinely balanced position.
	_ = cfg
	_ = stm
	return ev
}

func Analyze(pos chess.Position, cfg Level, deadline time.Time, cancel <-chan struct{}) (Evaluation, SearchResult) {
	res := SearchDetailed(pos, cfg, deadline, cancel)
	ev := FromScore(res.Score, pos.STM)
	// A symmetric position can legitimately score zero under a tight,
	// load-sensitive budget. The profile's tempo bonus guarantees the caller
	// still receives a meaningful side-to-move evaluation.
	return applyTempoFallback(ev, cfg, pos.STM), res
}

// SearchWithScore finds the best move and the engine's score for the current
// position (from the side-to-move's perspective). The position is copied
// internally, so callers keep their state.
func SearchWithScore(pos chess.Position, cfg Level, deadline time.Time) (chess.Move, int) {
	res := SearchDetailed(pos, cfg, deadline, nil)
	return res.Move, res.Score
}

// Search finds the best move for the side to move using iterative deepening
// alpha-beta. The position is copied internally, so callers keep their state.
func Search(pos chess.Position, cfg Level, deadline time.Time) chess.Move {
	mv, _ := SearchWithScore(pos, cfg, deadline)
	return mv
}

// BestMove is a convenience wrapper using the level's own time budget.
func BestMove(pos chess.Position, cfg Level) chess.Move {
	return Search(pos, cfg, time.Now().Add(cfg.TimeBudget))
}
