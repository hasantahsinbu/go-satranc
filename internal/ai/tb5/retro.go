package tb5

import "go-satranc/internal/chess"

type captureResolver func(*chess.Position, chess.Move) (int8, uint16, bool)

// lossDTMFromChildren recomputes max(child DTM+1) for a loss state whose
// remaining non-capture children are all resolved. Recomputing at finalization
// is intentional: a later shortened win can otherwise leave a stale maximum in
// scratch state and produce a non-canonical DTM.
func lossDTMFromChildren(p *chess.Position, wdl []int8, dtm []uint16, buf []chess.Move, resolve captureResolver) uint16 {
	maxDTM := 0
	moves := chess.GenerateLegalMovesInto(p, buf)
	for _, mv := range moves {
		var cw int8
		var cd uint16
		if mv.Flags.Has(chess.FlagCapture) || mv.Flags.Has(chess.FlagPromotion) {
			var ok bool
			cw, cd, ok = resolve(p, mv)
			if !ok {
				continue
			}
		} else {
			child := *p
			chess.MakeMove(&child, mv)
			ci, ok := predIndex(&child)
			if !ok {
				continue
			}
			cw, cd = wdl[ci], dtm[ci]
		}
		if cw == threeWin && int(cd)+1 > maxDTM {
			maxDTM = int(cd) + 1
		}
	}
	return uint16(maxDTM)
}

// outcomeFromChildren evaluates the exact minimax result of a resolved state.
// It also guards against ever storing a zero-DTM loss with legal moves.
func outcomeFromChildren(p *chess.Position, wdl []int8, dtm []uint16, buf []chess.Move, resolve captureResolver) (int8, uint16) {
	moves := chess.GenerateLegalMovesInto(p, buf)
	if len(moves) == 0 {
		if chess.InCheck(p) {
			return threeLoss, 0
		}
		return threeDraw, dtmNone
	}
	winMin, maxWin := 1<<30, 0
	allKnown, anyLoss, anyDraw, anyWin := true, false, false, false
	for _, mv := range moves {
		var cw int8
		var cd uint16
		if mv.Flags.Has(chess.FlagCapture) || mv.Flags.Has(chess.FlagPromotion) {
			var ok bool
			cw, cd, ok = resolve(p, mv)
			if !ok {
				allKnown = false
				continue
			}
		} else {
			child := *p
			chess.MakeMove(&child, mv)
			ci, ok := predIndex(&child)
			if !ok {
				allKnown = false
				continue
			}
			cw, cd = wdl[ci], dtm[ci]
		}
		switch cw {
		case threeLoss:
			anyLoss = true
			if int(cd)+1 < winMin {
				winMin = int(cd) + 1
			}
		case threeDraw:
			anyDraw = true
		case threeWin:
			anyWin = true
			if int(cd)+1 > maxWin {
				maxWin = int(cd) + 1
			}
		default:
			allKnown = false
		}
	}
	if anyLoss {
		return threeWin, uint16(winMin)
	}
	if !allKnown || anyDraw {
		return threeDraw, dtmNone
	}
	if anyWin {
		return threeLoss, uint16(maxWin)
	}
	return threeDraw, dtmNone
}
