package ai

import (
	"math/rand"
	"sort"
	"sync"
	"time"

	"go-satranc/internal/chess"
)

type searchCtx struct {
	deadline    time.Time
	stopped     bool
	nodes       uint64
	ttHits      uint64
	cfg         Level
	cancel      <-chan struct{}
	killers     [128][2]chess.Move
	history     [2][128][128]int32
	rootMoves   []chess.Move
	rootPos     *chess.Position
}

func (s *searchCtx) timeUp() bool {
	if s.stopped {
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
	checkEvery := uint64(512)
	if time.Until(s.deadline) < 50*time.Millisecond {
		checkEvery = 64
	}
	if s.nodes%checkEvery == 0 && time.Now().After(s.deadline) {
		s.stopped = true
	}
	return s.stopped
}

func scoreMove(s *searchCtx, p *chess.Position, m, ttMove chess.Move, ply int) int {
	if m == ttMove {
		return 1 << 20
	}
	score := 0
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
		score = 100000 + pieceValue(victimPiece)*scale - attacker
	}
	if m.Flags.Has(chess.FlagPromotion) {
		score += 90000 + pieceValue(m.Promo)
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
	return score
}

func orderMoves(s *searchCtx, p *chess.Position, moves []chess.Move, ply int, ttMove chess.Move) {
	scores := make([]int, len(moves))
	for i, m := range moves {
		scores[i] = scoreMove(s, p, m, ttMove, ply)
	}
	sort.SliceStable(moves, func(i, j int) bool { return scores[i] > scores[j] })
}

func (s *searchCtx) recordCutoff(p *chess.Position, m chess.Move, ply, depth int) {
	if m.Flags.Has(chess.FlagCapture) || m.Flags.Has(chess.FlagEnPassant) || m.Flags.Has(chess.FlagPromotion) {
		return
	}
	if !s.cfg.UseKillers || ply >= len(s.killers) {
		return
	}
	if s.killers[ply][0] != m {
		s.killers[ply][1] = s.killers[ply][0]
		s.killers[ply][0] = m
	}
	ci := colorIndex(p.STM)
	scale := s.cfg.HistoryScale
	if scale <= 0 {
		scale = 1
	}
	s.history[ci][m.From][m.To] += int32(depth * depth * scale)
}

func givesCheck(p *chess.Position, m chess.Move) bool {
	u := chess.MakeMove(p, m)
	check := chess.InCheck(p)
	chess.UnmakeMove(p, m, u)
	return check
}

func quiescence(s *searchCtx, p *chess.Position, alpha, beta, qdepth, ply int, allowCheck bool, checkPlies int) int {
	s.nodes++
	if s.timeUp() {
		return 0
	}
	inCheck := chess.InCheck(p)
	maxChecks := s.cfg.MaxCheckPlies
	if maxChecks <= 0 {
		maxChecks = 4
	}
	if qdepth <= -s.cfg.QuiescenceDepth-4 || (inCheck && checkPlies >= maxChecks) {
		penalty := s.cfg.Weights.CheckPenalty
		if inCheck {
			penalty += s.cfg.Weights.CheckPenalty
		}
		return evaluateFast(p) - penalty
	}
	if !inCheck {
		stand := evaluateFast(p)
		if stand >= beta {
			return stand
		}
		if stand > alpha {
			alpha = stand
		}
		if qdepth <= 0 {
			return stand
		}
	}

	moves := chess.GenerateLegalMoves(p)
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
			if m.Flags.Has(chess.FlagCapture) || m.Flags.Has(chess.FlagEnPassant) || m.Flags.Has(chess.FlagPromotion) {
				candidates = append(candidates, m)
			} else if allowCheck && givesCheck(p, m) {
				candidates = append(candidates, m)
			}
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

func negamax(s *searchCtx, p *chess.Position, depth, alpha, beta, ply int) int {
	s.nodes++
	if s.timeUp() {
		return 0
	}
	if p.Halfmove >= 100 || chess.InsufficientMaterial(p) {
		return 0
	}
	if depth <= 0 {
		if s.cfg.UseQuiescence {
			qd := s.cfg.QuiescenceDepth
			if qd <= 0 {
				qd = 2
			}
			return quiescence(s, p, alpha, beta, qd, ply, true, 0)
		}
		return Evaluate(p)
	}

	key := p.Hash
	ttMove, ttScore, usable, _ := TTProbe(key, depth, alpha, beta, ply)
	if usable {
		s.ttHits++
		return ttScore
	}
	inCheck := chess.InCheck(p)

	if !inCheck && s.cfg.UseNullMove && depth >= 3 && beta < mateThreshold && hasNonPawnMaterial(p, p.STM) {
		nu := chess.MakeNullMove(p)
		reduction := s.cfg.NullReduction
		if reduction <= 0 {
			reduction = 3
		}
		score := -negamax(s, p, depth-reduction, -beta, -beta+1, ply+1)
		chess.UnmakeNullMove(p, nu)
		if s.stopped {
			return 0
		}
		if score >= beta {
			TTStore(ttEntry{key: key, depth: int8(depth), score: int32(beta), flag: ttLower, move: chess.Move{}})
			return beta
		}
	}

	moves := chess.GenerateLegalMoves(p)
	if len(moves) == 0 {
		if inCheck {
			return -MATE + ply
		}
		return 0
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
		score := -negamax(s, p, depth-1-reduction, -beta, -alpha, ply+1)
		if reduction > 0 && score > alpha {
			score = -negamax(s, p, depth-1, -beta, -alpha, ply+1)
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
	TTStore(ttEntry{key: key, depth: int8(depthToStore), score: int32(toStore), flag: uint8(flag), move: bestMove})
	return best
}

func IterativeDeepening(pos chess.Position, cfg Level, deadline time.Time, cancel <-chan struct{}) SearchResult {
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
		chess.UnmakeMove(&root, moves[0], u)
		return SearchResult{Move: moves[0], Score: score, Depth: 1, Nodes: 1}
	}
	s := &searchCtx{deadline: deadline, cancel: cancel, cfg: cfg, rootMoves: moves, rootPos: &root}
	if deadline.IsZero() {
		s.deadline = time.Now().Add(cfg.TimeBudget)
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
