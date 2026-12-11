package chess

import (
	"testing"
	"time"
)

// Reference perft positions and counts from the standard chessprogramming
// perft suite (https://www.chessprogramming.org/Perft_Results). These are
// published, independently verified node counts; the depths below cover
// castling (including castling-rights loss on rook capture), en passant
// (including the en-passant pin traps), promotions and discovered checks.
//
// Depth policy (MINIPRO-1): depths >= 4 are skipped under testing.Short() so
// `go test -short` finishes in a few seconds even on the phone; without
// -short the full table below runs. The single heaviest count (starting
// position, depth 5) is additionally available under the `heavy` build tag
// (see perft_heavy_test.go) so it can be forced on demand.
type perftCase struct {
	name string
	fen  string
	want []uint64 // depth 1..n
}

var perftReferenceCases = []perftCase{
	{
		name: "startpos",
		fen:  "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
		want: []uint64{20, 400, 8902, 197281, 4865609},
	},
	{
		name: "kiwipete",
		fen:  "r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1",
		want: []uint64{48, 2039, 97862, 4085603},
	},
	{
		name: "position3-enpassant-promotion-traps",
		fen:  "8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1",
		want: []uint64{14, 191, 2812, 43238, 674624},
	},
	{
		name: "position4",
		fen:  "r3k2r/Pppp1ppp/1b3nbN/nP6/BBP1P3/q4N2/Pp1P2PP/R2Q1RK1 w kq - 0 1",
		want: []uint64{6, 264, 9467, 422333},
	},
	{
		// Colour mirror of position 4: swapping colours, castling rights
		// (kq -> KQ) and side to move must yield identical node counts.
		// This catches colour-asymmetric move generation (e.g. pawn or
		// castling bugs that only affect one side).
		name: "position4-mirror",
		fen:  "r2q1rk1/pP1p2pp/Q4n2/bbp1p3/Np6/1B3NBn/pPPP1PPP/R3K2R b KQ - 0 1",
		want: []uint64{6, 264, 9467, 422333},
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

func runPerftCase(t *testing.T, tc perftCase) {
	t.Helper()
	p, err := FromFEN(tc.fen)
	if err != nil {
		t.Fatal(err)
	}
	for d, want := range tc.want {
		depth := d + 1
		if testing.Short() && depth >= 4 {
			t.Logf("depth %d skipped in -short mode (want %d)", depth, want)
			continue
		}
		start := time.Now()
		got := perft(&p, depth)
		elapsed := time.Since(start)
		t.Logf("%s depth %d: got %d want %d (%d nodes, %s)", tc.name, depth, got, want, got, elapsed)
		if got != want {
			t.Fatalf("%s depth %d: got %d want %d", tc.name, depth, got, want)
		}
	}
	// Perft must leave the root position bit-for-bit intact (make/unmake).
	var fresh Position
	if fresh, err = FromFEN(tc.fen); err != nil {
		t.Fatal(err)
	}
	if p != fresh {
		t.Fatalf("%s: root position changed after perft:\n got %s\nwant %s", tc.name, p.FEN(), fresh.FEN())
	}
}

func TestPerftStartPosition(t *testing.T) {
	for _, tc := range perftReferenceCases {
		if tc.name == "startpos" {
			runPerftCase(t, tc)
		}
	}
}

func TestPerftReferencePositions(t *testing.T) {
	for _, tc := range perftReferenceCases {
		if tc.name == "startpos" {
			continue // covered by TestPerftStartPosition
		}
		t.Run(tc.name, func(t *testing.T) {
			runPerftCase(t, tc)
		})
	}
}

// uciMoveName renders a move the way divide output conventionally does,
// including the promotion piece (Move.name alone would collide the four
// promotion moves sharing one from/to pair).
func uciMoveName(m Move) string {
	name := m.name()
	if m.Flags.Has(FlagPromotion) {
		name += pieceLetter(m.Promo)
	}
	return name
}

// divide returns the node count below each root move at the given depth
// (depth >= 1). The sum over all entries equals perft(p, depth).
func divide(p *Position, depth int) map[string]uint64 {
	out := map[string]uint64{}
	for _, m := range GenerateLegalMoves(p) {
		u := MakeMove(p, m)
		var n uint64
		if depth <= 1 {
			n = 1
		} else {
			n = perft(p, depth-1)
		}
		UnmakeMove(p, m, u)
		out[uciMoveName(m)] = n
	}
	return out
}

func TestPerftDivide(t *testing.T) {
	t.Run("startpos depth 3 sums to perft and matches published divide", func(t *testing.T) {
		p := NewGame()
		before := p
		div := divide(&p, 3)
		if p != before {
			t.Fatalf("divide changed the root position: %s", p.FEN())
		}
		if len(div) != 20 {
			t.Fatalf("divide entries = %d, want 20 root moves", len(div))
		}
		var sum uint64
		for _, n := range div {
			sum += n
		}
		if sum != 8902 {
			t.Fatalf("divide sum = %d, want perft(3) = 8902", sum)
		}
		// Published startpos divide(3) values (chessprogramming wiki).
		for move, want := range map[string]uint64{
			"e2e4": 600,
			"d2d4": 560,
			"g1f3": 440,
			"b1a3": 400,
			"g1h3": 400,
		} {
			if div[move] != want {
				t.Fatalf("divide[%s] = %d, want %d", move, div[move], want)
			}
		}
	})

	t.Run("divide depth 1 counts every legal move once", func(t *testing.T) {
		p, err := FromFEN("r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1")
		if err != nil {
			t.Fatal(err)
		}
		div := divide(&p, 1)
		if len(div) != 48 {
			t.Fatalf("kiwipete divide(1) entries = %d, want 48", len(div))
		}
		for m, n := range div {
			if n != 1 {
				t.Fatalf("kiwipete divide(1)[%s] = %d, want 1", m, n)
			}
		}
	})

	t.Run("divide depth 2 sums agree with perft on ep/promo traps", func(t *testing.T) {
		for _, tc := range []perftCase{
			perftReferenceCases[2], // position 3
			perftReferenceCases[3], // position 4
		} {
			p, err := FromFEN(tc.fen)
			if err != nil {
				t.Fatal(err)
			}
			before := p
			div := divide(&p, 2)
			if p != before {
				t.Fatalf("%s: divide changed root position", tc.name)
			}
			var sum uint64
			for _, n := range div {
				sum += n
			}
			if sum != tc.want[1] {
				t.Fatalf("%s: divide(2) sum = %d, want %d", tc.name, sum, tc.want[1])
			}
			if uint64(len(div)) != tc.want[0] {
				t.Fatalf("%s: divide(2) entries = %d, want %d root moves", tc.name, len(div), tc.want[0])
			}
		}
	})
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
