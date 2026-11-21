package ai

import (
	"errors"
	"fmt"

	"go-satranc/internal/chess"
)

// Puzzle is a self-contained tactical exercise. Solution is a UCI line from
// the puzzle FEN; States[i] is the FEN after i plies of that line, allowing
// the server to verify that a client move matches the exact current ply.
type Puzzle struct {
	ID       string   `json:"id"`
	FEN      string   `json:"fen"`
	Theme    string   `json:"theme"`
	Rating   int      `json:"rating"`
	Solution []string `json:"solution"`
	States   []string `json:"states"`
}

func puzzleMove(pos *chess.Position, uci string) (chess.Move, bool) {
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
		}
	}
	for _, m := range chess.GenerateLegalMoves(pos) {
		if m.From == from && m.To == to && m.Promo == promo {
			return m, true
		}
	}
	return chess.Move{}, false
}

func makePuzzle(id, fen, theme string, rating int, solution ...string) Puzzle {
	p := Puzzle{ID: id, FEN: fen, Theme: theme, Rating: rating,
		Solution: solution, States: []string{fen}}
	pos, err := chess.FromFEN(fen)
	if err == nil {
		for _, uci := range solution {
			mv, ok := puzzleMove(&pos, uci)
			if !ok {
				break
			}
			chess.MakeMove(&pos, mv)
			p.States = append(p.States, pos.FEN())
		}
	}
	return p
}

func buildPuzzleBank() []Puzzle {
	var out []Puzzle
	// Back-rank mating patterns with a lone heavy piece. Each setup varies
	// the king square, pawn shield, piece type and starting square.
	type setup struct{ king, pawns string }
	setups := []setup{
		{"g8", "f7g7h7"}, {"h8", "g7h7"}, {"f8", "e7f7g7"},
	}
	files := []string{"a", "b", "c", "d", "e"}
	ranks := []string{"1", "2"}
	idx := 1
	for _, st := range setups {
		for _, file := range files {
			if st.pawns[0] == 'e' && file == "e" {
				continue
			}
			for _, rank := range ranks {
				fen := rookMateFEN(st.king, st.pawns, file, rank, "R")
				out = append(out, makePuzzle(fmt.Sprintf("bm%02d", idx), fen,
					"backRankMate", 900+idx*7, file+rank+file+"8"))
				idx++
			}
		}
	}
	// Queen versions of the same net.
	idx = 1
	for _, st := range setups {
		for _, file := range files {
			if st.pawns[0] == 'e' && file == "e" {
				continue
			}
			fen := rookMateFEN(st.king, st.pawns, file, "1", "Q")
			out = append(out, makePuzzle(fmt.Sprintf("qm%02d", idx), fen,
				"queenMate", 1100+idx*9, file+"1"+file+"8"))
			idx++
		}
	}
	// A few pinned/fork motifs with short forcing lines.
	out = append(out,
		makePuzzle("tk01", "6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1", "mateIn1", 800, "a1a8"),
		makePuzzle("tk02", "7k/6pp/8/8/8/8/8/R6K w - - 0 1", "mateIn1", 820, "a1a8"),
		makePuzzle("tk03", "6k1/8/5ppp/8/8/8/5PPP/R5K1 w - - 0 1", "rookLift", 1000, "a1a8"),
	)
	return out
}

// rookMateFEN builds a board with a black king on the given square, a pawn
// shield, and a white heavy piece on the given starting square.
func rookMateFEN(king, pawns, file, rank, piece string) string {
	board := [8][8]byte{}
	for i := range board {
		for j := range board[i] {
			board[i][j] = '1'
		}
	}
	set := func(name string, p byte) {
		if len(name) != 2 {
			return
		}
		f := int(name[0] - 'a')
		r := int(name[1] - '1')
		if f >= 0 && f < 8 && r >= 0 && r < 8 {
			board[7-r][f] = p
		}
	}
	set(king, 'k')
	for i := 0; i < len(pawns); i += 2 {
		if i+1 < len(pawns) {
			set(pawns[i:i+2], 'p')
		}
	}
	attacker := piece
	if piece == "R" {
		attacker = "R"
	}
	set(file+rank, attacker[0])
	set("h1", 'K')

	var fen string
	for r := 0; r < 8; r++ {
		empty := 0
		for f := 0; f < 8; f++ {
			if board[r][f] == '1' {
				empty++
				continue
			}
			if empty > 0 {
				fen += string(rune('0' + empty))
				empty = 0
			}
			fen += string(board[r][f])
		}
		if empty > 0 {
			fen += string(rune('0' + empty))
		}
		if r < 7 {
			fen += "/"
		}
	}
	return fen + " w - - 0 1"
}

var Puzzles = buildPuzzleBank()

func PuzzleCount() int { return len(Puzzles) }

func PuzzleByID(id string) (Puzzle, bool) {
	for _, p := range Puzzles {
		if p.ID == id {
			return p, true
		}
	}
	return Puzzle{}, false
}

// PuzzlePly returns the ply index matching a FEN, or an error for stale state.
func PuzzlePly(p Puzzle, fen string) (int, error) {
	for i, state := range p.States {
		if state == fen {
			return i, nil
		}
	}
	return 0, errors.New("stale puzzle state")
}

// VerifyPuzzleSolution replays a puzzle and asserts every move is legal and
// that mate-themed puzzles end in checkmate.
func VerifyPuzzleSolution(p Puzzle) error {
	pos, err := chess.FromFEN(p.FEN)
	if err != nil {
		return err
	}
	for i, uci := range p.Solution {
		mv, ok := puzzleMove(&pos, uci)
		if !ok {
			return fmt.Errorf("%s: illegal solution move %d (%s)", p.ID, i, uci)
		}
		chess.MakeMove(&pos, mv)
	}
	if p.Theme == "mateIn1" || p.Theme == "backRankMate" || p.Theme == "queenMate" {
		if !chess.InCheck(&pos) || !pos.NoLegalMoves() {
			return fmt.Errorf("%s: solution is not checkmate", p.ID)
		}
	}
	return nil
}
