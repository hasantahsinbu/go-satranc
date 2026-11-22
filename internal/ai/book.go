package ai

import (
	"math/rand"
	"sync"
	"time"

	"go-satranc/internal/chess"
)

// bookLine is a sequence of UCI moves from the initial position. Heavier
// lines are preferred when several book moves are available in one position.
type bookLine struct {
	moves  []string
	weight int
}

var bookLines = []bookLine{
	// Sicilian, Najdorf.
	{[]string{"e2e4", "c7c5", "g1f3", "d7d6", "d2d4", "c5d4", "f3d4", "g8f6", "b1c3", "a7a6"}, 4},
	// Sicilian, Dragon.
	{[]string{"e2e4", "c7c5", "g1f3", "d7d6", "d2d4", "c5d4", "f3d4", "g8f6", "b1c3", "g7g6"}, 2},
	// King's Gambit Accepted.
	{[]string{"e2e4", "e7e5", "f2f4", "e5f4", "g1f3", "g7g5", "h2h4", "g5g4", "f3g5"}, 3},
	// Italian Game, Giuoco Piano.
	{[]string{"e2e4", "e7e5", "g1f3", "b8c6", "f1c4", "f8c5", "c2c3", "g8f6", "d2d4", "e5d4", "c3d4"}, 3},
	// Ruy Lopez, closed.
	{[]string{"e2e4", "e7e5", "g1f3", "b8c6", "f1b5", "a7a6", "b5a4", "g8f6", "e1g1", "f8e7", "f1e1", "b7b5", "a4b3", "d7d6"}, 4},
	// French Defence, classical.
	{[]string{"e2e4", "e7e6", "d2d4", "d7d5", "b1c3", "g8f6", "c1g5", "f8e7", "e4e5", "f6d7"}, 3},
	// Caro-Kann, classical.
	{[]string{"e2e4", "c7c6", "d2d4", "d7d5", "b1c3", "d5e4", "c3e4", "c8f5", "e4g3", "f5g6"}, 3},
	// Queen's Gambit Declined.
	{[]string{"d2d4", "d7d5", "c2c4", "e7e6", "b1c3", "g8f6", "c1g5", "f8e7", "e2e3", "e8g8", "g1f3"}, 4},
	// Queen's Gambit Accepted.
	{[]string{"d2d4", "d7d5", "c2c4", "d5c4", "g1f3", "g8f6", "e2e3", "e7e6", "f1c4", "c7c5"}, 2},
	// Slav Defence.
	{[]string{"d2d4", "d7d5", "c2c4", "c7c6", "g1f3", "g8f6", "b1c3", "d5c4"}, 2},
}

type bookChoice struct {
	move   chess.Move
	weight int
}

var book map[uint64][]bookChoice

var (
	bookMu   sync.Mutex
	bookRand = rand.New(rand.NewSource(time.Now().UnixNano()))
)

func init() {
	book = buildBook()
}

func buildBook() map[uint64][]bookChoice {
	result := make(map[uint64][]bookChoice)
	for _, line := range bookLines {
		p := chess.NewGame()
		for _, uci := range line.moves {
			mv, ok := findUCIMove(&p, uci)
			if !ok {
				break
			}
			addBookChoice(result, p.Hash, mv, line.weight)
			chess.MakeMove(&p, mv)
		}
	}
	return result
}

func findUCIMove(p *chess.Position, uci string) (chess.Move, bool) {
	if len(uci) < 4 {
		return chess.Move{}, false
	}
	from, to := chess.ParseSquare(uci[:2]), chess.ParseSquare(uci[2:4])
	if !from.Valid() || !to.Valid() {
		return chess.Move{}, false
	}
	var promo chess.Piece
	if len(uci) == 5 {
		switch uci[4] {
		case 'q':
			promo = chess.Queen
		case 'r':
			promo = chess.Rook
		case 'b':
			promo = chess.Bishop
		case 'n':
			promo = chess.Knight
		default:
			return chess.Move{}, false
		}
	}
	for _, m := range chess.GenerateLegalMoves(p) {
		if m.From == from && m.To == to && m.Promo == promo {
			return m, true
		}
	}
	return chess.Move{}, false
}

func addBookChoice(m map[uint64][]bookChoice, key uint64, mv chess.Move, weight int) {
	choices := m[key]
	for i := range choices {
		if choices[i].move == mv {
			choices[i].weight += weight
			m[key] = choices
			return
		}
	}
	m[key] = append(choices, bookChoice{move: mv, weight: weight})
}

// BookMove returns a weighted-random book move for p, if p is in the book.
// Book lookups are instantaneous, so the engine never spends search time on
// known opening positions and still varies its play between games.
func BookMove(p chess.Position) (chess.Move, bool) {
	if p.Variant != "" && p.Variant != string(chess.VariantStandard) {
		return chess.Move{}, false
	}
	choices := book[p.Hash]
	if len(choices) == 0 {
		return chess.Move{}, false
	}
	total := 0
	for _, c := range choices {
		total += c.weight
	}
	bookMu.Lock()
	r := bookRand.Intn(total)
	bookMu.Unlock()
	for _, c := range choices {
		r -= c.weight
		if r < 0 {
			return c.move, true
		}
	}
	return choices[len(choices)-1].move, true
}

// BookSize reports the number of distinct book positions (used by tests).
func BookSize() int { return len(book) }
