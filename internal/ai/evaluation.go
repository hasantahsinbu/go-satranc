package ai

import "go-satranc/internal/chess"

// Evaluation is the engine's assessment of a position. Centipawns are always
// from White's point of view (positive favours White). Mate is zero when there
// is no forced mate, positive when White mates in N moves and negative when
// Black mates in N moves.
type Evaluation struct {
	Centipawns int
	Mate       int
}

// EvaluatePosition computes a fast static evaluation from White's perspective.
// It is used for positions that were not reached through a full search.
func EvaluatePosition(p *chess.Position) Evaluation {
	cp := Evaluate(p)
	if p.STM == chess.Black {
		cp = -cp
	}
	return Evaluation{Centipawns: cp}
}

// FromScore converts a negamax root score (from the side-to-move's point of
// view) into a White-perspective Evaluation, including mate-in-N detection.
func FromScore(score int, stm chess.Color) Evaluation {
	s := score
	if stm == chess.Black {
		s = -score
	}
	threshold := MATE - 1000
	if s >= threshold {
		plies := MATE - s
		if plies < 1 {
			plies = 1
		}
		return Evaluation{Mate: (plies + 1) / 2}
	}
	if s <= -threshold {
		plies := MATE + s
		if plies < 1 {
			plies = 1
		}
		return Evaluation{Mate: -((plies + 1) / 2)}
	}
	return Evaluation{Centipawns: s}
}
