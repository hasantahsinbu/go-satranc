package chess

import "testing"

// Chess960 castling where the king's destination coincides with the rook's
// original square (king "captures" its own rook in UCI terms) must place both
// pieces correctly, keep the hash consistent and unmake cleanly.
func TestChess960CastleKingAlreadyOnDestination(t *testing.T) {
	cases := []struct {
		fen string
		sq  string
	}{
		{"4k3/8/8/8/8/8/8/6KR w H - 0 1", "g1"},
		{"4k3/8/8/8/8/8/8/1RK5 w B - 0 1", "c1"},
		{"6kr/8/8/8/8/8/8/4K3 b h - 0 1", "g8"},
		{"1rk5/8/8/8/8/8/8/4K3 b b - 0 1", "c8"},
	}
	for _, tc := range cases {
		p, err := FromFEN(tc.fen)
		if err != nil {
			t.Fatal(err)
		}
		target := ParseSquare(tc.sq)
		var castle Move
		found := false
		for _, m := range GenerateLegalMoves(&p) {
			if m.From == target && m.To == target && (m.Flags.Has(FlagCastleK) || m.Flags.Has(FlagCastleQ)) {
				castle, found = m, true
			}
		}
		if !found {
			t.Fatalf("no castle generated in %s", tc.fen)
		}
		beforeHash := p.Hash
		u := MakeMove(&p, castle)
		UnmakeMove(&p, castle, u)
		if p.FEN() != tc.fen || p.Hash != beforeHash {
			t.Fatalf("make/unmake drift: %s vs %s", p.FEN(), tc.fen)
		}
	}
}

func TestChess960CastleOverlapMakeUnmake(t *testing.T) {
	cases := []struct {
		fen      string
		kingFrom string
		kingTo   Square
		rookFrom Square
		rookTo   Square
		flag     MoveFlag
	}{
		// King f1, rook g1: king lands on the rook's square (kingside).
		{"4k3/8/8/8/8/8/8/5KR1 w G - 0 1", "f1", squareAt(6, 0), squareAt(6, 0), squareAt(5, 0), FlagCastleK},
		// King e1, rook c1: king lands on the rook's square (queenside).
		{"4k3/8/8/8/8/8/8/2R1K3 w C - 0 1", "e1", squareAt(2, 0), squareAt(2, 0), squareAt(3, 0), FlagCastleQ},
		// King d1, rook a1: rook lands on the king's square (queenside).
		{"4k3/8/8/8/8/8/8/R2K4 w A - 0 1", "d1", squareAt(2, 0), squareAt(0, 0), squareAt(3, 0), FlagCastleQ},
		// King f1, rook h1: rook lands on the king's square (kingside).
		{"4k3/8/8/8/8/8/8/5K1R w H - 0 1", "f1", squareAt(6, 0), squareAt(7, 0), squareAt(5, 0), FlagCastleK},
		// Black mirrors: king f8, rook g8.
		{"5kr1/8/8/8/8/8/8/4K3 b g - 0 1", "f8", squareAt(6, 7), squareAt(6, 7), squareAt(5, 7), FlagCastleK},
		// Black queenside: king e8, rook c8.
		{"2r1k3/8/8/8/8/8/8/4K3 b c - 0 1", "e8", squareAt(2, 7), squareAt(2, 7), squareAt(3, 7), FlagCastleQ},
	}
	for _, tc := range cases {
		p, err := FromFEN(tc.fen)
		if err != nil {
			t.Fatalf("%s: %v", tc.fen, err)
		}
		var mv Move
		found := false
		for _, m := range GenerateLegalMoves(&p) {
			if m.Flags.Has(tc.flag) {
				mv, found = m, true
			}
		}
		if !found {
			t.Fatalf("%s: no castling move generated", tc.fen)
		}
		if mv.From != parseSquare(tc.kingFrom) || mv.To != tc.kingTo {
			t.Fatalf("%s: unexpected castle %s->%s", tc.fen, squareName(mv.From), squareName(mv.To))
		}
		before := p.FEN()
		beforeHash := p.Hash
		u := MakeMove(&p, mv)
		if p.Board[tc.kingTo] != makePiece(King, p.STM.Opponent()) {
			t.Fatalf("%s: king missing from %s after castle", tc.fen, squareName(tc.kingTo))
		}
		if p.Board[tc.rookTo] != makePiece(Rook, p.STM.Opponent()) {
			t.Fatalf("%s: rook missing from %s after castle", tc.fen, squareName(tc.rookTo))
		}
		if p.KingSq[colorIndex(p.STM.Opponent())] != tc.kingTo {
			t.Fatalf("%s: KingSq not updated", tc.fen)
		}
		if u.Captured != Empty {
			t.Fatalf("%s: own rook recorded as capture", tc.fen)
		}
		if p.Hash != p.ComputeHash() {
			t.Fatalf("%s: hash inconsistent after castle: %x vs %x", tc.fen, p.Hash, p.ComputeHash())
		}
		if p.Castling&castleRight(p.STM.Opponent(), true)|p.Castling&castleRight(p.STM.Opponent(), false) != 0 {
			t.Fatalf("%s: castling rights not cleared", tc.fen)
		}
		UnmakeMove(&p, mv, u)
		if p.FEN() != before {
			t.Fatalf("%s: unmake mismatch:\n%s\n%s", tc.fen, before, p.FEN())
		}
		if p.Hash != beforeHash {
			t.Fatalf("%s: hash not restored", tc.fen)
		}
	}
}

// Every Chess960 starting position must allow at least the make/unmake cycle
// of any generated castling move without corrupting the board.
func TestChess960AllStartsCastleIntegrity(t *testing.T) {
	for id := 0; id < 960; id++ {
		p := Chess960StartPosition(id)
		// Clear pawns so castling paths are open more often; keep it legal.
		for f := 0; f < 8; f++ {
			p.Board[squareAt(f, 1)] = Empty
			p.Board[squareAt(f, 6)] = Empty
		}
		p.Hash = p.ComputeHash()
		for _, m := range GenerateLegalMoves(&p) {
			if !m.Flags.Has(FlagCastleK) && !m.Flags.Has(FlagCastleQ) {
				continue
			}
			before := p.FEN()
			u := MakeMove(&p, m)
			mover := p.STM.Opponent()
			ks := p.KingSq[colorIndex(mover)]
			if p.Board[ks] != makePiece(King, mover) {
				t.Fatalf("SP-ID %d: king erased by castle %s", id, m.name())
			}
			if p.Hash != p.ComputeHash() {
				t.Fatalf("SP-ID %d: hash mismatch after castle %s", id, m.name())
			}
			UnmakeMove(&p, m, u)
			if p.FEN() != before {
				t.Fatalf("SP-ID %d: unmake mismatch after %s", id, m.name())
			}
		}
	}
}
