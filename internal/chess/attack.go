package chess

// IsSquareAttacked reports whether sq is attacked by any piece of color by.
func IsSquareAttacked(p *Position, sq Square, by Color) bool {
	if !sq.valid() {
		return false
	}

	// Pawn attacks come from one rank "behind" the target.
	var pf1, pf2 Square
	if by == White {
		pf1, pf2 = sq-17, sq-15
	} else {
		pf1, pf2 = sq+17, sq+15
	}
	pawn := makePiece(Pawn, by)
	if pf1.valid() && p.Board[pf1] == pawn {
		return true
	}
	if pf2.valid() && p.Board[pf2] == pawn {
		return true
	}

	knight := makePiece(Knight, by)
	for _, off := range knightOffsets {
		t := sq + off
		if t.valid() && p.Board[t] == knight {
			return true
		}
	}

	// In Atomic chess two kings may legally stand next to each other: a king
	// capture would explode the capturer, so adjacency is not an attack.
	if !p.IsAtomic() {
		king := makePiece(King, by)
		for _, off := range kingOffsets {
			t := sq + off
			if t.valid() && p.Board[t] == king {
				return true
			}
		}
	}

	rook := makePiece(Rook, by)
	queen := makePiece(Queen, by)
	for _, dir := range rookDirs {
		t := sq + dir
		for t.valid() {
			pc := p.Board[t]
			if pc != Empty {
				if pc == rook || pc == queen {
					return true
				}
				break
			}
			t += dir
		}
	}

	bishop := makePiece(Bishop, by)
	for _, dir := range bishopDirs {
		t := sq + dir
		for t.valid() {
			pc := p.Board[t]
			if pc != Empty {
				if pc == bishop || pc == queen {
					return true
				}
				break
			}
			t += dir
		}
	}

	return false
}

// atomicKingsConnected reports whether the two kings are adjacent. Atomic
// checks do not apply in that configuration because a capture destroying one
// king would also destroy the other.
func atomicKingsConnected(p *Position) bool {
	if !p.IsAtomic() {
		return false
	}
	wk, bk := p.KingSq[colorIndex(White)], p.KingSq[colorIndex(Black)]
	if !wk.valid() || !bk.valid() {
		return false
	}
	df := fileOf(wk) - fileOf(bk)
	if df < 0 {
		df = -df
	}
	dr := rankOf(wk) - rankOf(bk)
	if dr < 0 {
		dr = -dr
	}
	return df <= 1 && dr <= 1
}

// isKingAttacked is the check test for one side. In Atomic, no checks apply
// while the kings are connected; ordinary attack queries remain unchanged for
// callers that need geometric attacks rather than check status.
func isKingAttacked(p *Position, c Color) bool {
	if p.IsAntichess() {
		// Kings are ordinary pieces: there is no check or checkmate concept.
		return false
	}
	if atomicKingsConnected(p) {
		return false
	}
	k := p.KingSq[colorIndex(c)]
	return k.valid() && IsSquareAttacked(p, k, c.Opponent())
}

// InCheck reports whether the side to move is in check.
func InCheck(p *Position) bool { return isKingAttacked(p, p.STM) }
