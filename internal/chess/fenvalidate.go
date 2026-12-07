package chess

import (
	"fmt"
	"strconv"
	"strings"
)

// ValidateFEN performs strict validation of a FEN string. It accepts the six
// standard fields and rejects malformed boards, duplicate kings, pawns on the
// first or last rank, illegal castling/en-passant fields and positions where
// the side that is not to move is in check.
func ValidateFEN(fen string) error {
	p, err := FromFEN(fen)
	if err != nil {
		return err
	}
	fields := strings.Fields(fen)

	if fields[2] != "-" {
		seen := make(map[byte]bool)
		for i := 0; i < len(fields[2]); i++ {
			ch := fields[2][i]
			if ch != 'K' && ch != 'Q' && ch != 'k' && ch != 'q' &&
				!(ch >= 'A' && ch <= 'H') && !(ch >= 'a' && ch <= 'h') {
				return fmt.Errorf("invalid castling field %q", fields[2])
			}
			if seen[ch] {
				return fmt.Errorf("duplicate castling right %q", ch)
			}
			seen[ch] = true
		}
	}

	half, err := strconv.Atoi(fields[4])
	if err != nil || half < 0 || strconv.Itoa(half) != fields[4] {
		return fmt.Errorf("invalid halfmove clock %q", fields[4])
	}
	full, err := strconv.Atoi(fields[5])
	if err != nil || full < 1 || strconv.Itoa(full) != fields[5] {
		return fmt.Errorf("invalid fullmove number %q", fields[5])
	}

	kingCount := [2]int{}
	pieceCount := [2]int{}
	pawnCount := [2]int{}
	for sq := Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 || p.Board[sq] == Empty {
			continue
		}
		ci := colorIndex(pieceColor(p.Board[sq]))
		pieceCount[ci]++
		switch pieceType(p.Board[sq]) {
		case King:
			kingCount[ci]++
		case Pawn:
			pawnCount[ci]++
			if rankOf(sq) == 0 || rankOf(sq) == 7 {
				return fmt.Errorf("pawn on first or last rank")
			}
		}
	}
	if p.IsAtomic() {
		if kingCount[0] > 1 || kingCount[1] > 1 {
			return fmt.Errorf("each side must have at most one king in Atomic")
		}
	} else if p.IsAntichess() {
		// Zero, one, or several kings are legal: kings are ordinary pieces.
	} else if kingCount[0] != 1 || kingCount[1] != 1 {
		return fmt.Errorf("each side must have exactly one king")
	}
	if pieceCount[0] > 16 || pieceCount[1] > 16 {
		return fmt.Errorf("a side cannot have more than 16 pieces")
	}
	if pawnCount[0] > 8 || pawnCount[1] > 8 {
		return fmt.Errorf("a side cannot have more than 8 pawns")
	}

	if p.IsChess960() {
		for _, color := range []Color{White, Black} {
			ci := colorIndex(color)
			kingSideRight, queenSideRight := CastleWK, CastleWQ
			if color == Black {
				kingSideRight, queenSideRight = CastleBK, CastleBQ
			}
			if p.Castling&kingSideRight != 0 {
				sq := p.RookFrom[ci][0]
				if !sq.valid() || p.Board[sq] != makePiece(Rook, color) {
					return fmt.Errorf("castling right without a rook on its declared file")
				}
			}
			if p.Castling&queenSideRight != 0 {
				sq := p.RookFrom[ci][1]
				if !sq.valid() || p.Board[sq] != makePiece(Rook, color) {
					return fmt.Errorf("castling right without a rook on its declared file")
				}
			}
		}
	} else {
		if p.Castling&CastleWK != 0 && (p.Board[4] != WK || p.Board[7] != WR) {
			return fmt.Errorf("castling right K without king and rook on home squares")
		}
		if p.Castling&CastleWQ != 0 && (p.Board[4] != WK || p.Board[0] != WR) {
			return fmt.Errorf("castling right Q without king and rook on home squares")
		}
		if p.Castling&CastleBK != 0 && (p.Board[116] != BK || p.Board[119] != BR) {
			return fmt.Errorf("castling right k without king and rook on home squares")
		}
		if p.Castling&CastleBQ != 0 && (p.Board[116] != BK || p.Board[112] != BR) {
			return fmt.Errorf("castling right q without king and rook on home squares")
		}
	}

	if p.EP.valid() {
		if p.Board[p.EP] != Empty {
			return fmt.Errorf("en passant target square %s is occupied", squareName(p.EP))
		}
		wantRank := 2
		behind := p.EP + 16
		front := p.EP - 16
		expected := WP
		if p.STM == White {
			wantRank = 5
			behind = p.EP - 16
			front = p.EP + 16
			expected = BP
		}
		if rankOf(p.EP) != wantRank {
			return fmt.Errorf("en passant square %s is inconsistent with side to move", squareName(p.EP))
		}
		if behind.valid() && p.Board[behind] != expected {
			return fmt.Errorf("no pawn behind en passant square %s", squareName(p.EP))
		}
		if front.valid() && p.Board[front] != Empty {
			return fmt.Errorf("en passant path is blocked at %s", squareName(front))
		}
	}

	if !p.IsAntichess() {
		other := p.STM.Opponent()
		if isKingAttacked(&p, other) {
			return fmt.Errorf("side not to move is in check")
		}
	}
	return nil
}
