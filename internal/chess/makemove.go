package chess

// castleRookSquares resolves the rook's origin and destination for a castling
// move, honouring Chess960 rook files. It returns NoSquare for non-castling
// moves.
func castleRookSquares(p *Position, m Move, us Color) (Square, Square) {
	ci := colorIndex(us)
	home := 0
	if us == Black {
		home = 7
	}
	if m.Flags.Has(FlagCastleK) {
		from, to := squareAt(7, home), squareAt(5, home)
		if p.IsChess960() && p.RookFrom[ci][0].valid() {
			from = p.RookFrom[ci][0]
			to = squareAt(5, rankOf(from))
		}
		return from, to
	}
	if m.Flags.Has(FlagCastleQ) {
		from, to := squareAt(0, home), squareAt(3, home)
		if p.IsChess960() && p.RookFrom[ci][1].valid() {
			from = p.RookFrom[ci][1]
			to = squareAt(3, rankOf(from))
		}
		return from, to
	}
	return NoSquare, NoSquare
}

// MakeMove applies a move to p in place and returns the data needed to undo it.
// The Zobrist hash is maintained incrementally instead of being recomputed
// from scratch; this keeps deep search and legal-move generation fast while
// producing exactly the same key as computeHash.
func MakeMove(p *Position, m Move) Undo {
	oldEPHashed := p.EP.valid() && hasLegalEnPassant(p)
	oldEP := p.EP
	u := Undo{
		Captured:        Empty,
		PrevEP:          p.EP,
		PrevCastling:    p.Castling,
		PrevHalfmove:    p.Halfmove,
		PrevHash:        p.Hash,
		PrevWhiteChecks: p.WhiteChecks,
		PrevBlackChecks: p.BlackChecks,
		PrevPockets:     p.Pockets,
		PrevKingSq:      p.KingSq,
	}
	h := p.Hash
	us := p.STM
	ci := colorIndex(us)
	drop := m.Flags.Has(FlagDrop)
	moving := Empty
	if !drop {
		moving = p.Board[m.From]
		h ^= zPiece[ci][pieceType(moving)][m.From]
	}

	castle := m.Flags.Has(FlagCastleK) || m.Flags.Has(FlagCastleQ)
	rookFrom, rookTo := castleRookSquares(p, m, us)

	if m.Flags.Has(FlagEnPassant) {
		capSq := m.To - 16
		if us == Black {
			capSq = m.To + 16
		}
		u.Captured = p.Board[capSq]
		u.PromotedTo = p.Promoted[capSq]
		if u.Captured != Empty {
			h ^= zPiece[colorIndex(pieceColor(u.Captured))][pieceType(u.Captured)][capSq]
		}
		p.Board[capSq] = Empty
		p.Promoted[capSq] = false
	} else if !drop && p.Board[m.To] != Empty && !(castle && (m.To == rookFrom || m.To == m.From)) {
		// In Chess960 the king may land on its own rook's square, or already
		// occupy its own destination. Neither case is a capture.
		u.Captured = p.Board[m.To]
		u.PromotedTo = p.Promoted[m.To]
		h ^= zPiece[colorIndex(pieceColor(u.Captured))][pieceType(u.Captured)][m.To]
	}

	u.PromotedFrom = false
	if !drop {
		u.PromotedFrom = p.Promoted[m.From]
		p.Board[m.From] = Empty
		p.Promoted[m.From] = false
	}
	if castle {
		// Remove the rook before placing the king so overlapping origin and
		// destination squares (king/rook swapping files) resolve correctly.
		h ^= zPiece[ci][Rook][rookFrom]
		p.Board[rookFrom] = Empty
		p.Promoted[rookFrom] = false
	}
	placed := moving
	if m.Flags.Has(FlagPromotion) {
		placed = makePiece(m.Promo, us)
	}
	if drop {
		placed = makePiece(m.Promo, us)
		if p.Pockets[ci][m.Promo] > 0 {
			p.Pockets[ci][m.Promo]--
		}
		p.Promoted[m.To] = false
	} else if p.IsCrazyhouse() {
		if m.Flags.Has(FlagPromotion) {
			p.Promoted[m.To] = true
		} else {
			p.Promoted[m.To] = u.PromotedFrom
		}
	}
	p.Board[m.To] = placed
	h ^= zPiece[ci][pieceType(placed)][m.To]
	if castle {
		p.Board[rookTo] = makePiece(Rook, us)
		p.Promoted[rookTo] = false
		h ^= zPiece[ci][Rook][rookTo]
	}
	if p.IsCrazyhouse() && u.Captured != Empty && pieceType(u.Captured) != King {
		t := pieceType(u.Captured)
		if u.PromotedTo {
			t = Pawn
		}
		p.Pockets[ci][t]++
	}

	if pieceType(moving) == King {
		p.KingSq[colorIndex(us)] = m.To
	}

	oldCastling := p.Castling
	clearKingRights := func(c Color) {
		if c == White {
			p.Castling &^= CastleWK | CastleWQ
		} else {
			p.Castling &^= CastleBK | CastleBQ
		}
	}
	if pieceType(moving) == King && p.KingSq[ci] == m.To {
		// A king move (including castling) forfeits both rights. Rook slots are
		// identity-based so Chess960 positions off e1/e8 are handled too.
		clearKingRights(us)
	}
	clearRookRights := func(sq Square, c Color) {
		if !sq.valid() {
			return
		}
		if p.IsChess960() {
			ciR := colorIndex(c)
			if p.RookFrom[ciR][0] == sq {
				p.Castling &^= castleRight(c, true)
			}
			if p.RookFrom[ciR][1] == sq {
				p.Castling &^= castleRight(c, false)
			}
		} else if c == White {
			if sq == squareAt(0, 0) {
				p.Castling &^= CastleWQ
			}
			if sq == squareAt(7, 0) {
				p.Castling &^= CastleWK
			}
		} else {
			if sq == squareAt(0, 7) {
				p.Castling &^= CastleBQ
			}
			if sq == squareAt(7, 7) {
				p.Castling &^= CastleBK
			}
		}
	}
	clearRookRights(m.From, us)
	if u.Captured != Empty {
		if pieceType(u.Captured) == King {
			clearKingRights(us.Opponent())
		}
		clearRookRights(m.To, us.Opponent())
	}
	h ^= castleRightsHash(oldCastling) ^ castleRightsHash(p.Castling)

	if oldEPHashed {
		h ^= zEP[fileOf(oldEP)]
	}
	p.EP = NoSquare
	if m.Flags.Has(FlagDoublePush) {
		if us == White {
			p.EP = m.To - 16
		} else {
			p.EP = m.To + 16
		}
	}

	if pieceType(moving) == Pawn || u.Captured != Empty {
		p.Halfmove = 0
	} else {
		p.Halfmove++
	}
	if us == Black {
		p.Fullmove++
	}

	p.STM = us.Opponent()
	h ^= zSide
	newEPHashed := p.EP.valid() && hasLegalEnPassant(p)
	if newEPHashed {
		h ^= zEP[fileOf(p.EP)]
	}
	p.Hash = h

	if p.IsThreeCheck() {
		opponentKing := p.KingSq[colorIndex(us.Opponent())]
		if opponentKing.valid() && IsSquareAttacked(p, opponentKing, us) {
			if us == White {
				p.WhiteChecks++
			} else {
				p.BlackChecks++
			}
		}
	}
	if p.IsAtomic() {
		u.exploded, u.kingExploded = applyAtomic(p, m, us)
		for _, cell := range u.exploded {
			switch pieceType(cell.piece) {
			case King:
				clearKingRights(pieceColor(cell.piece))
			case Rook:
				clearRookRights(cell.sq, pieceColor(cell.piece))
			}
		}
	}
	if p.IsAntichess() {
		// A king may be captured, promoted to, or coexist with another king.
		// Keep the informational square in sync with the board instead of
		// assuming a single royal piece.
		p.refreshKingSquares()
	}
	if p.Variant != "" {
		p.Hash = computeHash(p)
	}
	return u
}

// NullUndo stores the small amount of state changed by a null move.
type NullUndo struct {
	EP       Square
	Hash     uint64
	Halfmove int
	STM      Color
}

// MakeNullMove passes the turn without moving a piece. It is used by search
// pruning and keeps the Zobrist key consistent with the normal make/unmake
// pair.
func MakeNullMove(p *Position) NullUndo {
	u := NullUndo{EP: p.EP, Hash: p.Hash, Halfmove: p.Halfmove, STM: p.STM}
	if p.EP.valid() && hasLegalEnPassant(p) {
		p.Hash ^= zEP[fileOf(p.EP)]
	}
	p.EP = NoSquare
	p.STM = p.STM.Opponent()
	p.Hash ^= zSide
	p.Halfmove++
	return u
}

// UnmakeNullMove restores the position after MakeNullMove.
func UnmakeNullMove(p *Position, u NullUndo) {
	p.EP = u.EP
	p.Hash = u.Hash
	p.Halfmove = u.Halfmove
	p.STM = u.STM
}

// UnmakeMove reverses a move using the Undo returned by MakeMove.
func UnmakeMove(p *Position, m Move, u Undo) {
	mover := p.STM.Opponent()
	p.STM = mover

	if len(u.exploded) > 0 {
		restoreAtomic(p, u.exploded)
		for _, c := range []Color{White, Black} {
			king := makePiece(King, c)
			p.KingSq[colorIndex(c)] = NoSquare
			for sq := Square(0); sq < 128; sq++ {
				if p.Board[sq] == king {
					p.KingSq[colorIndex(c)] = sq
					break
				}
			}
		}
	}

	if m.Flags.Has(FlagDrop) {
		p.Board[m.To] = Empty
		p.Promoted[m.To] = false
	} else if m.Flags.Has(FlagCastleK) || m.Flags.Has(FlagCastleQ) {
		rookFrom, rookTo := castleRookSquares(p, m, mover)
		// Clear both destination squares first, then restore king and rook;
		// this handles every Chess960 overlap (king/rook swapping squares,
		// king or rook already on its destination).
		p.Board[rookTo] = Empty
		p.Board[m.To] = Empty
		p.Board[m.From] = makePiece(King, mover)
		p.Board[rookFrom] = makePiece(Rook, mover)
		p.KingSq[colorIndex(mover)] = m.From
		p.Promoted[rookTo] = false
		p.Promoted[rookFrom] = false
		p.Promoted[m.From] = u.PromotedFrom
		p.Promoted[m.To] = u.PromotedTo
	} else {
		if m.Flags.Has(FlagPromotion) {
			if mover == White {
				p.Board[m.From] = WP
			} else {
				p.Board[m.From] = BP
			}
		} else if m.From != m.To {
			p.Board[m.From] = p.Board[m.To]
		}
		if m.From != m.To || m.Flags.Has(FlagPromotion) {
			p.Board[m.To] = Empty
		}

		if m.Flags.Has(FlagEnPassant) {
			capSq := m.To - 16
			if mover == Black {
				capSq = m.To + 16
			}
			p.Board[capSq] = u.Captured
			p.Promoted[capSq] = u.PromotedTo
			p.Promoted[m.To] = false
		} else if u.Captured != Empty {
			p.Board[m.To] = u.Captured
			p.Promoted[m.To] = u.PromotedTo
		} else {
			p.Promoted[m.To] = u.PromotedTo
		}
		p.Promoted[m.From] = u.PromotedFrom

		if pieceType(p.Board[m.From]) == King {
			p.KingSq[colorIndex(mover)] = m.From
		}
	}
	p.Pockets = u.PrevPockets

	p.Castling = u.PrevCastling
	p.EP = u.PrevEP
	p.Halfmove = u.PrevHalfmove
	p.WhiteChecks = u.PrevWhiteChecks
	p.BlackChecks = u.PrevBlackChecks
	if p.IsAntichess() {
		p.KingSq = u.PrevKingSq
	}
	if mover == Black {
		p.Fullmove--
	}
	p.Hash = u.PrevHash
}
