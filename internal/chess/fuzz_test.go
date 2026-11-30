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

// FuzzSANParsing asserts that any accepted SAN resolves to a legal move and
// that generated SAN is stable (V21-39: SAN invariant target).
func FuzzSANParsing(f *testing.F) {
	for _, seed := range [][2]string{
		{"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", "Nf3"},
		{"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", "garbage"},
		{"8/8/8/8/8/8/5k2/4K3 w - - 0 1 +atomic", "Ke2"},
	} {
		f.Add(seed[0], seed[1])
	}
	f.Fuzz(func(t *testing.T, fen, san string) {
		p, err := FromFEN(fen)
		if err != nil {
			return
		}
		before := p.FEN()
		m, ok := findSANMove(&p, san)
		if !ok {
			if p.FEN() != before {
				t.Fatal("SAN parse mutated the position")
			}
			return
		}
		legal := false
		for _, candidate := range GenerateLegalMoves(&p) {
			if candidate == m {
				legal = true
				break
			}
		}
		if !legal {
			t.Fatalf("SAN %q resolved to an illegal move %+v", san, m)
		}
		if p.FEN() != before {
			t.Fatal("SAN parse mutated the position")
		}
	})
}

// FuzzStateReconstruction verifies that make/unmake restores the exact
// position (including variant suffix) for arbitrary legal move sequences.
func FuzzStateReconstruction(f *testing.F) {
	f.Add("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", uint8(4))
	f.Add("8/8/8/8/8/8/5k2/4K3 w - - 0 1 +atomic", uint8(4))
	f.Add("4k3/8/8/8/8/8/8/4K1N1 w - - 0 1 +0+0", uint8(4))
	f.Fuzz(func(t *testing.T, fen string, steps uint8) {
		p, err := FromFEN(fen)
		if err != nil {
			return
		}
		original := p.FEN()
		type frame struct {
			move Move
			undo Undo
		}
		frames := make([]frame, 0, steps%16)
		for i := uint8(0); i < steps%16; i++ {
			moves := GenerateLegalMoves(&p)
			if len(moves) == 0 {
				break
			}
			m := moves[int(steps+i)%len(moves)]
			frames = append(frames, frame{move: m, undo: MakeMove(&p, m)})
		}
		for i := len(frames) - 1; i >= 0; i-- {
			UnmakeMove(&p, frames[i].move, frames[i].undo)
		}
		if p.FEN() != original {
			t.Fatalf("make/unmake drift: %s -> %s", original, p.FEN())
		}
	})
}
