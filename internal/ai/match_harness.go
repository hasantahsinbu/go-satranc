package ai

import (
	"fmt"
	"time"

	"go-satranc/internal/chess"
)

// MatchResult is the aggregate of a deterministic engine-vs-engine run.
type MatchResult struct {
	Games  int
	Wins   int
	Draws  int
	Losses int
	Score  float64 // S = (W + 0.5D) / N
	Plies  int
}

// String renders the record with an explicit sample size; no ELO is claimed
// from a small sample.
func (r MatchResult) String() string {
	return fmt.Sprintf("games=%d W=%d D=%d L=%d score=%.3f plies=%d", r.Games, r.Wins, r.Draws, r.Losses, r.Score, r.Plies)
}

// RunMatch plays a balanced, deterministic match between two profiles using
// the same opening position. Fixed depths (not wall-clock budgets) keep the
// replay identical across runs and machines.
func RunMatch(a, b Profile, games int) MatchResult {
	if games < 1 {
		games = 1
	}
	fixed := func(p Profile) Profile {
		p.MaxDepth = 2
		p.TimeBudget = 10 * time.Second
		p.Randomness = 0
		return p
	}
	a, b = fixed(a), fixed(b)
	SetSearchSeed(1)
	result := MatchResult{Games: games}
	for game := 0; game < games; game++ {
		pos := chess.NewGame()
		white, black := a, b
		if game%2 == 1 {
			white, black = b, a
		}
		plies := 0
		for plies < 160 {
			terminal := chess.VariantWinner(&pos)
			if terminal != 0 || pos.NoLegalMoves() || chess.InsufficientMaterial(&pos) {
				break
			}
			profile := white
			if pos.STM == chess.Black {
				profile = black
			}
			mv := Search(pos, profile, time.Now().Add(profile.TimeBudget))
			if mv.From == mv.To {
				break
			}
			if !legalInPosition(&pos, mv) {
				result.Losses++
				break
			}
			chess.MakeMove(&pos, mv)
			plies++
		}
		result.Plies += plies
		winner := chess.VariantWinner(&pos)
		switch {
		case winner == chess.White:
			if game%2 == 0 {
				result.Wins++
			} else {
				result.Losses++
			}
		case winner == chess.Black:
			if game%2 == 0 {
				result.Losses++
			} else {
				result.Wins++
			}
		default:
			result.Draws++
		}
	}
	result.Score = (float64(result.Wins) + 0.5*float64(result.Draws)) / float64(result.Games)
	return result
}

func legalInPosition(p *chess.Position, mv chess.Move) bool {
	for _, candidate := range chess.GenerateLegalMoves(p) {
		if candidate == mv {
			return true
		}
	}
	return false
}
