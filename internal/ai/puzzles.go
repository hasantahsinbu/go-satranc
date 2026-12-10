package ai

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/chess"
)

// Puzzle is a self-contained tactical exercise. Solution is a UCI line from
// the puzzle FEN; States[i] is the FEN after i plies of that line, allowing
// the server to verify that a client move matches the exact current ply.
// Motif identifiers are stable English keys; Turkish labels live in the
// server presentation layer. Only motifs verified by VerifyPuzzleUnique are
// attached to puzzle records.
const (
	MotifFork            = "fork"
	MotifPin             = "pin"
	MotifSkewer          = "skewer"
	MotifDiscoveredCheck = "discoveredCheck"
	MotifSmotheredMate   = "smotheredMate"
	MotifCorridorMate    = "corridorMate"
	MotifSacrificialMate = "sacrificialMate"
	// Motifs produced by the automatic game-review puzzle generator.
	MotifBackRank         = "backRankMate"
	MotifDiscoveredAttack = "discoveredAttack"
	MotifMateInN          = "mateInN"
	MotifTactic           = "tactic"
)

type Puzzle struct {
	ID       string   `json:"id"`
	FEN      string   `json:"fen"`
	Theme    string   `json:"theme"`
	Motif    string   `json:"motif,omitempty"`
	Rating   int      `json:"rating"`
	Solution []string `json:"solution"`
	States   []string `json:"states"`
	// Variant is additive: empty means standard chess.
	Variant string `json:"variant,omitempty"`
}

// puzzleVariantName returns the declared variant, falling back to the variant
// marker in the FEN. Empty means standard.
func puzzleVariantName(p Puzzle) string {
	if strings.TrimSpace(p.Variant) != "" {
		return chess.NormalizeVariant(p.Variant)
	}
	if pos, err := chess.FromFEN(p.FEN); err == nil {
		return chess.NormalizeVariant(pos.Variant)
	}
	return string(chess.VariantStandard)
}

// puzzlePosition parses the FEN and applies an explicit Puzzle.Variant when the
// FEN itself carries no marker. Without this, a variant-owned custom FEN would
// be verified under orthodox mandatory-move/terminal rules.
func puzzlePosition(p Puzzle) (chess.Position, error) {
	pos, err := chess.FromFEN(p.FEN)
	if err != nil {
		return pos, err
	}
	variant := puzzleVariantName(p)
	if variant != "" && variant != string(chess.VariantStandard) &&
		chess.NormalizeVariant(pos.Variant) == string(chess.VariantStandard) {
		pos.Variant = variant
		pos.Hash = pos.ComputeHash()
	}
	return pos, nil
}

func puzzleMove(pos *chess.Position, uci string) (chess.Move, bool) {
	if at := strings.IndexByte(uci, '@'); at > 0 {
		if len(uci) != at+3 {
			return chess.Move{}, false
		}
		piece := chess.PieceFromLetter(uci[:at])
		to := chess.ParseSquare(uci[at+1:])
		if piece == chess.Empty || piece == chess.King || !to.Valid() {
			return chess.Move{}, false
		}
		for _, m := range chess.GenerateLegalMoves(pos) {
			if m.IsDrop() && m.To == to && m.Promo == piece {
				return m, true
			}
		}
		return chess.Move{}, false
	}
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
		case 'k':
			promo = chess.King // Antichess promotion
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
	motif := ""
	switch theme {
	case "backRankMate", "queenMate", "mateIn1":
		motif = MotifCorridorMate
	}
	return makeTaggedPuzzle(id, fen, theme, motif, rating, solution...)
}

func makeTaggedPuzzle(id, fen, theme, motif string, rating int, solution ...string) Puzzle {
	p := Puzzle{ID: id, FEN: fen, Theme: theme, Motif: motif, Rating: rating,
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
		// Verified motifs from the V21-46 tactical suite. Each first move was
		// checked against the engine's best line by VerifyPuzzleUnique.
		makeTaggedPuzzle("mf01", "3q3k/8/3N4/8/8/8/8/6K1 w - - 0 1", "fork", MotifFork, 1300, "d6f7"),
		// Knight fork of king and rook (same geometry, rook instead of queen).
		makeTaggedPuzzle("mf02", "3r3k/8/3N4/8/8/8/8/6K1 w - - 0 1", "fork", MotifFork, 1250, "d6f7"),
		// Pin: cxd7 wins the queen — after the pawn vacates c6 the Bb5
		// diagonal opens onto d7, so Kxd7 would walk into the bishop.
		makeTaggedPuzzle("pn01", "4k3/3q4/2P5/1B6/8/8/8/4K3 w - - 0 1", "pin", MotifPin, 1350, "c6d7"),
		// Skewer: Bd4+ checks along the a1-h8 diagonal with the queen on f6
		// directly behind the king; the king must move and Bxf6 wins.
		makeTaggedPuzzle("sk01", "8/8/5q2/4k3/8/2P5/1P3B2/6K1 w - - 0 1", "skewer", MotifSkewer, 1400, "f2d4"),
		// Discovered attack: Nxg3 captures the queen while uncovering the
		// rook check on the e-file.
		makeTaggedPuzzle("dc01", "4k3/8/8/8/8/6q1/4N3/K3R3 w - - 0 1", "discoveredAttack", MotifDiscoveredCheck, 1300, "e2g3"),
		// Mate in two (Philidor smothered pattern): the queen sacrifice
		// Qg8+ forces Rxg8, then Nf7 is smothered mate.
		makeTaggedPuzzle("m202", "5r1k/6pp/7N/8/8/1Q6/8/K7 w - - 0 1", "mateIn2", MotifMateInN, 1500, "b3g8", "f8g8", "h6f7"),
		// Mirrored Philidor mate in two on the queenside.
		makeTaggedPuzzle("m203", "k1r5/pp6/N7/8/8/6Q1/8/7K w - - 0 1", "mateIn2", MotifMateInN, 1520, "g3b8", "c8b8", "a6c7"),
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
			return p, serveVerifiedPuzzle(p)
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
	pos, err := puzzlePosition(p)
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
	if !pos.IsAntichess() &&
		(p.Theme == "mateIn1" || p.Theme == "backRankMate" || p.Theme == "queenMate") {
		if !chess.InCheck(&pos) || !pos.NoLegalMoves() {
			return fmt.Errorf("%s: solution is not checkmate", p.ID)
		}
	}
	return nil
}

// engineVersion identifies the search behaviour used to verify a puzzle. A
// change to the engine must re-verify cached puzzles instead of reusing a
// verdict from a different search configuration.
const engineVersion = "v2.1-check-ext-pvs"

const puzzleVerifyBudget = 120 * time.Millisecond
const maxPuzzleCacheEntries = 512

type puzzleCacheKey struct {
	id      string
	version string
	budget  int64 // verification budget in milliseconds
}

var (
	puzzleVerifyMu sync.Mutex
	puzzleVerified = make(map[puzzleCacheKey]bool)
)

// PuzzleCacheEntries reports the bounded verification cache size.
func PuzzleCacheEntries() int {
	puzzleVerifyMu.Lock()
	defer puzzleVerifyMu.Unlock()
	return len(puzzleVerified)
}

// VerifyPuzzleUnique checks that the first solution move is the engine's best
// move and that the next-best alternative is significantly worse. Mate
// alternatives therefore make a puzzle ambiguous and rejected.
func VerifyPuzzleUnique(p Puzzle) error {
	if len(p.Solution) == 0 {
		return fmt.Errorf("%s: empty solution", p.ID)
	}
	pos, err := puzzlePosition(p)
	if err != nil {
		return err
	}
	// Puzzle uniqueness depends on a deterministic mate selection. Root PVS
	// can surface any of several equal mate scores first, so verification uses
	// the full-window sweep explicitly.
	verifyCfg := Analysis
	verifyCfg.UseRootPVS = false
	result := analyzePositionWithConfig(&pos, verifyCfg, puzzleVariantName(p), 3, puzzleVerifyBudget, nil)
	if len(result.Lines) == 0 {
		return fmt.Errorf("%s: engine produced no candidate line", p.ID)
	}
	mover := pos.STM
	bestScore := puzzleLineScore(result.Lines[0], mover)
	if result.Lines[0].Move != p.Solution[0] {
		return fmt.Errorf("%s: best move %s differs from solution %s", p.ID, result.Lines[0].Move, p.Solution[0])
	}
	if len(result.Lines) < 2 {
		return fmt.Errorf("%s: no alternative line to prove uniqueness", p.ID)
	}
	altScore := puzzleLineScore(result.Lines[1], mover)
	if bestScore-altScore < 120 {
		return fmt.Errorf("%s: best move not unique enough (margin %.0f)", p.ID, bestScore-altScore)
	}
	return VerifyPuzzleSolution(p)
}

func serveVerifiedPuzzle(p Puzzle) bool {
	key := puzzleCacheKey{
		id: p.ID, version: engineVersion,
		budget: int64(puzzleVerifyBudget / time.Millisecond),
	}
	puzzleVerifyMu.Lock()
	if ok, cached := puzzleVerified[key]; cached {
		puzzleVerifyMu.Unlock()
		return ok
	}
	puzzleVerifyMu.Unlock()

	ok := VerifyPuzzleUnique(p) == nil

	puzzleVerifyMu.Lock()
	defer puzzleVerifyMu.Unlock()
	if len(puzzleVerified) >= maxPuzzleCacheEntries {
		// Bounded cache: drop all verdicts and re-verify rather than grow.
		puzzleVerified = make(map[puzzleCacheKey]bool)
	}
	puzzleVerified[key] = ok
	return ok
}

func puzzleLineScore(line CandidateLine, mover chess.Color) float64 {
	if line.MateIn != 0 {
		mate := line.MateIn
		if mover == chess.Black {
			mate = -mate
		}
		if mate < 0 {
			return -100000 - float64(-mate)*100
		}
		return 100000 - float64(mate)*100
	}
	score := float64(line.ScoreCp)
	if mover == chess.Black {
		score = -score
	}
	return score
}
