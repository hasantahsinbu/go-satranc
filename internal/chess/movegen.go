package chess

// GeneratePseudoMoves generates all moves ignoring whether the mover's king
// is left in check.
func GeneratePseudoMoves(p *Position) []Move {
	moves := make([]Move, 0, 64)
	us := p.STM
	them := us.Opponent()

	for sq := Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			sq += 7 // skip the 8 off-board squares in this rank
			continue
		}
		pc := p.Board[sq]
		if pc == Empty || pieceColor(pc) != us {
			continue
		}
		t := pieceType(pc)

		switch t {
		case Pawn:
			dir := Square(16)
			startRank := 1
			promoRank := 7
			if us == Black {
				dir = -16
				startRank = 6
				promoRank = 0
			}

			one := sq + dir
			if one.valid() && p.Board[one] == Empty {
				if rankOf(one) == promoRank {
					addPromotions(&moves, sq, one, FlagNone)
				} else {
					moves = append(moves, Move{From: sq, To: one})
					if rankOf(sq) == startRank {
						two := sq + 2*dir
						if two.valid() && p.Board[two] == Empty {
							moves = append(moves, Move{From: sq, To: two, Flags: FlagDoublePush})
						}
					}
				}
			}

			for _, df := range []Square{-1, 1} {
				to := sq + dir + df
				if !to.valid() {
					continue
				}
				target := p.Board[to]
				if target != Empty && pieceColor(target) == them {
					if rankOf(to) == promoRank {
						addPromotions(&moves, sq, to, FlagCapture)
					} else {
						moves = append(moves, Move{From: sq, To: to, Flags: FlagCapture})
					}
				} else if target == Empty && to == p.EP {
					moves = append(moves, Move{From: sq, To: to, Flags: FlagEnPassant})
				}
			}

		case Knight:
			for _, off := range knightOffsets {
				to := sq + off
				if !to.valid() {
					continue
				}
				target := p.Board[to]
				if target == Empty || pieceColor(target) == them {
					f := FlagNone
					if target != Empty {
						f = FlagCapture
					}
					moves = append(moves, Move{From: sq, To: to, Flags: f})
				}
			}

		case King:
			for _, off := range kingOffsets {
				to := sq + off
				if !to.valid() {
					continue
				}
				target := p.Board[to]
				if target == Empty || pieceColor(target) == them {
					f := FlagNone
					if target != Empty {
						if p.IsAtomic() {
							continue // kings may not make capture moves in Atomic
						}
						f = FlagCapture
					}
					moves = append(moves, Move{From: sq, To: to, Flags: f})
				}
			}
			addCastles(p, &moves, us)

		default:
			var dirs []Square
			switch t {
			case Bishop:
				dirs = bishopDirs[:]
			case Rook:
				dirs = rookDirs[:]
			case Queen:
				dirs = []Square{16, -16, 1, -1, 17, 15, -15, -17}
			}
			for _, dir := range dirs {
				to := sq + dir
				for to.valid() {
					target := p.Board[to]
					if target == Empty {
						moves = append(moves, Move{From: sq, To: to})
					} else {
						if pieceColor(target) == them {
							moves = append(moves, Move{From: sq, To: to, Flags: FlagCapture})
						}
						break
					}
					to += dir
				}
			}
		}
	}
	return moves
}

func addPromotions(moves *[]Move, from, to Square, extra MoveFlag) {
	for _, promo := range []Piece{Queen, Rook, Bishop, Knight} {
		*moves = append(*moves, Move{
			From:  from,
			To:    to,
			Promo: promo,
			Flags: FlagPromotion | extra,
		})
	}
}

func addCastles(p *Position, moves *[]Move, us Color) {
	if InCheck(p) {
		return
	}
	if p.IsChess960() {
		addCastles960(p, moves, us)
		return
	}
	them := us.Opponent()
	if us == White {
		e, f, g, h := squareAt(4, 0), squareAt(5, 0), squareAt(6, 0), squareAt(7, 0)
		b, c, d, a := squareAt(1, 0), squareAt(2, 0), squareAt(3, 0), squareAt(0, 0)
		if p.Board[e] == WK && p.Castling&CastleWK != 0 && p.Board[h] == WR &&
			p.Board[f] == Empty && p.Board[g] == Empty &&
			!IsSquareAttacked(p, f, them) && !IsSquareAttacked(p, g, them) {
			*moves = append(*moves, Move{From: e, To: g, Flags: FlagCastleK})
		}
		if p.Board[e] == WK && p.Castling&CastleWQ != 0 && p.Board[a] == WR &&
			p.Board[b] == Empty && p.Board[c] == Empty && p.Board[d] == Empty &&
			!IsSquareAttacked(p, d, them) && !IsSquareAttacked(p, c, them) {
			*moves = append(*moves, Move{From: e, To: c, Flags: FlagCastleQ})
		}
	} else {
		e, f, g, h := squareAt(4, 7), squareAt(5, 7), squareAt(6, 7), squareAt(7, 7)
		b, c, d, a := squareAt(1, 7), squareAt(2, 7), squareAt(3, 7), squareAt(0, 7)
		if p.Board[e] == BK && p.Castling&CastleBK != 0 && p.Board[h] == BR &&
			p.Board[f] == Empty && p.Board[g] == Empty &&
			!IsSquareAttacked(p, f, them) && !IsSquareAttacked(p, g, them) {
			*moves = append(*moves, Move{From: e, To: g, Flags: FlagCastleK})
		}
		if p.Board[e] == BK && p.Castling&CastleBQ != 0 && p.Board[a] == BR &&
			p.Board[b] == Empty && p.Board[c] == Empty && p.Board[d] == Empty &&
			!IsSquareAttacked(p, d, them) && !IsSquareAttacked(p, c, them) {
			*moves = append(*moves, Move{From: e, To: c, Flags: FlagCastleQ})
		}
	}
}

// GenerateLegalMoves filters pseudo-legal moves that leave the king in check.
func GenerateLegalMoves(p *Position) []Move {
	pseudo := GeneratePseudoMoves(p)
	legal := make([]Move, 0, len(pseudo))
	for _, m := range pseudo {
		u := MakeMove(p, m)
		us := p.STM.Opponent()
		king := p.KingSq[colorIndex(us)]
		safe := !king.valid() || !IsSquareAttacked(p, king, p.STM)
		if len(u.exploded) > 0 && !king.valid() {
			safe = false // a move exploding one's own king is illegal
		}
		if p.IsAtomic() {
			// Exploding the enemy king wins immediately, even when the mover
			// would otherwise remain in check. Self-explosion stays illegal.
			if u.kingExploded == p.STM {
				safe = true
			} else if u.kingExploded == us {
				safe = false
			}
		}
		UnmakeMove(p, m, u)
		if safe {
			legal = append(legal, m)
		}
	}
	return legal
}

// LegalTargets returns the destination squares reachable from a given square.
func LegalTargets(p *Position, from Square) []Square {
	var out []Square
	for _, m := range GenerateLegalMoves(p) {
		if m.From == from {
			out = append(out, m.To)
		}
	}
	return out
}
