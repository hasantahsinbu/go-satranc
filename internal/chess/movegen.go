package chess

// GeneratePseudoMoves generates all moves ignoring whether the mover's king
// is left in check.
func GeneratePseudoMoves(p *Position) []Move {
	return GeneratePseudoMovesInto(p, make([]Move, 0, 64))
}

// GeneratePseudoMovesInto is the allocation-free form used by hot retrograde
// and search loops. The returned slice aliases buf; callers that need to keep
// it past the next call must copy it.
func GeneratePseudoMovesInto(p *Position, moves []Move) []Move {
	moves = moves[:0]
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
					addPromotions(p, &moves, sq, one, FlagNone)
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

			for _, df := range pawnCaptureOffsets {
				to := sq + dir + df
				if !to.valid() {
					continue
				}
				target := p.Board[to]
				if target != Empty && pieceColor(target) == them {
					if rankOf(to) == promoRank {
						addPromotions(p, &moves, sq, to, FlagCapture)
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
				dirs = queenDirs[:]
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
	moves = append(moves, generateDrops(p, us)...)
	return moves
}

// generateDrops returns every legal-looking Crazyhouse pocket drop for us.
// It is shared by pseudo-move generation and PGN replay. The returned slice
// always has its own backing array so a caller iterating it while appending
// elsewhere can never observe mutating loop bounds.
func generateDrops(p *Position, us Color) []Move {
	if !p.IsCrazyhouse() {
		return nil
	}
	drops := []Move{}
	ci := colorIndex(us)
	for t := Pawn; t <= Queen; t++ {
		if p.Pockets[ci][t] <= 0 {
			continue
		}
		for to := Square(0); to < 128; to++ {
			if to&0x88 != 0 || p.Board[to] != Empty {
				continue
			}
			if t == Pawn && (rankOf(to) == 0 || rankOf(to) == 7) {
				continue
			}
			drops = append(drops, Move{From: NoSquare, To: to, Promo: t, Flags: FlagDrop})
		}
	}
	return drops
}

// legalDropSurvivesKingSafety filters a drop through the same make/unmake king
// safety test every ordinary move already uses. A drop has no origin square,
// so this path must never index p.Board with From.
func legalDropSurvivesKingSafety(p *Position, m Move) bool {
	u := MakeMove(p, m)
	us := p.STM.Opponent()
	safe := kingSafeAfterMove(p, us, u)
	UnmakeMove(p, m, u)
	return safe
}

func addPromotions(p *Position, moves *[]Move, from, to Square, extra MoveFlag) {
	for _, promo := range [4]Piece{Queen, Rook, Bishop, Knight} {
		*moves = append(*moves, Move{
			From:  from,
			To:    to,
			Promo: promo,
			Flags: FlagPromotion | extra,
		})
	}
	if p.IsAntichess() {
		// Antichess promotion may create a (capturable) king.
		*moves = append(*moves, Move{From: from, To: to, Promo: King, Flags: FlagPromotion | extra})
	}
}

func addCastles(p *Position, moves *[]Move, us Color) {
	if p.IsAntichess() {
		return // Antichess has no castling rights or castling moves.
	}
	// Rights gate first (MINIPRO-9): most generated positions have no rights
	// left for the mover, and InCheck is a full attack scan. Both the
	// standard and the Chess960 paths below require a rights bit, so the
	// gate cannot change the generated move set.
	sideRights := uint8(CastleWK | CastleWQ)
	if us == Black {
		sideRights = CastleBK | CastleBQ
	}
	if p.Castling&sideRights == 0 {
		return
	}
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

// kingSafeAfterMove applies the same king-safety rule used by legal move
// generation. Atomic checks are suppressed while the kings are connected;
// winning and double-explosion moves retain their existing terminal overrides.
func kingSafeAfterMove(p *Position, us Color, u Undo) bool {
	king := p.KingSq[colorIndex(us)]
	safe := !king.valid() || !isKingAttacked(p, us)
	if len(u.exploded) > 0 && !king.valid() {
		safe = false // a move exploding one's own king is illegal
	}
	if p.IsAtomic() {
		// A blast containing both kings is a legal drawing resource.
		if AtomicDraw(p) {
			safe = true
		} else if u.kingExploded == p.STM {
			safe = true
		} else if u.kingExploded == us {
			safe = false
		}
	}
	return safe
}

// GenerateLegalMoves filters pseudo-legal moves that leave the king in check.
// Antichess has no check concept and instead mandates a capture whenever one
// is available.
func GenerateLegalMoves(p *Position) []Move {
	return GenerateLegalMovesInto(p, make([]Move, 0, 64))
}

// GenerateLegalMovesInto is the allocation-free legal generator. Pseudo and
// legal moves are filtered in place within buf, so the result aliases buf.
func GenerateLegalMovesInto(p *Position, buf []Move) []Move {
	pseudo := GeneratePseudoMovesInto(p, buf)
	if p.IsAntichess() {
		captures := pseudo[:0]
		for _, m := range pseudo {
			if m.Flags.Has(FlagCapture) || m.Flags.Has(FlagEnPassant) {
				captures = append(captures, m)
			}
		}
		if len(captures) > 0 {
			return captures
		}
		return pseudo
	}
	legal := pseudo[:0]
	for _, m := range pseudo {
		if m.IsDrop() {
			if legalDropSurvivesKingSafety(p, m) {
				legal = append(legal, m)
			}
			continue
		}
		u := MakeMove(p, m)
		us := p.STM.Opponent()
		safe := kingSafeAfterMove(p, us, u)
		UnmakeMove(p, m, u)
		if safe {
			legal = append(legal, m)
		}
	}
	return legal
}

// hasLegalEnPassant reports whether the side to move has a fully legal
// en-passant capture. The local two-pawn trial avoids recursive hash updates;
// every mutated field is restored before returning.
func hasLegalEnPassant(p *Position) bool {
	if !p.EP.valid() || p.Board[p.EP] != Empty {
		return false
	}
	us := p.STM
	capSq := p.EP - 16
	if us == Black {
		capSq = p.EP + 16
	}
	captured := makePiece(Pawn, us.Opponent())
	if !capSq.valid() || p.Board[capSq] != captured {
		return false
	}
	pawn := makePiece(Pawn, us)
	for _, df := range []Square{-1, 1} {
		from := capSq + df
		if !from.valid() || p.Board[from] != pawn {
			continue
		}
		if p.IsAntichess() {
			// Antichess has no check filter, so the geometric capture is legal.
			return true
		}
		prevSTM, prevKingSq := p.STM, p.KingSq
		p.Board[from], p.Board[capSq] = Empty, Empty
		p.Board[p.EP] = pawn
		p.STM = us.Opponent()
		var u Undo
		if p.IsAtomic() {
			m := Move{From: from, To: p.EP, Flags: FlagEnPassant}
			u.exploded, u.kingExploded = applyAtomic(p, m, us)
		}
		safe := kingSafeAfterMove(p, us, u)
		if len(u.exploded) > 0 {
			restoreAtomic(p, u.exploded)
		}
		p.Board[from], p.Board[capSq], p.Board[p.EP] = pawn, captured, Empty
		p.STM, p.KingSq = prevSTM, prevKingSq
		if safe {
			return true
		}
	}
	return false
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
