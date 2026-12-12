package chess

import "strings"

// Variant identifies the ruleset of a position or game.
type Variant string

const (
	VariantStandard   Variant = "standard"
	VariantChess960   Variant = "chess960"
	VariantThreeCheck Variant = "threecheck"
	VariantKOTH       Variant = "koth"
	VariantAtomic     Variant = "atomic"
	VariantCrazyhouse Variant = "crazyhouse"
	VariantAntichess  Variant = "antichess"
)

const (
	ThreeCheckLimit = 3
)

// KOTHCenterSquares are the four central squares a king may occupy to win.
var KOTHCenterSquares = [4]Square{
	squareAt(3, 3), squareAt(4, 3), squareAt(3, 4), squareAt(4, 4),
}

// canonicalVariant maps every accepted spelling (including UCI and UI
// aliases) to the canonical variant name.
func canonicalVariant(v string) (Variant, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "standard", "normal", "classic", "orthodox":
		return VariantStandard, true
	case "chess960", "fischerandom", "fischer-random", "fischer random":
		return VariantChess960, true
	case "threecheck", "three-check", "three_check", "3check", "3-check":
		return VariantThreeCheck, true
	case "koth", "kingofthehill", "king-of-the-hill", "king_of_the_hill", "king of the hill":
		return VariantKOTH, true
	case "atomic":
		return VariantAtomic, true
	case "crazyhouse", "crazy-house", "crazy_house":
		return VariantCrazyhouse, true
	case "antichess", "anti-chess", "anti_chess", "anti", "giveaway", "give-away",
		"give_away", "loser", "losing", "suicide":
		return VariantAntichess, true
	}
	return VariantStandard, false
}

// isAntichessAlias keeps the PGN/UCI compatibility spelling check local.
func isAntichessAlias(v string) bool {
	c, ok := canonicalVariant(v)
	return ok && c == VariantAntichess
}

// IsVariantValid reports whether v is a supported canonical or alias name.
func IsVariantValid(v string) bool {
	_, ok := canonicalVariant(v)
	return ok
}

// NormalizeVariant returns the canonical variant string, treating empty and
// unknown values as standard for backward compatibility. Callers that must
// reject unknown variants should check IsVariantValid first.
func NormalizeVariant(v string) string {
	if c, ok := canonicalVariant(v); ok {
		return string(c)
	}
	return string(VariantStandard)
}

// NewThreeCheckGame returns a standard starting position with Three-Check
// rules and both check counters at zero.
func NewThreeCheckGame() Position {
	p := NewGame()
	p.Variant = string(VariantThreeCheck)
	p.WhiteChecks, p.BlackChecks = 0, 0
	p.Hash = computeHash(&p)
	return p
}

// Chess960BackRank returns the eight back-rank pieces for Fischer Random
// SP-ID n (0..959) in files a..h. Bishops land on opposite colours, the king
// sits between the two rooks, and knights/queen fill the remaining files.
func Chess960BackRank(n int) [8]Piece {
	var back [8]Piece
	if n < 0 {
		n = 0
	}
	if n > 959 {
		n = 959
	}
	n = n % 960
	avail := []int{0, 1, 2, 3, 4, 5, 6, 7}
	place := func(pool []int) int {
		idx := n % len(pool)
		v := pool[idx]
		n /= len(pool)
		for i, a := range avail {
			if a == v {
				avail = append(avail[:i], avail[i+1:]...)
				break
			}
		}
		return v
	}
	dark := []int{1, 3, 5, 7}
	light := []int{0, 2, 4, 6}
	back[place(dark)] = WB
	back[place(light)] = WB
	back[place(append([]int(nil), avail...))] = WQ
	knightPair := n % 10
	n /= 10
	pairs := [][2]int{{0, 1}, {0, 2}, {0, 3}, {0, 4}, {1, 2}, {1, 3}, {1, 4}, {2, 3}, {2, 4}, {3, 4}}
	pr := pairs[knightPair]
	hi, lo := pr[1], pr[0]
	back[avail[hi]] = WN
	back[avail[lo]] = WN
	avail = append(avail[:lo], avail[lo+1:]...)
	hi--
	avail = append(avail[:hi], avail[hi+1:]...)
	// Remaining squares (in file order) hold rook, king, rook.
	back[avail[0]] = WR
	back[avail[1]] = WK
	back[avail[2]] = WR
	return back
}

// Chess960StartPosition builds the standard starting position for SP-ID n.
func Chess960StartPosition(n int) Position {
	p := NewGame()
	back := Chess960BackRank(n)
	for f, pc := range back {
		p.Board[squareAt(f, 0)] = pc
		bpc := pc
		if pc > 0 {
			bpc = -pc
		}
		p.Board[squareAt(f, 7)] = bpc
	}
	p.STM = White
	p.Castling = CastleWK | CastleWQ | CastleBK | CastleBQ
	p.EP = NoSquare
	p.Halfmove = 0
	p.Fullmove = 1
	p.KingSq[colorIndex(White)] = NoSquare
	p.KingSq[colorIndex(Black)] = NoSquare
	for sq := Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		switch p.Board[sq] {
		case WK:
			p.KingSq[colorIndex(White)] = sq
		case BK:
			p.KingSq[colorIndex(Black)] = sq
		}
	}
	p.Variant = string(VariantChess960)
	p.RookFrom = [2][2]Square{}
	for _, c := range []Color{White, Black} {
		rank := 0
		if c == Black {
			rank = 7
		}
		rooks := []Square{}
		for f := 0; f < 8; f++ {
			pc := p.Board[squareAt(f, rank)]
			if pieceType(pc) == Rook && pieceColor(pc) == c {
				rooks = append(rooks, squareAt(f, rank))
			}
		}
		if len(rooks) == 2 {
			// rooks are collected in file order: lower file = queenside.
			p.RookFrom[colorIndex(c)][1] = rooks[0]
			p.RookFrom[colorIndex(c)][0] = rooks[1]
		}
	}
	p.Hash = computeHash(&p)
	return p
}

// SPIDFromBackRank computes the SP-ID for a given back rank, or -1 if the
// arrangement is not a valid Chess960 position.
func SPIDFromBackRank(back [8]Piece) int {
	for id := 0; id < 960; id++ {
		candidate := Chess960BackRank(id)
		same := true
		for i := 0; i < 8; i++ {
			if candidate[i] != back[i] {
				same = false
				break
			}
		}
		if same {
			return id
		}
	}
	return -1
}

// VariantWinner reports an immediate variant-specific winner, if any.
func VariantWinner(p *Position) Color {
	if w := AtomicWinner(p); w != 0 {
		return w
	}
	if p.IsKOTH() {
		return p.KOTHWinner()
	}
	if w := ThreeCheckResult(p); w != 0 {
		return w
	}
	if p.IsAntichess() {
		return p.AntichessWinner()
	}
	return 0
}

// NewAntichessGame returns the standard board with Antichess rules. There are
// no castling rights: kings are ordinary capturable pieces.
func NewAntichessGame() Position {
	p := NewGame()
	p.Variant = string(VariantAntichess)
	p.Castling = 0
	p.RookFrom = [2][2]Square{}
	p.Hash = computeHash(&p)
	return p
}

// IsAntichess reports whether the position uses Antichess (giveaway) rules.
func (p *Position) IsAntichess() bool { return p.Variant == string(VariantAntichess) }

// IsAntichess is the package-level predicate; the method form is used by most
// callers.
func IsAntichess(p *Position) bool { return p.IsAntichess() }

// AntichessPieceCount counts all pieces of color c that remain on the board.
// Kings are counted exactly like any other piece.
func AntichessPieceCount(p *Position, c Color) int {
	n := 0
	for sq := Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		pc := p.Board[sq]
		if pc != Empty && pieceColor(pc) == c {
			n++
		}
	}
	return n
}

// AntichessWinner is the package-level form used by the HTTP/analysis layer.
func AntichessWinner(p *Position) Color { return p.AntichessWinner() }

// AntichessWinner reports the side that lost all its pieces, or 0 when both
// sides still have material (or, rarely, both are empty). It deliberately does
// not generate moves, so it is safe to call from move generation and search.
func (p *Position) AntichessWinner() Color {
	white := AntichessPieceCount(p, White)
	black := AntichessPieceCount(p, Black)
	switch {
	case white == 0 && black == 0:
		return 0
	case white == 0:
		return Black
	case black == 0:
		return White
	default:
		return 0
	}
}

// refreshKingSquares records the first remaining king of each colour, or
// NoSquare when a side has none. Antichess can contain zero or several kings;
// the tracked square is informational and never used for legality there.
func (p *Position) refreshKingSquares() {
	for _, c := range []Color{White, Black} {
		king := makePiece(King, c)
		ci := colorIndex(c)
		p.KingSq[ci] = NoSquare
		for sq := Square(0); sq < 128; sq++ {
			if sq&0x88 != 0 {
				continue
			}
			if p.Board[sq] == king {
				p.KingSq[ci] = sq
				break
			}
		}
	}
}

// castleRight returns the castling-right bit for color c and side (true=kingside).
func castleRight(c Color, kingSide bool) uint8 {
	if c == White {
		if kingSide {
			return CastleWK
		}
		return CastleWQ
	}
	if kingSide {
		return CastleBK
	}
	return CastleBQ
}

// IsStandardChess reports whether the position uses standard chess rules (Chess960/Atomic share its dead-material rule).
// IsStandardChess reports variants that use a dead-material rule. Chess960 and
// Atomic share it (bare kings cannot win); Three-Check and KOTH are live.
func (p *Position) IsStandardChess() bool {
	return p.Variant == "" || p.Variant == string(VariantStandard) || p.IsChess960() || p.IsAtomic()
}

func (p *Position) IsChess960() bool { return p.Variant == string(VariantChess960) }

// IsThreeCheck reports whether the position uses Three-Check rules.
func (p *Position) IsThreeCheck() bool { return p.Variant == string(VariantThreeCheck) }

// IsKOTH reports whether the position uses King of the Hill rules.
func (p *Position) IsKOTH() bool { return p.Variant == string(VariantKOTH) }

// IsAtomic reports whether the position uses Atomic chess rules.
func (p *Position) IsAtomic() bool { return p.Variant == string(VariantAtomic) }

// IsCrazyhouse reports whether pocket drops are legal.
func (p *Position) IsCrazyhouse() bool { return p.Variant == string(VariantCrazyhouse) }

// NewCrazyhouseGame returns the standard start position with empty pockets.
func NewCrazyhouseGame() Position {
	p := NewGame()
	p.Variant = string(VariantCrazyhouse)
	p.Hash = computeHash(&p)
	return p
}

// PocketCount reports how many pieces of type t are in c's pocket.
func (p *Position) PocketCount(c Color, t Piece) int {
	if !p.IsCrazyhouse() {
		return 0
	}
	t = pieceType(t)
	if t < Pawn || t > Queen {
		return 0
	}
	return int(p.Pockets[colorIndex(c)][t])
}

// PocketPieces returns the pocket contents as SAN letters, strongest first.
func (p *Position) PocketPieces(c Color) []string {
	out := make([]string, 0, 8)
	if !p.IsCrazyhouse() {
		return out
	}
	for _, t := range []Piece{Queen, Rook, Bishop, Knight, Pawn} {
		letter := PieceLetter(t)
		for i := 0; i < int(p.Pockets[colorIndex(c)][t]); i++ {
			out = append(out, letter)
		}
	}
	return out
}

// AddPocket adds n pieces of type t to c's pocket (used by drops/unmake and
// the AI's pocket evaluation). Invalid piece kinds are ignored.
func (p *Position) AddPocket(c Color, t Piece, n int) {
	t = pieceType(t)
	if !p.IsCrazyhouse() || t < Pawn || t > Queen || n == 0 {
		return
	}
	v := int(p.Pockets[colorIndex(c)][t]) + n
	if v < 0 {
		v = 0
	}
	p.Pockets[colorIndex(c)][t] = int8(v)
}

// NewKOTHGame returns a standard start position with King of the Hill rules.
func NewKOTHGame() Position {
	p := NewGame()
	p.Variant = string(VariantKOTH)
	p.Hash = computeHash(&p)
	return p
}

// NewAtomicGame returns a standard start position with Atomic chess rules.
func NewAtomicGame() Position {
	p := NewGame()
	p.Variant = string(VariantAtomic)
	p.Hash = computeHash(&p)
	return p
}

// KOTHWinner reports the side whose king occupies a centre square.
func (p *Position) KOTHWinner() Color {
	for _, sq := range KOTHCenterSquares {
		pc := p.Board[sq]
		if pc == WK {
			return White
		}
		if pc == BK {
			return Black
		}
	}
	return 0
}

// IsKOTHCenter reports whether sq is one of the four centre squares.
func IsKOTHCenter(sq Square) bool {
	for _, c := range KOTHCenterSquares {
		if c == sq {
			return true
		}
	}
	return false
}

// CheckCount returns the number of checks delivered by c.
func (p *Position) CheckCount(c Color) int {
	if c == White {
		return p.WhiteChecks
	}
	return p.BlackChecks
}

// ThreeCheckWinner reports the winner if a side has delivered three checks.
func (p *Position) ThreeCheckWinner() Color {
	if p.WhiteChecks >= ThreeCheckLimit {
		return White
	}
	if p.BlackChecks >= ThreeCheckLimit {
		return Black
	}
	return 0
}

// DeriveChess960Rooks fills RookFrom from the actual rook placement when a
// Chess960 position arrives without Shredder-FEN castling letters.
func (p *Position) DeriveChess960Rooks() {
	for _, c := range []Color{White, Black} {
		ci := colorIndex(c)
		rank := 0
		if c == Black {
			rank = 7
		}
		var rooks []Square
		for f := 0; f < 8; f++ {
			sq := squareAt(f, rank)
			if p.Board[sq] == makePiece(Rook, c) {
				rooks = append(rooks, sq)
			}
		}
		if len(rooks) == 2 {
			p.RookFrom[ci][1] = rooks[0]
			p.RookFrom[ci][0] = rooks[1]
		}
	}
}
