package custom

import "testing"

func FuzzFENCustom(f *testing.F) {
	for _, seed := range []string{
		"r3kr/pppppp/6/6/PPPPPP/R3KR w - - 0 1",
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
		"r3k3r1/pppppppppp/10/10/10/10/PPPPPPPPPP/R3K3R1 w - - 0 1",
		"", "9/9/9", "4k3/8/8/8/8/8/8/4K3 x - - 0 1",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, fen string) {
		for _, dims := range [][2]int{{6, 6}, {8, 8}, {10, 8}} {
			p, err := FromFEN(fen, dims[0], dims[1])
			if err != nil {
				continue
			}
			_ = p.FEN()
			_ = GenerateLegalMoves(&p, &Rules{Width: dims[0], Height: dims[1], Pieces: map[string]PieceDef{}})
		}
	})
}

func FuzzVariantJSON(f *testing.F) {
	for _, seed := range []string{
		`{"schemaVersion":1,"name":"x","board":{"width":6,"height":6},"pieces":[],"startFEN":"r3kr/pppppp/6/6/PPPPPP/R3KR w - - 0 1","winConditions":[{"type":"checkmate"}],"drawConditions":[],"castling":{"enabled":false},"promotion":{"enabled":true,"ranks":[6],"pieces":["Q"]},"drop":false}`,
		`{}`, `null`, `{"schemaVersion":2}`, `{"board":{"width":100,"height":100}}`,
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		_, _, _ = ParseSpec([]byte(raw))
		_, _, _ = DecodeShareCode(raw)
	})
}
