package ai

import (
	"testing"

	"go-satranc/internal/chess"
)

func applyUCI(t *testing.T, p *chess.Position, uci string) {
	t.Helper()
	mv, ok := findUCIMove(p, uci)
	if !ok {
		t.Fatalf("book move %s is not legal in %s", uci, p.FEN())
	}
	chess.MakeMove(p, mv)
}

func TestOpeningBookContainsMajorOpenings(t *testing.T) {
	if BookSize() < 60 {
		t.Fatalf("book unexpectedly small: %d positions", BookSize())
	}
	lines := [][]string{
		{"e2e4", "c7c5", "g1f3", "d7d6", "d2d4", "c5d4", "f3d4", "g8f6", "b1c3", "a7a6"},
		{"e2e4", "e7e5", "f2f4", "e5f4", "g1f3", "g7g5", "h2h4", "g5g4", "f3g5"},
		{"e2e4", "e7e5", "g1f3", "b8c6", "f1b5", "a7a6", "b5a4", "g8f6", "e1g1", "f8e7"},
		{"e2e4", "e7e6", "d2d4", "d7d5", "b1c3", "g8f6", "c1g5", "f8e7", "e4e5", "f6d7"},
		{"e2e4", "c7c6", "d2d4", "d7d5", "b1c3", "d5e4", "c3e4", "c8f5", "e4g3", "f5g6"},
		{"d2d4", "d7d5", "c2c4", "e7e6", "b1c3", "g8f6", "c1g5", "f8e7", "e2e3", "e8g8"},
		{"e2e4", "e7e5", "g1f3", "b8c6", "f1c4", "f8c5", "c2c3", "g8f6", "d2d4", "e5d4", "c3d4"},
	}
	for _, line := range lines {
		p := chess.NewGame()
		for _, uci := range line {
			if _, ok := BookMove(p); !ok {
				t.Fatalf("position after %s is missing from book: %s", uci, p.FEN())
			}
			applyUCI(t, &p, uci)
		}
	}
}

func TestBookMoveIsLegalAndVaries(t *testing.T) {
	start := chess.NewGame()
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		mv, ok := BookMove(start)
		if !ok {
			t.Fatal("start position missing from book")
		}
		legal := false
		for _, m := range chess.GenerateLegalMoves(&start) {
			if m == mv {
				legal = true
			}
		}
		if !legal {
			t.Fatalf("book returned illegal move %v", mv)
		}
		seen[chess.SquareName(mv.From)+chess.SquareName(mv.To)] = true
	}
	if len(seen) < 2 {
		t.Fatal("book does not vary its opening moves")
	}
}

// TestBookHistoryDownweightsRepeats uses a fixed RNG seed: repeated lines lose
// preference without being banned. The same seed makes the check deterministic
// and removes the old wall-clock seed from test outcomes.
func TestBookHistoryDownweightsRepeats(t *testing.T) {
	start := chess.NewGame()
	mv, ok := findUCIMove(&start, "e2e4")
	if !ok {
		t.Fatal("e2e4 missing from book")
	}
	working := start.Clone()
	u := chess.MakeMove(&working, mv)
	childHash := working.Hash
	chess.UnmakeMove(&working, mv, u)

	count := func(history map[uint64]int) map[string]int {
		SetBookSeed(7)
		out := map[string]int{}
		for i := 0; i < 200; i++ {
			choice, found := BookMoveWithHistory(start, history)
			if !found {
				t.Fatal("book lookup failed")
			}
			out[chess.SquareName(choice.From)+chess.SquareName(choice.To)]++
		}
		return out
	}
	plain := count(nil)
	history := map[uint64]int{childHash: 20}
	repeated := count(history)
	if plain["e2e4"] <= repeated["e2e4"] {
		t.Fatalf("repeated book move was not downweighted: %d -> %d", plain["e2e4"], repeated["e2e4"])
	}
	if repeated["e2e4"] == 0 {
		t.Fatal("repeated book move was banned instead of downweighted")
	}
}

func TestBookSeedIsDeterministic(t *testing.T) {
	start := chess.NewGame()
	sample := func() []chess.Move {
		SetBookSeed(99)
		out := make([]chess.Move, 20)
		for i := range out {
			mv, ok := BookMove(start)
			if !ok {
				t.Fatal("book lookup failed")
			}
			out[i] = mv
		}
		return out
	}
	first, second := sample(), sample()
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("book selection is not deterministic at index %d: %v vs %v", i, first[i], second[i])
		}
	}
}

// TestOpeningMovesRejectsVariants closes the AI-M-05 gap: ECO opening moves
// are standard-chess only even though LookupOpening has its own guard.
func TestOpeningMovesRejectsVariants(t *testing.T) {
	if len(OpeningMoves("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1")) == 0 {
		t.Fatal("standard opening moves missing")
	}
	for _, fen := range []string{
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1 chess960",
		"8/8/8/8/8/8/6k1/4K1N1 w - - 0 1 +koth",
		"not a fen",
	} {
		if got := OpeningMoves(fen); len(got) != 0 {
			t.Fatalf("OpeningMoves accepted %q: %+v", fen, got)
		}
	}
}

func TestBookExhaustedOutsideOpenings(t *testing.T) {
	p, err := chess.FromFEN("6k1/5ppp/8/8/8/8/8/R5K1 b - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := BookMove(p); ok {
		t.Fatal("book should not contain arbitrary endgame positions")
	}
}
