package chess

const (
	FiftyMoveClaimPlies  = 100
	SeventyFiveMovePlies = 150
)

// ClaimableFiftyMove reports whether the fifty-move rule may be claimed.
// It is deliberately not automatic; the 75-move rule is automatic.
func ClaimableFiftyMove(p *Position) bool { return p.Halfmove >= FiftyMoveClaimPlies }

const (
	ThreefoldOccurrences = 3
	FivefoldOccurrences  = 5
)

// ClaimableThreefold is true at the third occurrence of a position; it is not
// automatic under FIDE rules.
func ClaimableThreefold(occurrences int) bool { return occurrences >= ThreefoldOccurrences }

// AutomaticFivefold is the forced-draw threshold.
func AutomaticFivefold(occurrences int) bool { return occurrences >= FivefoldOccurrences }

// Result describes a finished game. Winner==0 means a draw.
type Result struct {
	Winner Color
	Reason string
	Over   bool
}

func Draw(reason string) Result         { return Result{Reason: reason, Over: true} }
func Win(c Color, reason string) Result { return Result{Winner: c, Reason: reason, Over: true} }

// InsufficientMaterial reports whether neither side can mate. Orthodox and
// Atomic positions use their respective dead-material rules. Material is
// counted per colour: a K+B against a K+N is live, for example, while two
// bishops of the same colour square on opposite sides is a dead position.
func InsufficientMaterial(p *Position) bool {
	if p.IsAntichess() {
		// Material is the win condition, not a draw condition.
		return false
	}
	if p.IsAtomic() {
		return atomicInsufficientMaterial(p)
	}
	var knights, bishops [2]int
	var bishopSquares [2][2]bool
	for sq := Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 || p.Board[sq] == Empty {
			continue
		}
		ci := colorIndex(pieceColor(p.Board[sq]))
		switch pieceType(p.Board[sq]) {
		case Pawn, Rook, Queen:
			return false
		case Knight:
			knights[ci]++
		case Bishop:
			bishops[ci]++
			bishopSquares[ci][(rankOf(sq)+fileOf(sq))%2] = true
		}
	}
	for c := 0; c < 2; c++ {
		if knights[c] > 1 || (knights[c] > 0 && bishops[c] > 0) {
			return false
		}
		// Multiple bishops are only live when they cover both square colours.
		colours := 0
		for _, present := range bishopSquares[c] {
			if present {
				colours++
			}
		}
		if colours > 1 {
			return false
		}
	}
	// K+N vs K+N and K+B vs K+N both retain mating possibilities.
	if knights[0] > 0 && knights[1] > 0 {
		return false
	}
	if (bishops[0] > 0 && knights[1] > 0) || (bishops[1] > 0 && knights[0] > 0) {
		return false
	}
	if bishops[0] > 0 && bishops[1] > 0 {
		for color := 0; color < 2; color++ {
			if bishopSquares[0][color] && bishopSquares[1][1-color] {
				return false
			}
		}
	}
	return true
}

// atomicInsufficientMaterial uses Atomic's mating possibilities rather than
// the orthodox K+R/K+NN rules. With both sides holding only bishops, at least
// one opposing pair must share a square colour for an explosion to be possible.
func atomicInsufficientMaterial(p *Position) bool {
	if !p.KingSq[colorIndex(White)].valid() || !p.KingSq[colorIndex(Black)].valid() {
		return false // a terminal explosion is not a dead-material draw
	}
	var pawns, knights, bishops, rooks, queens [2]int
	var bishopSquares [2][2]bool
	for sq := Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 || p.Board[sq] == Empty {
			continue
		}
		pc := p.Board[sq]
		ci := colorIndex(pieceColor(pc))
		switch pieceType(pc) {
		case Pawn:
			pawns[ci]++
		case Knight:
			knights[ci]++
		case Bishop:
			bishops[ci]++
			bishopSquares[ci][(rankOf(sq)+fileOf(sq))%2] = true
		case Rook:
			rooks[ci]++
		case Queen:
			queens[ci]++
		}
	}
	nonKing := [2]int{
		pawns[0] + knights[0] + bishops[0] + rooks[0] + queens[0],
		pawns[1] + knights[1] + bishops[1] + rooks[1] + queens[1],
	}
	if nonKing[0] == 0 && nonKing[1] == 0 {
		return true
	}
	if nonKing[0] == 0 || nonKing[1] == 0 {
		c := 0
		if nonKing[1] > 0 {
			c = 1
		}
		if pawns[c] > 0 || queens[c] > 0 {
			return false
		}
		if nonKing[c] == 1 {
			return true // one knight, bishop or rook cannot mate a bare king
		}
		if rooks[c] == 0 && bishops[c] == 0 && knights[c] <= 2 {
			return true // two knights cannot mate a bare king in Atomic
		}
		return false
	}
	if nonKing[0] == bishops[0] && nonKing[1] == bishops[1] {
		for colour := 0; colour < 2; colour++ {
			if bishopSquares[0][colour] && bishopSquares[1][colour] {
				return false
			}
		}
		return true
	}
	return false
}

// NoLegalMoves reports whether the side to move has no legal moves.
func (p *Position) NoLegalMoves() bool { return len(GenerateLegalMoves(p)) == 0 }
