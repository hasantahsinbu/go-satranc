package chess

import (
	"fmt"
	"strconv"
	"strings"
)

// Position is the complete state of a chess game.
type Position struct {
	Board    [128]Piece
	STM      Color
	Castling uint8
	EP       Square
	Halfmove int
	Fullmove int
	KingSq   [2]Square
	Hash     uint64
}

// NewGame returns the standard starting position.
func NewGame() Position {
	var p Position
	for sq := Square(0); sq < 128; sq++ {
		p.Board[sq] = Empty
	}
	back := [8]Piece{WR, WN, WB, WQ, WK, WB, WN, WR}
	for f, pc := range back {
		p.Board[squareAt(f, 0)] = pc
	}
	bback := [8]Piece{BR, BN, BB, BQ, BK, BB, BN, BR}
	for f := 0; f < 8; f++ {
		p.Board[squareAt(f, 1)] = WP
		p.Board[squareAt(f, 7)] = bback[f]
		p.Board[squareAt(f, 6)] = BP
	}
	p.STM = White
	p.Castling = CastleWK | CastleWQ | CastleBK | CastleBQ
	p.EP = NoSquare
	p.Fullmove = 1
	p.KingSq[colorIndex(White)] = squareAt(4, 0)
	p.KingSq[colorIndex(Black)] = squareAt(4, 7)
	p.Hash = computeHash(&p)
	return p
}

// Clone returns a deep copy, used by the AI so search never mutates live state.
func (p *Position) Clone() Position {
	c := *p
	c.Hash = computeHash(&c)
	return c
}

// FEN serializes the position in Forsyth-Edwards Notation.
func (p *Position) FEN() string {
	var b strings.Builder
	for rank := 7; rank >= 0; rank-- {
		empty := 0
		for file := 0; file < 8; file++ {
			pc := p.Board[squareAt(file, rank)]
			if pc == Empty {
				empty++
				continue
			}
			if empty > 0 {
				b.WriteString(strconv.Itoa(empty))
				empty = 0
			}
			b.WriteString(pieceFEN(pc))
		}
		if empty > 0 {
			b.WriteString(strconv.Itoa(empty))
		}
		if rank > 0 {
			b.WriteByte('/')
		}
	}
	b.WriteByte(' ')
	if p.STM == White {
		b.WriteByte('w')
	} else {
		b.WriteByte('b')
	}
	b.WriteByte(' ')
	if p.Castling == 0 {
		b.WriteByte('-')
	} else {
		if p.Castling&CastleWK != 0 {
			b.WriteByte('K')
		}
		if p.Castling&CastleWQ != 0 {
			b.WriteByte('Q')
		}
		if p.Castling&CastleBK != 0 {
			b.WriteByte('k')
		}
		if p.Castling&CastleBQ != 0 {
			b.WriteByte('q')
		}
	}
	b.WriteByte(' ')
	if p.EP.valid() {
		b.WriteString(squareName(p.EP))
	} else {
		b.WriteByte('-')
	}
	b.WriteByte(' ')
	b.WriteString(strconv.Itoa(p.Halfmove))
	b.WriteByte(' ')
	b.WriteString(strconv.Itoa(p.Fullmove))
	return b.String()
}

func pieceFEN(pc Piece) string {
	var s string
	switch pieceType(pc) {
	case Pawn:
		s = "p"
	case Knight:
		s = "n"
	case Bishop:
		s = "b"
	case Rook:
		s = "r"
	case Queen:
		s = "q"
	case King:
		s = "k"
	}
	if pc > 0 {
		return strings.ToUpper(s)
	}
	return s
}

// FromFEN parses a FEN string into a Position.
func FromFEN(fen string) (Position, error) {
	var p Position
	fields := strings.Fields(fen)
	if len(fields) != 6 {
		return p, fmt.Errorf("FEN must have 6 fields, got %d", len(fields))
	}
	for sq := Square(0); sq < 128; sq++ {
		p.Board[sq] = Empty
	}
	rank := 7
	file := 0
	for _, ch := range fields[0] {
		if ch == '/' {
			if file != 8 || rank == 0 {
				return p, fmt.Errorf("invalid FEN board")
			}
			rank--
			file = 0
			continue
		}
		if ch >= '1' && ch <= '8' {
			file += int(ch - '0')
			continue
		}
		pc, ok := fenPiece(ch)
		if !ok || file > 7 || rank < 0 {
			return p, fmt.Errorf("invalid FEN piece %q", ch)
		}
		p.Board[squareAt(file, rank)] = pc
		file++
	}
	if rank != 0 || file != 8 {
		return p, fmt.Errorf("invalid FEN board dimensions")
	}
	// Structural sanity shared by every FEN consumer, not only /api/new.
	kings := [2]int{}
	for sq := Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		pc := p.Board[sq]
		if pc == Empty {
			continue
		}
		if pieceType(pc) == King {
			kings[colorIndex(pieceColor(pc))]++
		} else if pieceType(pc) == Pawn && (rankOf(sq) == 0 || rankOf(sq) == 7) {
			return p, fmt.Errorf("pawn on first or last rank")
		}
	}
	if kings[0] != 1 || kings[1] != 1 {
		return p, fmt.Errorf("each side must have exactly one king")
	}
	switch fields[1] {
	case "w":
		p.STM = White
	case "b":
		p.STM = Black
	default:
		return p, fmt.Errorf("invalid FEN side %q", fields[1])
	}
	p.Castling = 0
	seenCastle := map[rune]bool{}
	if fields[2] == "-" {
		seenCastle['-'] = true // the only legal way to spell "no castling"
	}
	for _, ch := range fields[2] {
		if ch == '-' {
			if fields[2] != "-" {
				return p, fmt.Errorf("invalid castling field %q", fields[2])
			}
			continue
		}
		if seenCastle[ch] {
			return p, fmt.Errorf("duplicate castling right %q", ch)
		}
		seenCastle[ch] = true
		switch ch {
		case 'K':
			p.Castling |= CastleWK
		case 'Q':
			p.Castling |= CastleWQ
		case 'k':
			p.Castling |= CastleBK
		case 'q':
			p.Castling |= CastleBQ
		default:
			return p, fmt.Errorf("invalid castling field %q", fields[2])
		}
	}
	if fields[3] == "-" {
		p.EP = NoSquare
	} else {
		p.EP = parseSquare(fields[3])
		if !p.EP.valid() {
			return p, fmt.Errorf("invalid FEN en passant %q", fields[3])
		}
	}
	half, halfErr := strconv.Atoi(fields[4])
	full, fullErr := strconv.Atoi(fields[5])
	if halfErr != nil || half < 0 || strconv.Itoa(half) != fields[4] {
		return p, fmt.Errorf("invalid halfmove clock %q", fields[4])
	}
	if fullErr != nil || full < 1 || strconv.Itoa(full) != fields[5] {
		return p, fmt.Errorf("invalid fullmove number %q", fields[5])
	}
	p.Halfmove, p.Fullmove = half, full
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
	p.Hash = computeHash(&p)
	return p, nil
}

func fenPiece(ch rune) (Piece, bool) {
	var base Piece
	switch strings.ToLower(string(ch)) {
	case "p":
		base = Pawn
	case "n":
		base = Knight
	case "b":
		base = Bishop
	case "r":
		base = Rook
	case "q":
		base = Queen
	case "k":
		base = King
	default:
		return Empty, false
	}
	if ch >= 'A' && ch <= 'Z' {
		return base, true
	}
	return -base, true
}

// FlatBoard returns a 64-element array (a1..h8) for client rendering.
func (p *Position) FlatBoard() [64]Piece {
	var out [64]Piece
	for rank := 0; rank < 8; rank++ {
		for file := 0; file < 8; file++ {
			out[rank*8+file] = p.Board[squareAt(file, rank)]
		}
	}
	return out
}
