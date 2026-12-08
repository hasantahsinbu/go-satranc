package custom

import "testing"

func standardRules(w, h int) *Rules {
	return &Rules{Width: w, Height: h, Pieces: map[string]PieceDef{}, Castling: true,
		Promotion: []Kind{Queen, Rook, Bishop, Knight}, WinConditions: []string{"checkmate"}}
}

func TestPerftStandardStart(t *testing.T) {
	p, err := FromFEN("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", 8, 8)
	if err != nil {
		t.Fatal(err)
	}
	rules := standardRules(8, 8)
	for depth, want := range map[int]uint64{1: 20, 2: 400, 3: 8902, 4: 197281} {
		if got := Perft(&p, rules, depth); got != want {
			t.Errorf("perft(%d) = %d, want %d", depth, got, want)
		}
	}
}

func TestFENRoundTripEdgeGeometry(t *testing.T) {
	fen := "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"
	p, err := FromFEN(fen, 8, 8)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.FEN(); got != fen {
		t.Fatalf("FEN round trip = %q, want %q", got, fen)
	}
	// 10x8 edge squares survive algebraic conversion and FEN.
	start := "rnbqkbnr2/pppppppppp/10/10/10/10/PPPPPPPPPP/RNBQKBNR2 w - - 0 1"
	p10, err := FromFEN(start, 10, 8)
	if err != nil {
		t.Fatal(err)
	}
	if got := p10.FEN(); got != start {
		t.Fatalf("10x8 FEN round trip = %q", got)
	}
	for _, square := range []Square{79, 9} {
		name := SquareName(square, 10)
		back, ok := ParseSquare(name, 10, 8)
		if !ok || back != square {
			t.Fatalf("square %d -> %s -> %d (%v)", square, name, back, ok)
		}
	}
}

func TestFairyGeometryNoWrap(t *testing.T) {
	// A knight on a1 on a 6x6 board must not wrap across the file edge.
	fen := "4k1/6/6/6/6/KN4 w - - 0 1"
	p, err := FromFEN(fen, 6, 6)
	if err != nil {
		t.Fatal(err)
	}
	moves := GenerateLegalMoves(&p, standardRules(6, 6))
	var toA3, toC3, toD2 bool
	for _, m := range moves {
		switch SquareName(m.To, 6) {
		case "a3":
			toA3 = true
		case "c3":
			toC3 = true
		case "d2":
			toD2 = true
		}
	}
	if !toA3 || !toC3 || !toD2 {
		t.Fatalf("knight moves missing: a3=%v c3=%v d2=%v moves=%v", toA3, toC3, toD2, moves)
	}
}
