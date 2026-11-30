package chess

import "testing"

// V40-56: fuzz targets for PGN and diagram codecs with legality invariants.
func FuzzPGNTreeCodec(f *testing.F) {
	for _, seed := range []string{
		"[Event \"T\"]\n1. e4 $1 {test [%csl e4]} *",
		"1.e4 e5 2.Nf3 (2.Bc4) 2...Nc6 *",
		"garbage",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, pgn string) {
		if len(pgn) > 8192 {
			return
		}
		info, tree := ParsePGNTree(pgn)
		out := ExportPGNTree(info, tree)
		if len(out) > 65536 {
			t.Fatal("codec output unbounded")
		}
		_, second := ParsePGNTree(out)
		if len(second) > len(tree)+2 {
			t.Fatalf("codec introduced nodes: %d -> %d", len(tree), len(second))
		}
	})
}

func FuzzArticleDiagramFEN(f *testing.F) {
	f.Add("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1")
	f.Add("not a fen")
	f.Fuzz(func(t *testing.T, fen string) {
		if _, err := FromFEN(fen); err != nil {
			return
		}
		if err := ValidateFEN(fen); err != nil {
			return
		}
		p, err := FromFEN(fen)
		if err != nil {
			t.Fatal(err)
		}
		_ = p.FEN()
	})
}
