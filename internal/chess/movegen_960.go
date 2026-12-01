package chess

// addCastles960 generates Chess960 castling moves. In Fischer Random the king
// castles "onto" its rook: the king ends on g1/g8 or c1/c8 and the rook lands
// on f/f8 or d/d8, regardless of their starting files.
func addCastles960(p *Position, moves *[]Move, us Color) {
	if !p.IsChess960() || InCheck(p) {
		return
	}
	them := us.Opponent()
	home := 0
	kingSide, queenSide := CastleWK, CastleWQ
	if us == Black {
		home = 7
		kingSide, queenSide = CastleBK, CastleBQ
	}
	kingSq := p.KingSq[colorIndex(us)]
	if !kingSq.valid() {
		return
	}
	kf := fileOf(kingSq)
	rookPiece := makePiece(Rook, us)

	if p.Castling&kingSide != 0 {
		rookSq := p.RookFrom[colorIndex(us)][0]
		if rookSq.valid() && p.Board[rookSq] == rookPiece && fileOf(rookSq) > kf {
			to := squareAt(6, home)
			rookTo := squareAt(5, home)
			if chess960CastleClear(p, kingSq, rookSq, to, rookTo, them) {
				*moves = append(*moves, Move{From: kingSq, To: to, Flags: FlagCastleK})
			}
		}
	}
	if p.Castling&queenSide != 0 {
		rookSq := p.RookFrom[colorIndex(us)][1]
		if rookSq.valid() && p.Board[rookSq] == rookPiece && fileOf(rookSq) < kf {
			to := squareAt(2, home)
			rookTo := squareAt(3, home)
			if chess960CastleClear(p, kingSq, rookSq, to, rookTo, them) {
				*moves = append(*moves, Move{From: kingSq, To: to, Flags: FlagCastleQ})
			}
		}
	}
}

func chess960CastleClear(p *Position, kingSq, rookSq, kingTo, rookTo Square, them Color) bool {
	// No piece may stand strictly between king and rook.
	if !clearBetween(p, kingSq, rookSq) {
		return false
	}
	// Every square on both travel paths must be free, apart from the original
	// king and rook squares. Checking only the king/rook interval misses a
	// blocker beyond the rook when the king continues to its destination.
	clearPath := func(from, to Square) bool {
		if rankOf(from) != rankOf(to) {
			return false
		}
		step := 1
		if fileOf(to) < fileOf(from) {
			step = -1
		}
		for f := fileOf(from); ; f += step {
			sq := squareAt(f, rankOf(from))
			if sq != kingSq && sq != rookSq && p.Board[sq] != Empty {
				return false
			}
			if f == fileOf(to) {
				return true
			}
		}
	}
	if !clearPath(kingSq, kingTo) || !clearPath(rookSq, rookTo) {
		return false
	}
	// The king may not start in, pass through, or land on an attacked square.
	if IsSquareAttacked(p, kingSq, them) || IsSquareAttacked(p, kingTo, them) {
		return false
	}
	// When the king already stands on its destination there is no intermediate
	// path to walk; the default +1 step would run off the board.
	if fileOf(kingTo) == fileOf(kingSq) {
		return true
	}
	step := 1
	if fileOf(kingTo) < fileOf(kingSq) {
		step = -1
	}
	for f := fileOf(kingSq) + step; f != fileOf(kingTo); f += step {
		if f < 0 || f > 7 {
			return false
		}
		sq := squareAt(f, rankOf(kingSq))
		if sq != kingSq && sq != rookSq && IsSquareAttacked(p, sq, them) {
			return false
		}
	}
	return true
}

func clearBetween(p *Position, a, b Square) bool {
	if rankOf(a) != rankOf(b) {
		return false
	}
	lo, hi := fileOf(a), fileOf(b)
	if lo > hi {
		lo, hi = hi, lo
	}
	for f := lo + 1; f < hi; f++ {
		sq := squareAt(f, rankOf(a))
		if sq != a && sq != b && p.Board[sq] != Empty {
			return false
		}
	}
	return true
}
