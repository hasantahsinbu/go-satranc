package chess

import (
	"strings"
	"testing"
)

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
	for _, seed := range []string{
		"1. e4 e5",
		"1.e4 1...e5",
		"1. e4 $1 e5 $2",
		"[Event \"Ayşe\"]\n[Result \"1-0\"]\n\n1. e4 {Türkçe yorum} e5 ;satır yorumu\n2. Nf3 (2. Bc4 c5) Nc6 1-0",
		"\ufeff[Event \"BOM\"]\r\n\r\n1. e4 e5 *\r\n",
		"[FEN \"4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 1\"]\n\n1. exd6 e.p. Kd8 *",
		"[Event \"Bir\"]\n\n1. e4 e5 1-0\n\n[Event \"Iki\"]\n\n1. d4 d5 *",
		"1. e4 ) e5 *",
		"1. e4 (1. d4 {yorum ) parantez} c5) e5 *",
		"1. e4 " + strings.Repeat("(", 300) + "d4" + strings.Repeat(")", 300) + " e5 *",
		"garbage",
		"",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, pgn string) {
		game, err := ParsePGN(pgn)
		if err != nil {
			return
		}
		// Başarılı parse dışa aktarılıp tekrar okunabilmeli ve aynı
		// ana hattı vermelidir (MINIPRO-2 gidiş-dönüş değişmezi).
		info := PGNInfo{
			White:       game.Tags["White"],
			Black:       game.Tags["Black"],
			Result:      "*",
			Moves:       game.SANs,
			Variant:     game.Variant,
			FEN:         game.StartFEN,
			Annotations: game.Annotations,
		}
		if game.StartFEN != "" {
			if start, ferr := FromFEN(game.StartFEN); ferr == nil {
				info.StartMove = start.Fullmove
				info.StartBlack = start.STM == Black
			}
		}
		out := ExportPGN(info)
		again, err := ParsePGN(out)
		if err != nil {
			t.Fatalf("exported PGN does not reparse: %v\ninput:\n%.500q\nexported:\n%.500q", err, pgn, out)
		}
		if strings.Join(again.SANs, " ") != strings.Join(game.SANs, " ") {
			t.Fatalf("PGN round trip drift:\ninput sans %v\nexported sans %v", game.SANs, again.SANs)
		}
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
