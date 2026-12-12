package chess

import (
	"fmt"
	"sort"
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

	// Variant and variant-specific state. Standard games leave these at their
	// zero values, which preserves all existing behaviour.
	Variant     string
	WhiteChecks int
	BlackChecks int
	// RookFrom[color][0/1] records the original rook files for Chess960
	// castling, where 0 is the kingside rook and 1 the queenside rook.
	RookFrom [2][2]Square

	// Crazyhouse state. Pockets is indexed by colorIndex then by piece type
	// (1..5; kings can never enter a pocket). Promoted marks pieces that were
	// created by promotion so a later capture returns a pawn to the pocket.
	Pockets  [2][6]int8
	Promoted [128]bool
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
	b.Grow(80) // typical FEN length; avoids builder regrowth (MINIPRO-9)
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
	if p.IsCrazyhouse() {
		b.WriteByte('[')
		for _, t := range []Piece{Queen, Rook, Bishop, Knight, Pawn} {
			wc := int(p.Pockets[colorIndex(White)][t])
			bc := int(p.Pockets[colorIndex(Black)][t])
			letter := pieceLetter(t)
			if letter == "" {
				letter = "P"
			}
			for i := 0; i < wc; i++ {
				b.WriteString(letter)
			}
			for i := 0; i < bc; i++ {
				b.WriteString(strings.ToLower(letter))
			}
		}
		b.WriteByte(']')
	}
	b.WriteByte(' ')
	if p.STM == White {
		b.WriteByte('w')
	} else {
		b.WriteByte('b')
	}
	b.WriteByte(' ')
	if p.Castling == 0 || p.IsAntichess() {
		b.WriteByte('-')
	} else if p.Variant == string(VariantChess960) {
		// Shredder-FEN: castling rights are the file letters of the rooks.
		if p.Castling&CastleWK != 0 && p.RookFrom[colorIndex(White)][0].valid() {
			b.WriteByte(byte('A' + fileOf(p.RookFrom[colorIndex(White)][0])))
		}
		if p.Castling&CastleWQ != 0 && p.RookFrom[colorIndex(White)][1].valid() {
			b.WriteByte(byte('A' + fileOf(p.RookFrom[colorIndex(White)][1])))
		}
		if p.Castling&CastleBK != 0 && p.RookFrom[colorIndex(Black)][0].valid() {
			b.WriteByte(byte('a' + fileOf(p.RookFrom[colorIndex(Black)][0])))
		}
		if p.Castling&CastleBQ != 0 && p.RookFrom[colorIndex(Black)][1].valid() {
			b.WriteByte(byte('a' + fileOf(p.RookFrom[colorIndex(Black)][1])))
		}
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
	switch p.Variant {
	case string(VariantChess960):
		// Shredder castling letters already identify Chess960. Once no rights
		// remain, an explicit marker prevents the FEN becoming indistinguishable
		// from an orthodox position while leaving legacy six-field FENs stable.
		if p.Castling == 0 {
			b.WriteString(" +chess960")
		}
	case string(VariantThreeCheck):
		b.WriteString(" +")
		b.WriteString(strconv.Itoa(p.WhiteChecks))
		b.WriteByte('+')
		b.WriteString(strconv.Itoa(p.BlackChecks))
	case string(VariantKOTH):
		b.WriteString(" +koth")
	case string(VariantAtomic):
		b.WriteString(" +atomic")
	case string(VariantAntichess):
		b.WriteString(" +antichess")
	}
	return b.String()
}

// pieceFENTable maps a signed piece (-6..6) to its FEN letter without the
// per-piece strings.ToUpper allocation the old implementation paid
// (MINIPRO-9).
var pieceFENTable = [13]string{"k", "q", "r", "b", "n", "p", "", "P", "N", "B", "R", "Q", "K"}

func pieceFEN(pc Piece) string {
	if pc < -6 || pc > 6 {
		return ""
	}
	return pieceFENTable[pc+6]
}

// FromFEN parses a FEN string into a Position.
func FromFEN(fen string) (Position, error) {
	var p Position
	fields := strings.Fields(fen)
	if len(fields) != 6 && len(fields) != 7 {
		return p, fmt.Errorf("FEN must have 6 or 7 fields, got %d", len(fields))
	}
	marker := ""
	if len(fields) == 7 {
		marker = strings.ToLower(strings.TrimSpace(fields[6]))
	}
	antichessFEN := marker == "+antichess"
	atomicFEN := marker == "+atomic"
	for sq := Square(0); sq < 128; sq++ {
		p.Board[sq] = Empty
	}
	rank := 7
	file := 0
	boardField := fields[0]
	crazyhouse := false
	if idx := strings.IndexByte(boardField, '['); idx >= 0 {
		if !strings.HasSuffix(boardField, "]") {
			return p, fmt.Errorf("invalid Crazyhouse pocket encoding")
		}
		pocket := boardField[idx+1 : len(boardField)-1]
		boardField = boardField[:idx]
		crazyhouse = true
		for _, ch := range pocket {
			t := PieceFromLetter(string(ch))
			if t == Empty || t == King {
				return p, fmt.Errorf("invalid Crazyhouse pocket piece %q", string(ch))
			}
			if ch >= 'A' && ch <= 'Z' {
				p.Pockets[colorIndex(White)][t]++
			} else {
				p.Pockets[colorIndex(Black)][t]++
			}
			if p.Pockets[0][t]+p.Pockets[1][t] > 16 {
				return p, fmt.Errorf("crazyhouse pocket is too large")
			}
		}
	}
	for _, ch := range boardField {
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
	if err := validatePieceStructure(&p, atomicFEN, antichessFEN); err != nil {
		return p, err
	}
	p.refreshKingSquares()
	if crazyhouse {
		p.Variant = string(VariantCrazyhouse)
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
	if antichessFEN && fields[2] != "-" {
		return p, fmt.Errorf("antichess does not allow castling rights")
	}
	// Duplicate castling-right tracking as a bitmask instead of a heap map
	// per parse (MINIPRO-9).
	var seenCastle uint32
	if fields[2] == "-" {
		seenCastle |= castleRightBit('-') // the only legal way to spell "no castling"
	}
	whiteRooks := []int{}
	blackRooks := []int{}
	for _, ch := range fields[2] {
		if ch == '-' {
			if fields[2] != "-" {
				return p, fmt.Errorf("invalid castling field %q", fields[2])
			}
			continue
		}
		if bit := castleRightBit(ch); bit != 0 {
			if seenCastle&bit != 0 {
				return p, fmt.Errorf("duplicate castling right %q", ch)
			}
			seenCastle |= bit
		}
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
			// Shredder-FEN uses A-H (white) / a-h (black) to name the file of
			// the castling rook.
			if ch >= 'A' && ch <= 'H' {
				whiteRooks = append(whiteRooks, int(ch-'A'))
			} else if ch >= 'a' && ch <= 'h' {
				blackRooks = append(blackRooks, int(ch-'a'))
			} else {
				return p, fmt.Errorf("invalid castling field %q", fields[2])
			}
		}
	}
	if len(whiteRooks) > 0 || len(blackRooks) > 0 {
		if seenCastle&castleRightBit('K') != 0 || seenCastle&castleRightBit('Q') != 0 || seenCastle&castleRightBit('k') != 0 || seenCastle&castleRightBit('q') != 0 {
			return p, fmt.Errorf("mixed KQkq and Shredder castling encodings %q", fields[2])
		}
		if len(whiteRooks) > 2 || len(blackRooks) > 2 {
			return p, fmt.Errorf("too many castling rooks in %q", fields[2])
		}
		// A single Shredder letter names the rook's file; its side is decided
		// by comparing that file to the king's file. With two letters the
		// lower file is queenside, the higher file kingside.
		assign := func(files []int, c Color) {
			if len(files) == 0 {
				return
			}
			rank := 0
			if c == Black {
				rank = 7
			}
			ci := colorIndex(c)
			kf := -1
			if p.KingSq[ci].valid() {
				kf = fileOf(p.KingSq[ci])
			}
			sort.Ints(files)
			if len(files) == 1 {
				if kf >= 0 && files[0] > kf {
					p.Castling |= castleRight(c, true)
					p.RookFrom[ci][0] = squareAt(files[0], rank)
				} else {
					p.Castling |= castleRight(c, false)
					p.RookFrom[ci][1] = squareAt(files[0], rank)
				}
				return
			}
			p.Castling |= castleRight(c, false)
			p.RookFrom[ci][1] = squareAt(files[0], rank)
			p.Castling |= castleRight(c, true)
			p.RookFrom[ci][0] = squareAt(files[len(files)-1], rank)
		}
		assign(whiteRooks, White)
		assign(blackRooks, Black)
		p.Variant = string(VariantChess960)
	}
	// Three-Check appends a " +w+b" field recording checks delivered.
	if len(fields) == 7 {
		c := fields[6]
		if crazyhouse && c != "+crazyhouse" {
			return p, fmt.Errorf("conflicting variant marker %q with Crazyhouse pockets", c)
		}
		if c == "+koth" {
			p.Variant = string(VariantKOTH)
		} else if c == "+atomic" {
			p.Variant = string(VariantAtomic)
		} else if c == "+antichess" {
			p.Variant = string(VariantAntichess)
			p.Castling = 0
			p.RookFrom = [2][2]Square{}
		} else if c == "+crazyhouse" {
			if p.Variant != "" && p.Variant != string(VariantCrazyhouse) {
				return p, fmt.Errorf("conflicting Crazyhouse marker")
			}
			p.Variant = string(VariantCrazyhouse)
		} else if c == "+chess960" {
			// KQkq has no rook-file identity in a general Chess960 position.
			// Require either no rights or the already-supported Shredder letters.
			if seenCastle&castleRightBit('K') != 0 || seenCastle&castleRightBit('Q') != 0 || seenCastle&castleRightBit('k') != 0 || seenCastle&castleRightBit('q') != 0 {
				return p, fmt.Errorf("ambiguous KQkq castling with Chess960 marker %q", fields[2])
			}
			p.Variant = string(VariantChess960)
		} else {
			if len(c) < 3 || c[0] != '+' {
				return p, fmt.Errorf("invalid three-check counters %q", c)
			}
			parts := strings.Split(c[1:], "+")
			if len(parts) != 2 {
				return p, fmt.Errorf("invalid three-check counters %q", c)
			}
			w, err1 := strconv.Atoi(parts[0])
			b, err2 := strconv.Atoi(parts[1])
			if err1 != nil || err2 != nil || w < 0 || b < 0 || w > ThreeCheckLimit || b > ThreeCheckLimit {
				return p, fmt.Errorf("invalid three-check counters %q", c)
			}
			if len(whiteRooks) > 0 || len(blackRooks) > 0 {
				return p, fmt.Errorf("mixed chess960 and three-check FEN encodings")
			}
			p.WhiteChecks, p.BlackChecks = w, b
			p.Variant = string(VariantThreeCheck)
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
	// Castling rights and the en passant target must be consistent with the
	// board (same checks ValidateFEN applies; MINIPRO-2).
	if err := validateCastlingRights(&p); err != nil {
		return p, err
	}
	if err := validateEnPassant(&p); err != nil {
		return p, err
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
	// The side that just moved cannot legally be left in check. Atomic keeps
	// this rule (connected kings suppress it inside isKingAttacked); Antichess
	// has no check concept at all.
	if !p.IsAntichess() {
		if isKingAttacked(&p, p.STM.Opponent()) {
			return p, fmt.Errorf("side not to move is in check")
		}
	}
	p.Hash = computeHash(&p)
	return p, nil
}

// validatePieceStructure enforces the FEN constraints shared by FromFEN and
// ValidateFEN. Atomic permits at most one king per side; Antichess permits any
// number (including zero). Ordinary variants require exactly one per side.
func validatePieceStructure(p *Position, atomic, antichess bool) error {
	var kings, pieces, pawns [2]int
	for sq := Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		pc := p.Board[sq]
		if pc == Empty {
			continue
		}
		ci := colorIndex(pieceColor(pc))
		pieces[ci]++
		switch pieceType(pc) {
		case King:
			kings[ci]++
		case Pawn:
			pawns[ci]++
			if rankOf(sq) == 0 || rankOf(sq) == 7 {
				return fmt.Errorf("pawn on first or last rank")
			}
		}
	}
	if pieces[0] > 16 || pieces[1] > 16 {
		return fmt.Errorf("a side cannot have more than 16 pieces")
	}
	if pawns[0] > 8 || pawns[1] > 8 {
		return fmt.Errorf("a side cannot have more than 8 pawns")
	}
	switch {
	case atomic:
		if kings[0] > 1 || kings[1] > 1 {
			return fmt.Errorf("each side must have at most one king in Atomic")
		}
	case antichess:
		// Zero, one, or several kings are legal: kings are ordinary pieces.
	default:
		if kings[0] != 1 || kings[1] != 1 {
			return fmt.Errorf("each side must have exactly one king")
		}
	}
	return nil
}

// castleRightBit assigns each castling-field character a unique bit for
// duplicate tracking in FromFEN (MINIPRO-9). Unknown characters return 0 and
// fall through to the invalid-field error in the caller.
func castleRightBit(ch rune) uint32 {
	switch {
	case ch == 'K':
		return 1 << 0
	case ch == 'Q':
		return 1 << 1
	case ch == 'k':
		return 1 << 2
	case ch == 'q':
		return 1 << 3
	case ch >= 'A' && ch <= 'H':
		return 1 << (4 + uint(ch-'A'))
	case ch >= 'a' && ch <= 'h':
		return 1 << (12 + uint(ch-'a'))
	case ch == '-':
		return 1 << 20
	default:
		return 0
	}
}

func fenPiece(ch rune) (Piece, bool) {
	// Allocation-free equivalent of the old strings.ToLower(string(ch))
	// switch (MINIPRO-9): FEN parsing runs per request/search node setup.
	var base Piece
	switch ch {
	case 'p', 'P':
		base = Pawn
	case 'n', 'N':
		base = Knight
	case 'b', 'B':
		base = Bishop
	case 'r', 'R':
		base = Rook
	case 'q', 'Q':
		base = Queen
	case 'k', 'K':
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
