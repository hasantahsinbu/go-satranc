package ai

import (
	"strings"
	"time"

	"go-satranc/internal/chess/custom"
)

// CustomSearchResult is the bounded result of a custom-variant search.
type CustomSearchResult struct {
	Move  custom.Move
	Score int
	Depth int
	Nodes uint64
}

// CustomBestMove searches a custom position within a conservative budget. It
// always returns a legal move when one exists and never panics on an empty
// move list. The search runs on a clone; the caller's position is untouched.
func CustomBestMove(p custom.Position, rules *custom.Rules, difficulty string) (custom.Move, bool) {
	res, ok := CustomSearch(p, rules, difficulty, 0)
	return res.Move, ok
}

// CustomSearch runs bounded alpha-beta over the custom geometry. Depth and
// time are deliberately smaller than the standard engine because every node
// allocates a fresh legal move slice in v1.
func CustomSearch(p custom.Position, rules *custom.Rules, difficulty string, timeBudget time.Duration) (CustomSearchResult, bool) {
	if rules == nil {
		return CustomSearchResult{}, false
	}
	maxDepth := 2
	if timeBudget <= 0 {
		timeBudget = 250 * time.Millisecond
	}
	switch strings.ToLower(strings.TrimSpace(difficulty)) {
	case "1", "2", "easy":
		maxDepth = 1
	case "3", "4", "5", "medium":
		maxDepth = 2
	case "6", "7", "hard":
		maxDepth = 3
	case "8", "9", "10", "expert", "master":
		maxDepth = 4
	}
	deadline := time.Now().Add(timeBudget)
	s := customSearcher{rules: rules, deadline: deadline}
	moves := custom.GenerateLegalMoves(&p, rules)
	if len(moves) == 0 {
		return CustomSearchResult{}, false
	}
	best := moves[0]
	bestScore := -customMate
	for depth := 1; depth <= maxDepth; depth++ {
		var iterBest custom.Move
		iterScore := -customMate
		alpha := -customMate
		for _, m := range moves {
			u := custom.MakeMove(&p, m, rules)
			score := -s.negamax(&p, depth-1, -customMate, -alpha, 1)
			custom.UnmakeMove(&p, m, u)
			if s.aborted {
				break
			}
			if score > iterScore {
				iterScore, iterBest = score, m
			}
			if score > alpha {
				alpha = score
			}
		}
		if s.aborted {
			break
		}
		best, bestScore = iterBest, iterScore
		if bestScore >= customMate-100 {
			break
		}
	}
	return CustomSearchResult{Move: best, Score: bestScore, Depth: maxDepth, Nodes: s.nodes}, true
}

const customMate = 100000

type customSearcher struct {
	rules    *custom.Rules
	deadline time.Time
	nodes    uint64
	aborted  bool
}

func (s *customSearcher) negamax(p *custom.Position, depth, alpha, beta, ply int) int {
	s.nodes++
	if s.nodes&1023 == 0 && time.Now().After(s.deadline) {
		s.aborted = true
		return 0
	}
	out := custom.Status(p, s.rules, 0)
	if out.Over {
		if out.Winner == 0 {
			return 0
		}
		if out.Winner == p.STM {
			return customMate - ply
		}
		return -customMate + ply
	}
	if depth <= 0 {
		return s.eval(p)
	}
	moves := custom.GenerateLegalMoves(p, s.rules)
	if len(moves) == 0 {
		return 0
	}
	best := -customMate
	for _, m := range moves {
		u := custom.MakeMove(p, m, s.rules)
		score := -s.negamax(p, depth-1, -beta, -alpha, ply+1)
		custom.UnmakeMove(p, m, u)
		if s.aborted {
			return 0
		}
		if score > best {
			best = score
		}
		if score > alpha {
			alpha = score
		}
		if alpha >= beta {
			break
		}
	}
	return best
}

// eval is White-relative material plus a small mobility/centre term, converted
// to the side-to-move perspective. Values are clamped so a 10x8 board cannot
// overflow the int score domain.
func (s *customSearcher) eval(p *custom.Position) int {
	w, h := p.Board.Width, p.Board.Height
	score := 0
	area := w * h
	cf, cr := float64(w-1)/2, float64(h-1)/2
	for i := 0; i < area; i++ {
		pc := p.Board.Squares[i]
		if pc == 0 {
			continue
		}
		v := s.rules.PieceValue(pc.Type())
		if pc.Color() == custom.Black {
			v = -v
		}
		score += v
		f, r := float64(i%w), float64(i/w)
		center := int(10 - (absFloat(f-cf)+absFloat(r-cr))*3)
		if center > 0 {
			if pc.Color() == custom.White {
				score += center
			} else {
				score -= center
			}
		}
	}
	mob := len(custom.GenerateLegalMoves(p, s.rules))
	if p.STM == custom.White {
		score += mob
	} else {
		score -= mob
	}
	if score > customMate/2 {
		score = customMate / 2
	}
	if score < -customMate/2 {
		score = -customMate / 2
	}
	if p.STM == custom.Black {
		score = -score
	}
	return score
}

func absFloat(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
