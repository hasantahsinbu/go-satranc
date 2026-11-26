package ai

import (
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
func pvFromTT(p *chess.Position, plies int) []string {
	out := make([]string, 0, plies)
	pos := p.Clone()
	for i := 0; i < plies; i++ {
		if chess.VariantWinner(&pos) != 0 {
			break
		}
		mv, _, _, found := TTProbe(pos.Hash, 0, -INF, INF, 0)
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
		if pos.NoLegalMoves() {
			chess.UnmakeMove(&pos, mv, u)
			break
		}
		chess.UnmakeMove(&pos, mv, u)
		chess.MakeMove(&pos, mv)
	}
	return out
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
		p.Hash = p.ComputeHash()
	}

	cfg := Analysis
	cfg.MaxDepth = 6
	cfg.TimeBudget = budget
	deadline := time.Now().Add(budget)
	excluded := make(map[chess.Move]bool)
	lines := make([]CandidateLine, 0, multiPV)

lineLoop:
	for i := 0; i < multiPV; i++ {
		if cancel != nil {
			select {
			case <-cancel:
				break lineLoop
			default:
			}
		}
		remaining := time.Until(deadline)
		if remaining <= 5*time.Millisecond {
			break
		}
		perLine := remaining / time.Duration(multiPV-i)
		if perLine < 10*time.Millisecond {
			perLine = 10 * time.Millisecond
		}
		lineDeadline := time.Now().Add(perLine)
		if lineDeadline.After(deadline) {
			lineDeadline = deadline
		}
		lineCfg := cfg
		lineCfg.TimeBudget = perLine
		res := iterativeDeepening(p, lineCfg, lineDeadline, cancel, excluded, nil)
		if res.Move == (chess.Move{}) {
			break
		}
		excluded[res.Move] = true
		ev := FromScore(res.Score, p.STM)
		line := CandidateLine{
			Move: moveUCI(res.Move), SAN: chess.MoveToSAN(&p, res.Move),
			ScoreCp: ev.Centipawns, MateIn: ev.Mate, PV: []string{},
		}
		u := chess.MakeMove(&p, res.Move)
		line.PV = pvFromTT(&p, 4)
		chess.UnmakeMove(&p, res.Move, u)
		lines = append(lines, line)
		if ev.Mate != 0 {
			break
		}
	}
	result := PositionAnalysis{Lines: lines}
	if len(lines) > 0 {
		result.EvalCp = lines[0].ScoreCp
		result.MateIn = lines[0].MateIn
	}
	return result
}
