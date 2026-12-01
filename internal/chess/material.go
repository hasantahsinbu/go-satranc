package chess

// Material summarises the material balance of a position relative to its
// starting position. Captured lists contain conservatively inferable non-pawn
// piece letters ("n", "b", "r", "q") in descending value order. A missing pawn
// may have promoted, so position-only comparison cannot truthfully classify it
// as a capture; exact pawn and promoted-piece captures require move history.
type Material struct {
	Advantage     int      // White minus Black, measured in pawns
	WhiteValue    int      // White material in centipawns
	BlackValue    int      // Black material in centipawns
	CapturedWhite []string // inferable black non-pawn pieces captured by White
	CapturedBlack []string // inferable white non-pawn pieces captured by Black
}

var materialOrder = []Piece{Queen, Rook, Bishop, Knight, Pawn}

// MaterialOf compares p with its starting position to work out captured
// pieces, and counts the material still on the board.
func MaterialOf(p, initial *Position) Material {
	var now, start [2][7]int
	for sq := Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 || p.Board[sq] == Empty {
			continue
		}
		ci := colorIndex(pieceColor(p.Board[sq]))
		now[ci][pieceType(p.Board[sq])]++
	}
	for sq := Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 || initial.Board[sq] == Empty {
			continue
		}
		ci := colorIndex(pieceColor(initial.Board[sq]))
		start[ci][pieceType(initial.Board[sq])]++
	}

	m := Material{
		CapturedWhite: []string{},
		CapturedBlack: []string{},
	}
	for _, t := range materialOrder {
		whiteLost := start[0][t] - now[0][t]
		blackLost := start[1][t] - now[1][t]
		letter := materialLetter(t)
		if t != Pawn && blackLost > 0 {
			for i := 0; i < blackLost; i++ {
				m.CapturedWhite = append(m.CapturedWhite, letter)
			}
		}
		if t != Pawn && whiteLost > 0 {
			for i := 0; i < whiteLost; i++ {
				m.CapturedBlack = append(m.CapturedBlack, letter)
			}
		}
		m.WhiteValue += now[0][t] * pieceValue(t)
		m.BlackValue += now[1][t] * pieceValue(t)
	}
	m.Advantage = (m.WhiteValue - m.BlackValue) / 100
	return m
}

func materialLetter(t Piece) string {
	switch t {
	case Pawn:
		return "p"
	case Knight:
		return "n"
	case Bishop:
		return "b"
	case Rook:
		return "r"
	case Queen:
		return "q"
	}
	return ""
}
