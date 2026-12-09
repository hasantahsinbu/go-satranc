// Package custom implements a self-contained, pure-Go geometry engine for
// user-declared board variants. It deliberately shares no board type, square
// numbering or move representation with the legacy 0x88 engine: a square is
// rank*width+file, and every loop is bounded by the declared width and height.
package custom

import (
	"fmt"
	"strconv"
	"strings"
)

// Color is White=1, Black=-1. This lets Opponent() be a negation without any
// dependency on the legacy chess package.
type Color int8

const (
	White Color = 1
	Black Color = -1
)

// Opponent returns the other colour.
func (c Color) Opponent() Color { return -c }

// Index maps White to 0 and Black to 1 for fixed-size arrays.
func (c Color) Index() int {
	if c == Black {
		return 1
	}
	return 0
}

// Kind is a colourless piece kind. Standard kinds 1..6 match common chess
// letters; fairy kinds are appended so a saved board never depends on the
// legacy engine's numeric values.
type Kind int8

const (
	Empty Kind = iota
	Pawn
	Knight
	Bishop
	Rook
	Queen
	King
	Archbishop // A = bishop + knight
	Chancellor // C = rook + knight
	Amazon     // M = queen + knight
	Nightrider // H = repeating (1,2) leaper
)

// MaxKind is the highest valid Kind.
const MaxKind = Nightrider

// Piece is a signed kind: positive White, negative Black, zero empty.
type Piece int8

// MakePiece combines a colour and a kind.
func MakePiece(c Color, k Kind) Piece {
	if k == Empty {
		return 0
	}
	if c == Black {
		return Piece(-k)
	}
	return Piece(k)
}

// Type returns the colourless kind.
func (p Piece) Type() Kind {
	if p < 0 {
		return Kind(-p)
	}
	return Kind(p)
}

// Color returns the piece colour. Empty is reported as Black; callers must
// test Type()==Empty first.
func (p Piece) Color() Color {
	if p > 0 {
		return White
	}
	return Black
}

// IsEmpty reports whether the piece slot is empty.
func (p Piece) IsEmpty() bool { return p == 0 }

// Square is rank*Width+file. NoSquare marks "none" (en passant, drops).
type Square int

// NoSquare is the sentinel for an absent square.
const NoSquare Square = -1

// Valid reports whether sq is inside a board of the supplied dimensions.
func (sq Square) Valid(width, height int) bool {
	if sq < 0 || width < 1 || height < 1 {
		return false
	}
	n := int(sq)
	return n < width*height
}

// File returns the zero-based file of sq for the given width.
func (sq Square) File(width int) int {
	if width <= 0 {
		return -1
	}
	return int(sq) % width
}

// Rank returns the zero-based rank of sq for the given width.
func (sq Square) Rank(width int) int {
	if width <= 0 {
		return -1
	}
	return int(sq) / width
}

// Board is a fixed-capacity board (10x10 is the largest permitted shape).
// Only the first Width*Height squares are meaningful.
type Board struct {
	Width   int
	Height  int
	Squares [100]Piece
}

// Area returns width*height.
func (b *Board) Area() int { return b.Width * b.Height }

// InBounds reports whether file/rank are on the board.
func (b *Board) InBounds(file, rank int) bool {
	return file >= 0 && file < b.Width && rank >= 0 && rank < b.Height
}

// Sq converts file/rank to a square index.
func (b *Board) Sq(file, rank int) Square { return Square(rank*b.Width + file) }

// PieceAt returns the piece at file/rank (empty when out of bounds).
func (b *Board) PieceAt(file, rank int) Piece {
	if !b.InBounds(file, rank) {
		return 0
	}
	return b.Squares[b.Sq(file, rank)]
}

// EmptyBoard returns a board with all playable squares empty.
func EmptyBoard(width, height int) Board {
	var b Board
	b.Width, b.Height = width, height
	return b
}

// SquareName renders a square in algebraic form (a1, j10, ...). It never
// consults global 8x8 assumptions.
func SquareName(sq Square, width int) string {
	if width <= 0 || sq < 0 {
		return "?"
	}
	file := int(sq) % width
	rank := int(sq) / width
	if file < 0 || file > 25 || rank < 0 {
		return "?"
	}
	return string(rune('a'+file)) + strconv.Itoa(rank+1)
}

// ParseSquare parses a lower-case algebraic square and rejects squares outside
// the declared dimensions.
func ParseSquare(name string, width, height int) (Square, bool) {
	if len(name) < 2 || len(name) > 3 || width < 1 || height < 1 {
		return NoSquare, false
	}
	file := int(name[0] - 'a')
	if file < 0 || file >= width {
		return NoSquare, false
	}
	rank, err := strconv.Atoi(name[1:])
	if err != nil || rank < 1 || rank > height {
		return NoSquare, false
	}
	return Square((rank-1)*width + file), true
}

// MoveFlag marks special move semantics.
type MoveFlag uint8

const (
	FlagNone MoveFlag = 0
	// FlagCapture is set for ordinary captures and en passant.
	FlagCapture MoveFlag = 1 << 0
	// FlagEnPassant marks a diagonal pawn capture onto an empty square.
	FlagEnPassant MoveFlag = 1 << 1
	// FlagCastleK and FlagCastleQ mark castling moves.
	FlagCastleK MoveFlag = 1 << 2
	FlagCastleQ MoveFlag = 1 << 3
	// FlagDoublePush marks a two-square pawn advance.
	FlagDoublePush MoveFlag = 1 << 4
	// FlagPromotion marks a pawn reaching the far rank.
	FlagPromotion MoveFlag = 1 << 5
)

// Has reports whether every bit in f is present.
func (f MoveFlag) Has(other MoveFlag) bool { return f&other != 0 }

// Move is a complete custom-board move. From is NoSquare for future drop
// support; v1 generates no drops.
type Move struct {
	From  Square
	To    Square
	Promo Kind
	Flags MoveFlag
}

// IsZero reports whether the move is the zero value.
func (m Move) IsZero() bool { return m.From == 0 && m.To == 0 && m.Promo == 0 && m.Flags == 0 }

// IsDrop reports whether the move is a drop.
func (m Move) IsDrop() bool { return m.From == NoSquare }

// IsCapture reports a capture, including en passant.
func (m Move) IsCapture() bool {
	return m.Flags.Has(FlagCapture) || m.Flags.Has(FlagEnPassant)
}

// Offset is a bounded leaper offset.
type Offset struct {
	DF int `json:"df"`
	DR int `json:"dr"`
}

// Movement describes how a non-pawn piece moves. Pawns always keep their
// standard push/capture geometry; kings additionally receive castling when the
// spec enables it.
type Movement struct {
	Leapers    []Offset `json:"leapers"`
	Riders     []string `json:"riders"` // ortho, diag, all
	Nightrider bool     `json:"nightrider"`
}

// PieceDef is one declared piece. Standard pieces are implicit and cannot be
// overridden; fairy codes A/C/M/H may supply a bounded movement descriptor.
type PieceDef struct {
	Code     string   `json:"code"`
	Name     string   `json:"name"`
	Value    int      `json:"value"`
	Movement Movement `json:"movement"`
}

// Rules is the immutable runtime form of a validated variant specification.
type Rules struct {
	Width, Height  int
	Pieces         map[string]PieceDef // keyed by upper-case one-letter code
	StartFEN       string
	WinConditions  []string
	DrawConditions []string
	// WinSpecs/DrawSpecs retain the validated parameters (target squares,
	// check count, move limit). Names alone would silently turn a custom rule
	// into the standard default.
	WinSpecs       []WinCondition
	DrawSpecs      []DrawCond
	Castling       bool
	Promotion      []Kind
	PromotionRanks []int // zero-based destination ranks; empty means the far rank
	Drop           bool
}

// HasWin reports whether a win condition is declared.
func (r *Rules) HasWin(name string) bool { return hasString(r.WinConditions, name) }

// HasDraw reports whether a draw condition is declared.
func (r *Rules) HasDraw(name string) bool { return hasString(r.DrawConditions, name) }

func hasString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// CodeForKind returns the canonical one-letter code for a kind. Pawns use the
// FEN letter P; empty returns "".
func CodeForKind(k Kind) string {
	switch k {
	case Pawn:
		return "P"
	case Knight:
		return "N"
	case Bishop:
		return "B"
	case Rook:
		return "R"
	case Queen:
		return "Q"
	case King:
		return "K"
	case Archbishop:
		return "A"
	case Chancellor:
		return "C"
	case Amazon:
		return "M"
	case Nightrider:
		return "H"
	}
	return ""
}

// KindForCode maps a letter to a kind. Only upper-case codes are accepted.
func KindForCode(code string) (Kind, bool) {
	if len(code) != 1 {
		return Empty, false
	}
	switch code[0] {
	case 'P':
		return Pawn, true
	case 'N':
		return Knight, true
	case 'B':
		return Bishop, true
	case 'R':
		return Rook, true
	case 'Q':
		return Queen, true
	case 'K':
		return King, true
	case 'A':
		return Archbishop, true
	case 'C':
		return Chancellor, true
	case 'M':
		return Amazon, true
	case 'H':
		return Nightrider, true
	}
	return Empty, false
}

// IsStandardCode reports whether code names a standard piece that a variant
// may not redefine.
func IsStandardCode(code string) bool {
	switch code {
	case "K", "Q", "R", "B", "N", "P":
		return true
	}
	return false
}

// IsFairyCode reports whether code is one of the four v1 fairy codes.
func IsFairyCode(code string) bool {
	switch code {
	case "A", "C", "M", "H":
		return true
	}
	return false
}

func knightLeapers() []Offset {
	return []Offset{{1, 2}, {2, 1}, {2, -1}, {1, -2}, {-1, -2}, {-2, -1}, {-2, 1}, {-1, 2}}
}

func kingLeapers() []Offset {
	out := make([]Offset, 0, 8)
	for dr := -1; dr <= 1; dr++ {
		for df := -1; df <= 1; df++ {
			if df == 0 && dr == 0 {
				continue
			}
			out = append(out, Offset{df, dr})
		}
	}
	return out
}

// CanonicalPiece returns the built-in definition for a kind. Standard pieces
// are fixed; fairy defaults are the documented v1 definitions.
func CanonicalPiece(k Kind) PieceDef {
	def := PieceDef{Code: CodeForKind(k), Movement: Movement{Leapers: []Offset{}, Riders: []string{}}}
	switch k {
	case Pawn:
		def.Name, def.Value = "Piper", 100
	case Knight:
		def.Name, def.Value = "At", 320
		def.Movement.Leapers = knightLeapers()
	case Bishop:
		def.Name, def.Value = "Fil", 330
		def.Movement.Riders = []string{"diag"}
	case Rook:
		def.Name, def.Value = "Kale", 500
		def.Movement.Riders = []string{"ortho"}
	case Queen:
		def.Name, def.Value = "Vezir", 900
		def.Movement.Riders = []string{"all"}
	case King:
		def.Name, def.Value = "Şah", 20000
		def.Movement.Leapers = kingLeapers()
	case Archbishop:
		def.Name, def.Value = "Başpiskopos", 760
		def.Movement.Leapers = knightLeapers()
		def.Movement.Riders = []string{"diag"}
	case Chancellor:
		def.Name, def.Value = "Şansölye", 860
		def.Movement.Leapers = knightLeapers()
		def.Movement.Riders = []string{"ortho"}
	case Amazon:
		def.Name, def.Value = "Amazon", 1300
		def.Movement.Leapers = knightLeapers()
		def.Movement.Riders = []string{"all"}
	case Nightrider:
		def.Name, def.Value = "Gece Binicisi", 520
		def.Movement.Nightrider = true
	}
	return def
}

// PieceDefFor resolves the runtime movement for a kind. Rules may redefine a
// fairy piece but never a standard piece.
func (r *Rules) PieceDefFor(k Kind) PieceDef {
	code := CodeForKind(k)
	if code == "" {
		return PieceDef{}
	}
	if r != nil && !IsStandardCode(code) {
		if def, ok := r.Pieces[code]; ok {
			return def
		}
	}
	return CanonicalPiece(k)
}

// PieceValue returns the declared or canonical material value.
func (r *Rules) PieceValue(k Kind) int {
	if k == Empty {
		return 0
	}
	def := r.PieceDefFor(k)
	if def.Value > 0 {
		return def.Value
	}
	return CanonicalPiece(k).Value
}

// PromotionKinds returns the declared promotion targets, defaulting to the
// orthodox four when the rules are nil or the list is empty.
func (r *Rules) PromotionKinds() []Kind {
	if r == nil || len(r.Promotion) == 0 {
		return []Kind{Queen, Rook, Bishop, Knight}
	}
	return r.Promotion
}

// Position is a complete custom-board state.
type Position struct {
	Board       Board
	STM         Color
	Castling    uint8
	EP          Square
	Halfmove    int
	Fullmove    int
	WhiteChecks int
	BlackChecks int
	KingSq      [2]Square
	Hash        uint64
}

// Castling-right bits.
const (
	CastleWK uint8 = 1 << iota
	CastleWQ
	CastleBK
	CastleBQ
)

// NewPosition returns an empty position with sentinels initialised.
func NewPosition(width, height int) Position {
	p := Position{Board: EmptyBoard(width, height), STM: White, EP: NoSquare, Fullmove: 1}
	p.KingSq[0], p.KingSq[1] = NoSquare, NoSquare
	p.Hash = computeHash(&p)
	return p
}

// Clone returns a deep copy. The fixed board array means a value copy is deep.
func (p *Position) Clone() Position {
	c := *p
	return c
}

// FEN renders the position in strict six-field Forsyth-Edwards notation.
func (p *Position) FEN() string {
	var b strings.Builder
	w, h := p.Board.Width, p.Board.Height
	for rank := h - 1; rank >= 0; rank-- {
		empty := 0
		for file := 0; file < w; file++ {
			pc := p.Board.Squares[p.Board.Sq(file, rank)]
			if pc == 0 {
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
	if p.EP == NoSquare {
		b.WriteByte('-')
	} else {
		b.WriteString(SquareName(p.EP, w))
	}
	b.WriteByte(' ')
	b.WriteString(strconv.Itoa(p.Halfmove))
	b.WriteByte(' ')
	b.WriteString(strconv.Itoa(p.Fullmove))
	return b.String()
}

// pieceFEN renders one signed piece as a FEN letter.
func pieceFEN(p Piece) string {
	letter := CodeForKind(p.Type())
	if letter == "" {
		return ""
	}
	letter = strings.ToLower(letter)
	if p > 0 {
		return strings.ToUpper(letter)
	}
	return letter
}

// fenPiece parses one FEN letter into a signed piece.
func fenPiece(ch byte) (Piece, bool) {
	upper := ch
	if upper >= 'a' && upper <= 'z' {
		upper -= 'a' - 'A'
	}
	k, ok := KindForCode(string(upper))
	if !ok || k == Empty {
		return 0, false
	}
	if ch >= 'A' && ch <= 'Z' {
		return MakePiece(White, k), true
	}
	return MakePiece(Black, k), true
}

// FromFEN parses a strict six-field FEN for the declared board. Rows must sum
// to width, exactly one king per side is required, and the side not to move may
// not be left in check.
func FromFEN(fen string, width, height int) (Position, error) {
	var p Position
	if width < 1 || height < 1 || width > 10 || height > 10 || width*height > 100 {
		return p, fmt.Errorf("invalid board dimensions %dx%d", width, height)
	}
	fields := strings.Fields(fen)
	if len(fields) != 6 {
		return p, fmt.Errorf("FEN must have exactly 6 fields, got %d", len(fields))
	}
	p = NewPosition(width, height)
	rows := strings.Split(fields[0], "/")
	if len(rows) != height {
		return p, fmt.Errorf("FEN has %d rows, want %d", len(rows), height)
	}
	for row, text := range rows {
		rank := height - 1 - row
		file := 0
		for i := 0; i < len(text); {
			ch := text[i]
			if ch >= '0' && ch <= '9' {
				j := i
				for j < len(text) && text[j] >= '0' && text[j] <= '9' {
					j++
				}
				count, err := strconv.Atoi(text[i:j])
				if err != nil || text[i] == '0' || count < 1 || count > width {
					return p, fmt.Errorf("invalid empty count %q in row %d", text[i:j], row+1)
				}
				file += count
				if file > width {
					return p, fmt.Errorf("row %d exceeds width %d", row+1, width)
				}
				i = j
				continue
			}
			pc, ok := fenPiece(ch)
			if !ok {
				return p, fmt.Errorf("invalid FEN piece %q", string(ch))
			}
			if file >= width {
				return p, fmt.Errorf("row %d exceeds width %d", row+1, width)
			}
			p.Board.Squares[p.Board.Sq(file, rank)] = pc
			file++
			i++
		}
		if file != width {
			return p, fmt.Errorf("row %d sums to %d, want %d", row+1, file, width)
		}
	}
	switch fields[1] {
	case "w":
		p.STM = White
	case "b":
		p.STM = Black
	default:
		return p, fmt.Errorf("invalid side to move %q", fields[1])
	}
	seen := map[byte]bool{}
	if fields[2] != "-" {
		for i := 0; i < len(fields[2]); i++ {
			c := fields[2][i]
			if seen[c] {
				return p, fmt.Errorf("duplicate castling right %q", string(c))
			}
			seen[c] = true
			switch c {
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
	}
	if fields[3] == "-" {
		p.EP = NoSquare
	} else {
		sq, ok := ParseSquare(fields[3], width, height)
		if !ok {
			return p, fmt.Errorf("invalid en passant square %q", fields[3])
		}
		p.EP = sq
	}
	half, err := strconv.Atoi(fields[4])
	if err != nil || half < 0 || strconv.Itoa(half) != fields[4] {
		return p, fmt.Errorf("invalid halfmove clock %q", fields[4])
	}
	full, err := strconv.Atoi(fields[5])
	if err != nil || full < 1 || strconv.Itoa(full) != fields[5] {
		return p, fmt.Errorf("invalid fullmove number %q", fields[5])
	}
	p.Halfmove, p.Fullmove = half, full
	p.refreshKingSquares()
	if err := validatePositionStructure(&p); err != nil {
		return p, err
	}
	// The side that just moved may not be left in check. Canonical king and
	// knight geometry is enough: fairy movements cannot attack a king unless
	// the spec declares them, and that check is repeated after spec binding.
	sideNotToMove := p.STM.Opponent()
	if IsAttacked(&p, p.KingSq[sideNotToMove.Index()], sideNotToMove.Opponent(), nil) {
		return p, fmt.Errorf("side not to move is in check")
	}
	p.Hash = computeHash(&p)
	return p, nil
}

func validatePositionStructure(p *Position) error {
	var kings [2]int
	area := p.Board.Width * p.Board.Height
	for i := 0; i < area; i++ {
		pc := p.Board.Squares[i]
		if pc == 0 {
			continue
		}
		k := pc.Type()
		if k == King {
			kings[pc.Color().Index()]++
		}
		if k == Pawn {
			rank := i / p.Board.Width
			if rank == 0 || rank == p.Board.Height-1 {
				return fmt.Errorf("pawn on first or last rank")
			}
		}
	}
	if kings[0] != 1 || kings[1] != 1 {
		return fmt.Errorf("each side must have exactly one king")
	}
	return nil
}

func (p *Position) refreshKingSquares() {
	p.KingSq[0], p.KingSq[1] = NoSquare, NoSquare
	area := p.Board.Width * p.Board.Height
	for i := 0; i < area; i++ {
		pc := p.Board.Squares[i]
		if pc == 0 || pc.Type() != King {
			continue
		}
		p.KingSq[pc.Color().Index()] = Square(i)
	}
}

// ComputeHash returns the stable position hash.
func (p *Position) ComputeHash() uint64 { return computeHash(p) }

// computeHash is a 64-bit FNV-1a over geometry, pieces, side, rights, en
// passant and three-check counters. Move counters are intentionally excluded so
// repetition detection sees the same position.
func computeHash(p *Position) uint64 {
	const offset64 = 1469598103934665603
	const prime64 = 1099511628211
	var h uint64 = offset64
	mix := func(v byte) {
		h ^= uint64(v)
		h *= prime64
	}
	mix(byte(p.Board.Width))
	mix(byte(p.Board.Height))
	area := p.Board.Width * p.Board.Height
	for i := 0; i < area; i++ {
		pc := p.Board.Squares[i]
		if pc < 0 {
			mix(0x80)
			mix(byte(-pc))
		} else {
			mix(0)
			mix(byte(pc))
		}
	}
	if p.STM == Black {
		mix(1)
	} else {
		mix(2)
	}
	mix(p.Castling)
	if p.EP == NoSquare {
		mix(0xff)
	} else {
		mix(byte(p.EP & 0xff))
	}
	mix(byte(p.WhiteChecks & 0xff))
	mix(byte(p.BlackChecks & 0xff))
	return h
}
