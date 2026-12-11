package chess

// Color identifies a side. White=1, Black=-1 so that Opponent() is a negation.
type Color int8

const (
	White Color = 1
	Black Color = -1
)

func (c Color) Opponent() Color { return -c }

// colorIndex maps White->0, Black->1 for array indexing.
func colorIndex(c Color) int { return (1 - int(c)) / 2 }

// Piece encodes type and color in one byte. 0 is empty; the sign is the color.
type Piece int8

const (
	Empty Piece = 0

	Pawn   Piece = 1
	Knight Piece = 2
	Bishop Piece = 3
	Rook   Piece = 4
	Queen  Piece = 5
	King   Piece = 6

	WP = Pawn
	WN = Knight
	WB = Bishop
	WR = Rook
	WQ = Queen
	WK = King

	BP = -Pawn
	BN = -Knight
	BB = -Bishop
	BR = -Rook
	BQ = -Queen
	BK = -King
)

func pieceType(p Piece) Piece {
	if p < 0 {
		return -p
	}
	return p
}

func pieceColor(p Piece) Color {
	if p > 0 {
		return White
	}
	return Black
}

func makePiece(t Piece, c Color) Piece {
	if c == White {
		return t
	}
	return -t
}

// Square is a 0x88 board index: rank*16 + file, a1=0, h8=119.
type Square int

const NoSquare Square = -1

func (s Square) valid() bool { return s >= 0 && s&0x88 == 0 }

// Valid reports whether the square is on the board.
func (s Square) Valid() bool { return s.valid() }

func rankOf(s Square) int { return int(s) >> 4 }
func fileOf(s Square) int { return int(s) & 7 }

func squareAt(file, rank int) Square { return Square(rank*16 + file) }

// squareNames caches the algebraic name of every valid square so hot paths
// (SAN, UCI, FEN, game-state JSON) return an existing string instead of
// allocating two new ones per call (MINIPRO-9).
var squareNames = func() [128]string {
	var t [128]string
	for sq := Square(0); sq < 128; sq++ {
		if sq.valid() {
			t[sq] = string([]byte{byte('a' + fileOf(sq)), byte('1' + rankOf(sq))})
		}
	}
	return t
}()

func squareName(s Square) string {
	if s >= 0 && s < 128 && s.valid() {
		return squareNames[s]
	}
	return string(rune('a'+fileOf(s))) + string(rune('1'+rankOf(s)))
}

func parseSquare(name string) Square {
	if len(name) != 2 || name[0] < 'a' || name[0] > 'h' || name[1] < '1' || name[1] > '8' {
		return NoSquare
	}
	return squareAt(int(name[0]-'a'), int(name[1]-'1'))
}

// SquareName and ParseSquare are the exported forms used by the HTTP layer.
func SquareName(s Square) string     { return squareName(s) }
func ParseSquare(name string) Square { return parseSquare(name) }

// MoveFlag describes special move properties as a bitmask.
type MoveFlag uint16

const (
	FlagNone       MoveFlag = 0
	FlagCapture    MoveFlag = 1 << 0
	FlagEnPassant  MoveFlag = 1 << 1
	FlagCastleK    MoveFlag = 1 << 2
	FlagCastleQ    MoveFlag = 1 << 3
	FlagDoublePush MoveFlag = 1 << 4
	FlagPromotion  MoveFlag = 1 << 5
	FlagDrop       MoveFlag = 1 << 6
)

func (f MoveFlag) Has(flag MoveFlag) bool { return f&flag != 0 }

// Move is a complete description of a move on the 0x88 board.
type Move struct {
	From  Square
	To    Square
	Promo Piece
	Flags MoveFlag
}

func (m Move) isZero() bool { return m.From == m.To && m.From == 0 }

func (m Move) name() string {
	if m.Flags.Has(FlagDrop) {
		return pieceLetter(m.Promo) + "@" + squareName(m.To)
	}
	return squareName(m.From) + squareName(m.To)
}

// IsDrop reports whether the move places a pocket piece on an empty square.
func (m Move) IsDrop() bool { return m.Flags.Has(FlagDrop) }

// DropMove constructs a Crazyhouse pocket drop.
func DropMove(piece Piece, to Square) Move {
	return Move{From: NoSquare, To: to, Promo: pieceType(piece), Flags: FlagDrop}
}

// PieceType returns the colourless piece kind (Empty for an empty value).
func PieceType(p Piece) Piece { return pieceType(p) }

// PieceLetter returns the SAN/UCI letter for a piece type ("P" for pawns).
func PieceLetter(p Piece) string {
	if pieceType(p) == Pawn {
		return "P"
	}
	return pieceLetter(pieceType(p))
}

// PieceFromLetter converts a SAN/UCI piece letter to a piece type. Pawns are
// represented by Pawn; an unknown letter returns Empty.
func PieceFromLetter(s string) Piece {
	if s == "" {
		return Empty
	}
	switch s[0] {
	case 'P', 'p':
		return Pawn
	case 'N', 'n':
		return Knight
	case 'B', 'b':
		return Bishop
	case 'R', 'r':
		return Rook
	case 'Q', 'q':
		return Queen
	case 'K', 'k':
		return King
	}
	return Empty
}

// Castling-rights bits.
const (
	CastleWK uint8 = 1 << iota
	CastleWQ
	CastleBK
	CastleBQ
)

// explodedCell records one square cleared by an atomic explosion.
type explodedCell struct {
	sq    Square
	piece Piece
}

// Undo captures everything MakeMove mutates so UnmakeMove can restore it.
type Undo struct {
	Captured        Piece
	PrevEP          Square
	PrevCastling    uint8
	PrevHalfmove    int
	PrevHash        uint64
	PrevWhiteChecks int
	PrevBlackChecks int
	PrevPockets     [2][6]int8
	PrevKingSq      [2]Square
	PromotedFrom    bool
	PromotedTo      bool
	exploded        []explodedCell
	kingExploded    Color
}

// The eight 0x88 offsets for knight and king moves.
var knightOffsets = [8]Square{33, 31, 18, 14, -14, -18, -31, -33}
var kingOffsets = [8]Square{17, 16, 15, 1, -1, -15, -16, -17}

var rookDirs = [4]Square{16, -16, 1, -1}
var bishopDirs = [4]Square{17, 15, -15, -17}
var queenDirs = [8]Square{16, -16, 1, -1, 17, 15, -15, -17}
var pawnCaptureOffsets = [2]Square{-1, 1}

func pieceValue(t Piece) int {
	switch t {
	case Pawn:
		return 100
	case Knight:
		return 320
	case Bishop:
		return 330
	case Rook:
		return 500
	case Queen:
		return 900
	default:
		return 20000
	}
}

func pieceLetter(t Piece) string {
	switch t {
	case Pawn:
		return ""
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
	}
	return ""
}
