package chess

import "testing"

func FuzzFromFEN(f *testing.F) {
	for _, seed := range []string{
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
		"8/8/8/8/8/8/5k2/4K3 w - - 0 1 +atomic",
		"4k3/8/8/8/8/8/8/4K1N1 w - - 0 1 +0+0",
		"not a fen",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, fen string) {
		p, err := FromFEN(fen)
		if err != nil {
			return
		}
		_ = p.FEN()
		_ = InCheck(&p)
		for _, m := range GenerateLegalMoves(&p) {
			u := MakeMove(&p, m)
			UnmakeMove(&p, m, u)
		}
	})
}

func FuzzParsePGN(f *testing.F) {
	for _, seed := range []string{"1. e4 e5", "1.e4 1...e5", "1. e4 $1 e5 $2", "garbage"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, pgn string) {
		_, _ = ParsePGN(pgn)
	})
}
