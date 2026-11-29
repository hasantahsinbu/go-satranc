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
}

func moveUCI(m chess.Move) string {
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
func searchMultiPV(p chess.Position, cfg Level, deadline time.Time, cancel <-chan struct{}, multiPV int, gen uint32) []rootCandidate {
	root := p.Clone()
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
	for depth := 1; depth <= cfg.MaxDepth; depth++ {
		if s.timeUp() {
			break
		}
		sort.Slice(candidates, func(i, j int) bool { return candidates[i].score > candidates[j].score })
		completed := append([]rootCandidate(nil), candidates...)
		for i, c := range completed {
			if s.timeUp() {
				break
			}
			u := chess.MakeMove(&root, c.move)
			repeats[root.Hash]++
			score := -negamax(s, &root, depth-1, -INF, INF, 1, 0)
			repeats[root.Hash]--
			chess.UnmakeMove(&root, c.move, u)
			if s.stopped {
				break
			}
			completed[i].score = score
		}
		if s.stopped {
			break
		}
		candidates = completed
		if candidates[0].score >= mateThreshold || time.Now().After(s.deadline) {
			break
		}
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].score > candidates[j].score })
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

	cfg := Analysis
	cfg.MaxDepth = 6
	cfg.TimeBudget = budget
	deadline := time.Now().Add(budget)
	if cancel != nil {
		select {
		case <-cancel:
			return PositionAnalysis{Lines: []CandidateLine{}}
		default:
		}
	}
	gen := NewTTSearch()
	candidates := searchMultiPV(p, cfg, deadline, cancel, multiPV, gen)
	lines := make([]CandidateLine, 0, len(candidates))
	for _, c := range candidates {
		if cancel != nil {
			select {
			case <-cancel:
				return PositionAnalysis{Lines: lines}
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
	result := PositionAnalysis{Lines: lines}
	if len(lines) > 0 {
		result.EvalCp = lines[0].ScoreCp
		result.MateIn = lines[0].MateIn
	}
	return result
}
