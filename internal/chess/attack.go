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

// InCheck reports whether the side to move is in check.
func InCheck(p *Position) bool {
	k := p.KingSq[colorIndex(p.STM)]
	if !k.valid() {
		return false
	}
	return IsSquareAttacked(p, k, p.STM.Opponent())
}
