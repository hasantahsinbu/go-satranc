package chess

// atomicExplode removes the piece at centre plus all non-pawn pieces in the
// surrounding 3x3 area. It returns the cells it cleared (for undo). Pawns on
// adjacent squares survive; the piece on the centre square is always removed.
func atomicExplode(p *Position, centre Square) []explodedCell {
	var cleared []explodedCell
	cf, cr := fileOf(centre), rankOf(centre)
	for df := -1; df <= 1; df++ {
		for dr := -1; dr <= 1; dr++ {
			f, r := cf+df, cr+dr
			if f < 0 || f > 7 || r < 0 || r > 7 {
				continue
			}
			sq := squareAt(f, r)
			pc := p.Board[sq]
			if pc == Empty {
				continue
			}
			centreCell := f == cf && r == cr
			if centreCell || pieceType(pc) != Pawn {
				cleared = append(cleared, explodedCell{sq: sq, piece: pc})
				p.Board[sq] = Empty
			}
		}
	}
	return cleared
}

// applyAtomic handles an atomic capture after the move has been placed. It
// returns the explosion record for undo and which king (if any) was exploded.
func applyAtomic(p *Position, m Move, us Color) ([]explodedCell, Color) {
	if !p.IsAtomic() {
		return nil, 0
	}
	isCapture := m.Flags.Has(FlagCapture) || m.Flags.Has(FlagEnPassant)
	if !isCapture {
		return nil, 0
	}
	cleared := atomicExplode(p, m.To)
	opponent := us.Opponent()
	first := Color(0)
	for _, cell := range cleared {
		if cell.piece == makePiece(King, us) || cell.piece == makePiece(King, opponent) {
			kingColor := us
			if cell.piece == makePiece(King, opponent) {
				kingColor = opponent
			}
			p.KingSq[colorIndex(kingColor)] = NoSquare
			if first == 0 {
				first = kingColor
			}
		}
	}
	if AtomicDraw(p) {
		return cleared, 0 // both kings exploded: a draw, not a win
	}
	if first != 0 {
		return cleared, first
	}
	return cleared, 0
}

// AtomicDraw reports an explosion that removed both kings.
func AtomicDraw(p *Position) bool {
	return p.IsAtomic() && !p.KingSq[0].valid() && !p.KingSq[1].valid()
}

// restoreAtomic reinstates squares cleared by an atomic explosion.
func restoreAtomic(p *Position, cells []explodedCell) {
	for i := len(cells) - 1; i >= 0; i-- {
		p.Board[cells[i].sq] = cells[i].piece
	}
}

// AtomicWinner reports a king exploded by an atomic capture, if any.
func AtomicWinner(p *Position) Color {
	if !p.IsAtomic() || AtomicDraw(p) {
		return 0
	}
	if !p.KingSq[0].valid() {
		return Black
	}
	if !p.KingSq[1].valid() {
		return White
	}
	return 0
}
