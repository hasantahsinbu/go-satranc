package chess

import "testing"

// Reference perft positions and counts from the standard chessprogramming
// perft suite. These are published, independently verified node counts; the
// depths below are capped to keep the suite fast while still covering
// castling, promotions, en passant, pins and discovered checks.
func TestPerftReferencePositions(t *testing.T) {
	cases := []struct {
		name string
		fen  string
		want []uint64 // depth 1..n
	}{
		{
			name: "kiwipete",
			fen:  "r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1",
			want: []uint64{48, 2039, 97862, 4085603},
		},
		{
			name: "position3-promotion-ep-traps",
			fen:  "8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1",
			want: []uint64{14, 191, 2812, 43238},
		},
		{
			name: "position4",
			fen:  "r3k2r/Pppp1ppp/1b3nbN/nP6/BBP1P3/q4N2/Pp1P2PP/R2Q1RK1 w kq - 0 1",
			want: []uint64{6, 264, 9467},
		},
		{
			name: "position5",
			fen:  "rnbq1k1r/pp1Pbppp/2p5/8/2B5/8/PPP1NnPP/RNBQK2R w KQ - 1 8",
			want: []uint64{44, 1486, 62379},
		},
		{
			name: "position6",
			fen:  "r4rk1/1pp1qppp/p1np1n2/2b1p1B1/2B1P1b1/P1NP1N2/1PP1QPPP/R4RK1 w - - 0 10",
			want: []uint64{46, 2079, 89890},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, err := FromFEN(tc.fen)
			if err != nil {
				t.Fatal(err)
			}
			for d, want := range tc.want {
				got := perft(&p, d+1)
				if got != want {
					t.Fatalf("depth %d: got %d want %d", d+1, got, want)
				}
			}
		})
	}
}

// TestChessEdgeCases pins down the tactics most often broken by move
// generation changes: en-passant discovered check, under-promotion, absolute
// pins, castling through an attacked square, and castling out of check.
func TestChessEdgeCases(t *testing.T) {
	t.Run("en-passant discovered check rejected", func(t *testing.T) {
		p, err := FromFEN("8/8/8/K2pP2r/8/8/8/7k w - d6 0 1")
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range GenerateLegalMoves(&p) {
			if m.Flags.Has(FlagEnPassant) {
				t.Fatalf("en-passant capture %s leaves king in check", m.name())
			}
		}
	})

	t.Run("promotions include all four pieces", func(t *testing.T) {
		p, err := FromFEN("7k/P7/8/8/8/8/8/K7 w - - 0 1")
		if err != nil {
			t.Fatal(err)
		}
		found := map[Piece]bool{}
		for _, m := range GenerateLegalMoves(&p) {
			if m.Flags.Has(FlagPromotion) {
				found[m.Promo] = true
			}
		}
		for _, pc := range []Piece{Queen, Rook, Bishop, Knight} {
			if !found[pc] {
				t.Fatalf("missing promotion to %d", pc)
			}
		}
	})

	t.Run("absolutely pinned knight cannot move", func(t *testing.T) {
		p, err := FromFEN("4r2k/8/8/8/8/8/4N3/4K3 w - - 0 1")
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range GenerateLegalMoves(&p) {
			if m.From == ParseSquare("e2") {
				t.Fatalf("pinned knight moved %s", m.name())
			}
		}
	})

	t.Run("castling through attacked square rejected", func(t *testing.T) {
		// The black king is on g8 so the position is legal for strict FEN
		// validation; f8 still attacks the f1 transit square.
		p, err := FromFEN("5rk1/8/8/8/8/8/8/R3K2R w KQ - 0 1")
		if err != nil {
			t.Fatal(err)
		}
		queenside := false
		for _, m := range GenerateLegalMoves(&p) {
			if m.Flags.Has(FlagCastleK) {
				t.Fatal("castled through the attacked f1 square")
			}
			if m.Flags.Has(FlagCastleQ) {
				queenside = true
			}
		}
		if !queenside {
			t.Fatal("legal queenside castle was not generated")
		}
	})

	t.Run("cannot castle out of check", func(t *testing.T) {
		// Black's king is not on the a1/h1 rook files, making the FEN legal
		// while White is still in check from the e8 rook.
		p, err := FromFEN("4r1k1/8/8/8/8/8/8/R3K2R w KQ - 0 1")
		if err != nil {
			t.Fatal(err)
		}
		if !InCheck(&p) {
			t.Fatal("expected white to be in check")
		}
		for _, m := range GenerateLegalMoves(&p) {
			if m.Flags.Has(FlagCastleK) || m.Flags.Has(FlagCastleQ) {
				t.Fatalf("castling move %s generated while in check", m.name())
			}
		}
	})
}
