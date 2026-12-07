package ai

import (
	"sort"
	"time"

	"go-satranc/internal/chess"
)

// CandidateLine is one root move suggested by a multi-PV analysis.
type CandidateLine struct {
	Move    string   `json:"move"`
	SAN     string   `json:"san"`
	ScoreCp int      `json:"scoreCp"`
	MateIn  int      `json:"mateIn"`
	PV      []string `json:"pv"`
}

// PositionAnalysis is the result of an interactive position evaluation.
type PositionAnalysis struct {
	EvalCp int             `json:"evalCp"`
	MateIn int             `json:"mateIn"`
	Lines  []CandidateLine `json:"lines"`
	// CompletedDepth is the last fully completed search sweep. Zero means no
	// sweep completed and the scores must not be published (V30-06/21).
	CompletedDepth int `json:"completedDepth,omitempty"`
}

func moveUCI(m chess.Move) string {
	if m.IsDrop() {
		return chess.PieceLetter(m.Promo) + "@" + chess.SquareName(m.To)
	}
	s := chess.SquareName(m.From) + chess.SquareName(m.To)
	switch m.Promo {
	case chess.Queen:
		s += "q"
	case chess.Rook:
		s += "r"
	case chess.Bishop:
		s += "b"
	case chess.Knight:
		s += "n"
	case chess.King:
		s += "k" // Antichess promotion to king
	}
	return s
}

// pvFromTT follows the current generation's TT entries for a short principal
// variation. It must be called before the next search bumps the generation.
// The starting position has already had one move made from the search root,
// so its repetition count matches the one used when the search stored it.
func pvFromTT(p *chess.Position, plies int, gen uint32) []string {
	out := make([]string, 0, plies)
	pos := p.Clone()
	repeats := map[uint64]int{pos.Hash: 1}
	for i := 0; i < plies; i++ {
		if chess.VariantWinner(&pos) != 0 {
			break
		}
		mv, _, _, found := TTProbeGen(RuleAwareKey(pos.Hash, pos.Halfmove, repeats[pos.Hash]), 0, -INF, INF, 0, gen)
		if !found || mv == (chess.Move{}) {
			break
		}
		legal := false
		for _, m := range chess.GenerateLegalMoves(&pos) {
			if m == mv {
				legal = true
				break
			}
		}
		if !legal {
			break
		}
		out = append(out, moveUCI(mv))
		u := chess.MakeMove(&pos, mv)
		repeats[pos.Hash]++
		if pos.NoLegalMoves() {
			repeats[pos.Hash]--
			chess.UnmakeMove(&pos, mv, u)
			break
		}
	}
	return out
}

// PrepareAnalysisPosition normalizes variant-specific state before analysis.
func PrepareAnalysisPosition(p *chess.Position, variant string) {
	if chess.NormalizeVariant(variant) == string(chess.VariantChess960) {
		p.Variant = string(chess.VariantChess960)
		p.DeriveChess960Rooks()
	}
}

type rootCandidate struct {
	move  chess.Move
	score int
}

// searchMultiPV runs one iterative deepening search and scores every root move
// at each completed depth, so all returned lines are directly comparable.
func searchMultiPV(p chess.Position, cfg Level, deadline time.Time, cancel <-chan struct{}, multiPV int, gen uint32, nodesOut *uint64) []rootCandidate {
	return searchMultiPVDepth(p, cfg, deadline, cancel, multiPV, gen, nodesOut, nil)
}

// searchMultiPVDepth also reports the last fully completed sweep depth.
func searchMultiPVDepth(p chess.Position, cfg Level, deadline time.Time, cancel <-chan struct{}, multiPV int, gen uint32, nodesOut *uint64, depthOut *int) []rootCandidate {
	root := p.Clone()
	if _, terminal := variantTerminalScore(&root, 0); terminal {
		return nil
	}
	moves := chess.GenerateLegalMoves(&root)
	if len(moves) == 0 {
		return nil
	}
	candidates := make([]rootCandidate, len(moves))
	for i, m := range moves {
		candidates[i] = rootCandidate{move: m, score: -INF}
	}
	repeats := map[uint64]int{root.Hash: 1}
	s := &searchCtx{deadline: deadline, cancel: cancel, cfg: cfg, repeats: repeats, gen: gen}
	if deadline.IsZero() {
		s.deadline = time.Now().Add(cfg.TimeBudget)
	}
	finishedDepth := 0
	for depth := 1; depth <= cfg.MaxDepth; depth++ {
		if s.timeUp() {
			break
		}
		sort.Slice(candidates, func(i, j int) bool { return candidates[i].score > candidates[j].score })
		completed := append([]rootCandidate(nil), candidates...)
		alpha := -INF
		for i, c := range completed {
			if s.timeUp() {
				break
			}
			u := chess.MakeMove(&root, c.move)
			repeats[root.Hash]++
			// Root PVS: only the first candidate gets a full window. Later
			// candidates are probed with a null window and re-searched with a
			// full window only when they fail high. All candidates are still
			// searched at the same depth, then published as one completed
			// sweep, so no line mixes depths.
			var score int
			if i == 0 || !s.cfg.UseRootPVS {
				score = -negamax(s, &root, depth-1, -INF, INF, 1, 0)
			} else {
				score = -negamax(s, &root, depth-1, -alpha-1, -alpha, 1, 0)
				if score > alpha && !s.stopped {
					score = -negamax(s, &root, depth-1, -INF, -alpha, 1, 0)
				}
			}
			repeats[root.Hash]--
			chess.UnmakeMove(&root, c.move, u)
			if s.stopped {
				break
			}
			completed[i].score = score
			if score > alpha {
				alpha = score
			}
		}
		if s.stopped {
			break
		}
		// Null-window probes give bounds, not exact scores. Re-search the
		// candidates that will actually be published with a full window at the
		// same depth so MultiPV lines keep exact, comparable scores.
		sort.Slice(completed, func(i, j int) bool { return completed[i].score > completed[j].score })
		for i := 0; i < len(completed) && i < multiPV; i++ {
			if s.timeUp() {
				break
			}
			u := chess.MakeMove(&root, completed[i].move)
			repeats[root.Hash]++
			score := -negamax(s, &root, depth-1, -INF, INF, 1, 0)
			repeats[root.Hash]--
			chess.UnmakeMove(&root, completed[i].move, u)
			if s.stopped {
				break
			}
			completed[i].score = score
		}
		if s.stopped {
			break
		}
		candidates = completed
		finishedDepth = depth
		if depthOut != nil {
			*depthOut = finishedDepth
		}
		if candidates[0].score >= mateThreshold || time.Now().After(s.deadline) {
			break
		}
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].score > candidates[j].score })
	if nodesOut != nil {
		*nodesOut = s.nodes
	}
	if finishedDepth == 0 {
		return nil
	}
	if len(candidates) > multiPV {
		candidates = candidates[:multiPV]
	}
	return candidates
}

// betterWhiteLine ranks mate lines above centipawn lines, preferring a faster
// mate for White and a slower mate against White.
func betterWhiteLine(a, b CandidateLine) bool {
	if a.MateIn != b.MateIn && (a.MateIn != 0 || b.MateIn != 0) {
		switch {
		case a.MateIn > 0 && b.MateIn <= 0:
			return true
		case b.MateIn > 0 && a.MateIn <= 0:
			return false
		case a.MateIn > 0 && b.MateIn > 0:
			return a.MateIn < b.MateIn
		default:
			return a.MateIn > b.MateIn
		}
	}
	return a.ScoreCp > b.ScoreCp
}

// AnalyzePosition evaluates a position interactively and returns up to multiPV
// distinct candidate moves. The result is clamped to 1..3 lines.
func AnalyzePosition(pos *chess.Position, variant string, multiPV int, budget time.Duration) PositionAnalysis {
	return AnalyzePositionWithCancel(pos, variant, multiPV, budget, nil)
}

// AnalyzePositionWithCancel is cancellation-aware variant of AnalyzePosition.
func AnalyzePositionWithCancel(pos *chess.Position, variant string, multiPV int, budget time.Duration, cancel <-chan struct{}) PositionAnalysis {
	return analyzePositionWithConfig(pos, Analysis, variant, multiPV, budget, cancel)
}

// analyzePositionWithConfig is the profile-injectable implementation. Puzzle
// verification uses it with root PVS off so a mate puzzle's expected solution
// is selected deterministically by the full-window sweep.
func analyzePositionWithConfig(pos *chess.Position, cfg Profile, variant string, multiPV int, budget time.Duration, cancel <-chan struct{}) PositionAnalysis {
	if multiPV < 1 {
		multiPV = 1
	}
	if multiPV > 3 {
		multiPV = 3
	}
	if budget <= 0 {
		budget = 200 * time.Millisecond
	}
	p := pos.Clone()
	v := chess.NormalizeVariant(variant)
	if v != string(chess.VariantStandard) && (p.Variant == "" || p.Variant == string(chess.VariantStandard)) {
		p.Variant = v
	}
	PrepareAnalysisPosition(&p, v)
	p.Hash = p.ComputeHash()

	cfg.MaxDepth = 6
	cfg.TimeBudget = budget
	deadline := time.Now().Add(budget)
	completedDepth := 0
	if cancel != nil {
		select {
		case <-cancel:
			return PositionAnalysis{CompletedDepth: completedDepth, Lines: []CandidateLine{}}
		default:
		}
	}
	gen := NewTTSearch()
	candidates := searchMultiPVDepth(p, cfg, deadline, cancel, multiPV, gen, nil, &completedDepth)
	lines := make([]CandidateLine, 0, len(candidates))
	for _, c := range candidates {
		if cancel != nil {
			select {
			case <-cancel:
				return PositionAnalysis{CompletedDepth: completedDepth, Lines: lines}
			default:
			}
		}
		ev := FromScore(c.score, p.STM)
		line := CandidateLine{
			Move: moveUCI(c.move), SAN: chess.MoveToSAN(&p, c.move),
			ScoreCp: ev.Centipawns, MateIn: ev.Mate, PV: []string{},
		}
		u := chess.MakeMove(&p, c.move)
		line.PV = pvFromTT(&p, 4, gen)
		chess.UnmakeMove(&p, c.move, u)
		lines = append(lines, line)
	}
	// Candidates were searched with side-to-move scores; after conversion to
	// White's perspective the order reverses for Black-to-move positions.
	sort.SliceStable(lines, func(i, j int) bool { return betterWhiteLine(lines[i], lines[j]) })
	result := PositionAnalysis{Lines: lines, CompletedDepth: completedDepth}
	if len(lines) > 0 {
		result.EvalCp = lines[0].ScoreCp
		result.MateIn = lines[0].MateIn
	}
	return result
}
