package chess

import (
	"math/rand"
	"testing"
)

// MINIPRO-1 rule tests. Existing coverage in chess_test.go / perft_test.go
// (TestCastling, TestEnPassant, TestPromotion, TestCheckmateAndStalemate,
// TestChessEdgeCases with castling-out-of-check, castling-through-check,
// horizontal en-passant pin and the pinned knight) is not repeated here
// except where a named subtest below makes the MINIPRO-1 requirement
// explicit; these tests fill the remaining gaps: castling destination /
// occupancy / rights loss, vertical + horizontal en-passant pins, capture
// and mating promotions, double check, pin-line movement, king adjacency,
// insufficient material (dead and live), repetition identity and the
// threefold/fivefold and 50/75-move thresholds, plus deep make/unmake and
// Zobrist invariants.

func miniproMustFEN(t *testing.T, fen string) Position {
	t.Helper()
	p, err := FromFEN(fen)
	if err != nil {
		t.Fatalf("FromFEN(%q): %v", fen, err)
	}
	return p
}

// miniproFindMove finds a legal move; promo must be Empty for non-promotion
// moves or the exact promoted piece type.
func miniproFindMove(p *Position, from, to string, promo Piece) (Move, bool) {
	f, tt := ParseSquare(from), ParseSquare(to)
	for _, m := range GenerateLegalMoves(p) {
		if m.From == f && m.To == tt && m.Promo == promo {
			return m, true
		}
	}
	return Move{}, false
}

func miniproMustMove(t *testing.T, p *Position, from, to string, promo Piece) Move {
	t.Helper()
	m, ok := miniproFindMove(p, from, to, promo)
	if !ok {
		t.Fatalf("no legal move %s%s (promo %d) in %s", from, to, promo, p.FEN())
	}
	return m
}

// miniproPlay applies a UCI move such as "e2e4" or "e7e8q".
func miniproPlay(t *testing.T, p *Position, uci string) Move {
	t.Helper()
	if len(uci) < 4 {
		t.Fatalf("bad UCI %q", uci)
	}
	promo := Empty
	if len(uci) == 5 {
		switch uci[4] {
		case 'q':
			promo = Queen
		case 'r':
			promo = Rook
		case 'b':
			promo = Bishop
		case 'n':
			promo = Knight
		default:
			t.Fatalf("bad UCI promo %q", uci)
		}
	}
	m := miniproMustMove(t, p, uci[:2], uci[2:4], promo)
	MakeMove(p, m)
	return m
}

func miniproHasCastle(p *Position, flag MoveFlag) bool {
	for _, m := range GenerateLegalMoves(p) {
		if m.Flags.Has(flag) {
			return true
		}
	}
	return false
}

func miniproTargets(p *Position, from string) map[string]bool {
	out := map[string]bool{}
	for _, m := range GenerateLegalMoves(p) {
		if m.From == ParseSquare(from) {
			out[SquareName(m.To)] = true
		}
	}
	return out
}

func miniproAssertSamePosition(t *testing.T, before, after Position, context string) {
	t.Helper()
	if before != after {
		t.Fatalf("%s: position not restored\nbefore: %s (hash %x)\n after: %s (hash %x)",
			context, before.FEN(), before.Hash, after.FEN(), after.Hash)
	}
}

// ---------------------------------------------------------------- castling

func TestMinipro1CastlingRules(t *testing.T) {
	t.Run("destination square attacked forbids castling but other side remains", func(t *testing.T) {
		// Black rook on g8 attacks g1 (the O-O destination) down the open
		// g-file; e1/f1 are safe and Queenside is unaffected. The black
		// king sits on e8 (not a8) so Ra1 does not give check along the
		// a-file, keeping the FEN legal with White to move.
		p := miniproMustFEN(t, "4k1r1/8/8/8/8/8/8/R3K2R w KQ - 0 1")
		if InCheck(&p) {
			t.Fatal("white must not be in check in this fixture")
		}
		if miniproHasCastle(&p, FlagCastleK) {
			t.Fatal("O-O generated although destination g1 is attacked")
		}
		if !miniproHasCastle(&p, FlagCastleQ) {
			t.Fatal("legal O-O-O was not generated")
		}
	})

	t.Run("occupied transit or destination squares forbid castling", func(t *testing.T) {
		// Bishop on f1 blocks the kingside transit squares.
		p := miniproMustFEN(t, "4k3/8/8/8/8/8/8/R3KB1R w KQ - 0 1")
		if miniproHasCastle(&p, FlagCastleK) {
			t.Fatal("O-O generated through occupied f1")
		}
		if !miniproHasCastle(&p, FlagCastleQ) {
			t.Fatal("legal O-O-O was not generated")
		}
		// Knight on g1 occupies the kingside destination itself.
		p = miniproMustFEN(t, "4k3/8/8/8/8/8/8/R3K1NR w KQ - 0 1")
		if miniproHasCastle(&p, FlagCastleK) {
			t.Fatal("O-O generated onto occupied g1")
		}
		if !miniproHasCastle(&p, FlagCastleQ) {
			t.Fatal("legal O-O-O was not generated")
		}
	})

	t.Run("king move loses both castling rights for that side only", func(t *testing.T) {
		p := miniproMustFEN(t, "r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1")
		miniproPlay(t, &p, "e1e2")
		if p.Castling&CastleWK != 0 || p.Castling&CastleWQ != 0 {
			t.Fatalf("white rights survive Ke2: castling=%08b", p.Castling)
		}
		if p.Castling&CastleBK == 0 || p.Castling&CastleBQ == 0 {
			t.Fatalf("black rights wrongly cleared by white king move: castling=%08b", p.Castling)
		}
	})

	t.Run("rook move loses only its own side's right", func(t *testing.T) {
		base := "r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1"
		p := miniproMustFEN(t, base)
		miniproPlay(t, &p, "h1h2")
		if p.Castling&CastleWK != 0 {
			t.Fatal("WK right survives Rh1-h2")
		}
		if p.Castling&CastleWQ == 0 {
			t.Fatal("WQ right wrongly cleared by Rh1-h2")
		}
		p = miniproMustFEN(t, base)
		miniproPlay(t, &p, "a1a2")
		if p.Castling&CastleWQ != 0 {
			t.Fatal("WQ right survives Ra1-a2")
		}
		if p.Castling&CastleWK == 0 {
			t.Fatal("WK right wrongly cleared by Ra1-a2")
		}
	})

	t.Run("capturing a rook removes the opponent's right on that side", func(t *testing.T) {
		p := miniproMustFEN(t, "r3k2r/8/8/8/8/8/8/R3K2R b KQkq - 0 1")
		miniproPlay(t, &p, "a8a1") // ...Rxa1
		if p.Board[squareAt(0, 0)] != BR {
			t.Fatalf("black rook not on a1 after capture: %s", p.FEN())
		}
		if p.Castling&CastleWQ != 0 {
			t.Fatalf("white queenside right survives rook capture on a1: castling=%08b", p.Castling)
		}
		if p.Castling&CastleWK == 0 {
			t.Fatal("white kingside right wrongly cleared by Rxa1")
		}
	})

	t.Run("castling itself clears castling rights and moves the rook", func(t *testing.T) {
		p := miniproMustFEN(t, "r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1")
		miniproPlay(t, &p, "e1g1")
		if p.Board[squareAt(6, 0)] != WK || p.Board[squareAt(5, 0)] != WR {
			t.Fatalf("O-O placement wrong: %s", p.FEN())
		}
		if p.Castling&CastleWK != 0 || p.Castling&CastleWQ != 0 {
			t.Fatalf("white rights survive castling: castling=%08b", p.Castling)
		}
	})
}

// -------------------------------------------------------------- en passant

func TestMinipro1EnPassantRules(t *testing.T) {
	t.Run("only immediately after the double push", func(t *testing.T) {
		p := NewGame()
		for _, uci := range []string{"e2e4", "a7a6", "e4e5", "d7d5"} {
			miniproPlay(t, &p, uci)
		}
		if p.EP != ParseSquare("d6") {
			t.Fatalf("EP square after ...d7d5 = %s, want d6 (fen %s)", SquareName(p.EP), p.FEN())
		}
		ep := miniproMustMove(t, &p, "e5", "d6", Empty)
		if !ep.Flags.Has(FlagEnPassant) {
			t.Fatalf("e5d6 not flagged en passant: flags=%d", ep.Flags)
		}
		// Immediate capture removes the pawn that double-pushed.
		q := p
		MakeMove(&q, ep)
		if q.Board[squareAt(3, 4)] != Empty || q.Board[squareAt(3, 5)] != WP {
			t.Fatalf("EP capture board wrong after exd6 e.p.: %s", q.FEN())
		}
		// Any other move spends the right for good.
		r := p
		miniproPlay(t, &r, "g1f3")
		if r.EP.valid() {
			t.Fatalf("EP square survives a non-EP move: %s", r.FEN())
		}
		if _, ok := miniproFindMove(&r, "e5", "d6", Empty); ok {
			t.Fatal("en-passant capture still generated one move too late")
		}
	})

	t.Run("vertical pin forbids en passant and pawn stays on the pin line", func(t *testing.T) {
		// White pawn e5 shields Ke1 from Re8 along the e-file; exd6 e.p.
		// would leave the file, so it is illegal, while e5-e6 keeps the
		// shield and is legal.
		p := miniproMustFEN(t, "4r2k/8/8/3pP3/8/8/8/4K3 w - d6 0 1")
		if _, ok := miniproFindMove(&p, "e5", "d6", Empty); ok {
			t.Fatal("en-passant capture generated despite vertical pin")
		}
		if _, ok := miniproFindMove(&p, "e5", "e6", Empty); !ok {
			t.Fatal("pawn push along the pin line wrongly forbidden")
		}
	})

	t.Run("horizontal pin forbids en passant", func(t *testing.T) {
		// Ka5, pawns d5(black)/e5(white) and black rook h5 share rank 5:
		// exd6 e.p. removes both pawns from the rank, exposing the king.
		p := miniproMustFEN(t, "8/8/8/K2pP2r/8/8/8/7k w - d6 0 1")
		for _, m := range GenerateLegalMoves(&p) {
			if m.Flags.Has(FlagEnPassant) {
				t.Fatalf("horizontal-pin en-passant %s generated", m.name())
			}
		}
	})

	t.Run("en passant can resolve check by capturing the checking pawn", func(t *testing.T) {
		// Black pawn just played d7-d5+, checking Ke4; exd6 e.p. removes
		// the checking pawn itself.
		p := miniproMustFEN(t, "k7/8/8/3pP3/4K3/8/8/8 w - d6 0 1")
		if !InCheck(&p) {
			t.Fatal("fixture: white king must be in check from the d5 pawn")
		}
		ep := miniproMustMove(t, &p, "e5", "d6", Empty)
		MakeMove(&p, ep)
		if p.Board[squareAt(3, 4)] != Empty {
			t.Fatalf("checking pawn survived the EP capture: %s", p.FEN())
		}
	})
}

// -------------------------------------------------------------- promotion

func TestMinipro1PromotionRules(t *testing.T) {
	t.Run("capture promotion to all four pieces", func(t *testing.T) {
		p := miniproMustFEN(t, "r3k3/1P6/8/8/8/8/8/4K3 w - - 0 1")
		for _, promo := range []Piece{Queen, Rook, Bishop, Knight} {
			m := miniproMustMove(t, &p, "b7", "a8", promo)
			if !m.Flags.Has(FlagPromotion) || !m.Flags.Has(FlagCapture) {
				t.Fatalf("bxa8 promo %d flags=%d, want promotion+capture", promo, m.Flags)
			}
		}
	})

	t.Run("promotion to queen gives check", func(t *testing.T) {
		p := miniproMustFEN(t, "4k3/P7/8/8/8/8/8/4K3 w - - 0 1")
		miniproPlay(t, &p, "a7a8q")
		if p.Board[squareAt(0, 7)] != WQ {
			t.Fatalf("promoted queen not on a8: %s", p.FEN())
		}
		if !InCheck(&p) {
			t.Fatalf("a8=Q does not check the black king: %s", p.FEN())
		}
	})

	t.Run("only queen promotion mates in the promotion-mate fixture", func(t *testing.T) {
		// g7-g8=Q#: Qg8 checks Kh7 along the diagonal/rank and is protected
		// by Kf7; Be3 covers h6. g8=R is stalemate (no check, no moves),
		// g8=B+ lets Kh8 out, g8=N does not even check.
		base := miniproMustFEN(t, "8/5KPk/8/8/8/4B3/8/8 w - - 0 1")
		cases := []struct {
			uci     string
			check   bool
			noMoves bool
		}{
			{"g7g8q", true, true},
			{"g7g8r", false, true},
			{"g7g8b", true, false},
			{"g7g8n", false, false},
		}
		for _, tc := range cases {
			p := base
			miniproPlay(t, &p, tc.uci)
			if got := InCheck(&p); got != tc.check {
				t.Fatalf("%s: InCheck=%v want %v (%s)", tc.uci, got, tc.check, p.FEN())
			}
			if got := p.NoLegalMoves(); got != tc.noMoves {
				t.Fatalf("%s: NoLegalMoves=%v want %v (%s)", tc.uci, got, tc.noMoves, p.FEN())
			}
		}
	})
}

// ------------------------------------------------------- check / pin rules

func TestMinipro1CheckRules(t *testing.T) {
	t.Run("double check leaves only king moves", func(t *testing.T) {
		// Qe8+ down the e-file and Bb4+ on the b4-e1 diagonal simultaneously.
		p := miniproMustFEN(t, "4q1k1/8/8/8/1b6/8/8/4K2R w K - 0 1")
		if !InCheck(&p) {
			t.Fatal("fixture: white must be in double check")
		}
		moves := GenerateLegalMoves(&p)
		if len(moves) == 0 {
			t.Fatal("king has no escape in double-check fixture")
		}
		for _, m := range moves {
			if m.From != ParseSquare("e1") {
				t.Fatalf("non-king move %s generated under double check", m.name())
			}
		}
	})

	t.Run("pinned rook moves only along the pin line", func(t *testing.T) {
		p := miniproMustFEN(t, "4r1k1/8/8/8/8/8/4R3/4K3 w - - 0 1")
		got := miniproTargets(&p, "e2")
		want := map[string]bool{"e3": true, "e4": true, "e5": true, "e6": true, "e7": true, "e8": true}
		if len(got) != len(want) {
			t.Fatalf("pinned rook targets = %v, want along e-file %v", got, want)
		}
		for sq := range want {
			if !got[sq] {
				t.Fatalf("pinned rook missing on-line target %s (got %v)", sq, got)
			}
		}
	})

	t.Run("king cannot move into an attacked square", func(t *testing.T) {
		p := miniproMustFEN(t, "4r1k1/8/8/8/8/8/8/4K3 w - - 0 1")
		got := miniproTargets(&p, "e1")
		if got["e2"] {
			t.Fatal("king move Ke2 into the rook-attacked e-file generated")
		}
		for _, sq := range []string{"d1", "f1", "d2", "f2"} {
			if !got[sq] {
				t.Fatalf("safe king target %s missing (got %v)", sq, got)
			}
		}
	})

	t.Run("kings cannot stand adjacent", func(t *testing.T) {
		p := miniproMustFEN(t, "8/8/4k3/8/4K3/8/8/8 w - - 0 1")
		got := miniproTargets(&p, "e4")
		for _, sq := range []string{"d5", "e5", "f5"} {
			if got[sq] {
				t.Fatalf("king moved adjacent to the enemy king (%s)", sq)
			}
		}
		for _, sq := range []string{"e3", "d3", "f4"} {
			if !got[sq] {
				t.Fatalf("safe king target %s missing (got %v)", sq, got)
			}
		}
	})
}

// ------------------------------------------------------------ game endings

func TestMinipro1GameEndRules(t *testing.T) {
	t.Run("fools mate by move sequence", func(t *testing.T) {
		// 1.f3 e5 2.g4 Qh4#
		p := NewGame()
		var mate Move
		for _, uci := range []string{"f2f3", "e7e5", "g2g4", "d8h4"} {
			m := miniproMustMove(t, &p, uci[:2], uci[2:4], Empty)
			if uci == "d8h4" {
				mate = m
				if san := MoveToSAN(&p, m); san != "Qh4#" {
					t.Fatalf("fool's mate SAN = %q, want Qh4#", san)
				}
			}
			MakeMove(&p, m)
		}
		_ = mate
		if !InCheck(&p) {
			t.Fatalf("side to move not in check after Qh4: %s", p.FEN())
		}
		if !p.NoLegalMoves() {
			t.Fatalf("checkmate position still has legal moves: %s", p.FEN())
		}
	})

	t.Run("stalemate is moveless without check", func(t *testing.T) {
		p := miniproMustFEN(t, "7k/5Q2/6K1/8/8/8/8/8 b - - 0 1")
		if InCheck(&p) {
			t.Fatal("stalemate fixture: side to move wrongly in check")
		}
		if !p.NoLegalMoves() {
			t.Fatalf("stalemate fixture still has legal moves: %s", p.FEN())
		}
	})

	t.Run("insufficient material dead positions", func(t *testing.T) {
		cases := []struct{ name, fen string }{
			{"K-K", "8/8/4k3/8/8/4K3/8/8 w - - 0 1"},
			{"K+B-K", "8/8/4k3/8/8/4KB2/8/8 w - - 0 1"},
			{"K+N-K", "8/8/4k3/8/8/4KN2/8/8 w - - 0 1"},
			// Both bishops on even-parity squares (Be3, Bf8): one colour only.
			{"K+B-K+B same-colour bishops", "5b1k/8/8/8/8/4B3/8/K7 w - - 0 1"},
			// Both white bishops on even squares (Be3, Bc1).
			{"K+B+B-K same-colour bishops", "4k3/8/8/8/8/4B3/8/K1B5 w - - 0 1"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				p := miniproMustFEN(t, tc.fen)
				if !InsufficientMaterial(&p) {
					t.Fatalf("%s: InsufficientMaterial=false, want dead (%s)", tc.name, tc.fen)
				}
			})
		}
	})

	t.Run("insufficient material live positions are not automatic draws", func(t *testing.T) {
		cases := []struct{ name, fen string }{
			// Mate is reachable with a cooperating opponent, so neither is
			// an automatic dead position under the FIDE dead-position rule.
			{"K+N+N-K", "8/8/4k3/8/8/4KNN1/8/8 w - - 0 1"},
			{"K+B-K+N", "8/4k1n1/8/8/8/4KB2/8/8 w - - 0 1"},
			{"K+N-K+N", "8/4k1n1/8/8/8/4KN2/8/8 w - - 0 1"},
			// Bishops on opposite square colours (Be3 even, Bg8 odd).
			{"K+B-K+B opposite-colour bishops", "6bk/8/8/8/8/4B3/8/K7 w - - 0 1"},
			// Two white bishops covering both colours (Be3 even, Bf3 odd).
			{"K+B+B-K opposite-colour bishops", "4k3/8/8/8/8/4BB2/8/K7 w - - 0 1"},
			{"K+Q-K", "8/8/4k3/8/8/4KQ2/8/8 w - - 0 1"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				p := miniproMustFEN(t, tc.fen)
				if InsufficientMaterial(&p) {
					t.Fatalf("%s: InsufficientMaterial=true, want live (%s)", tc.name, tc.fen)
				}
			})
		}
	})
}

// ------------------------------------------- repetition identity & thresholds

func TestMinipro1RepetitionAndDrawThresholds(t *testing.T) {
	t.Run("hash identity includes side castling and legal EP only", func(t *testing.T) {
		cases := []struct {
			name string
			a, b string
			same bool // whether the hashes (repetition identities) must match
		}{
			{
				"legal EP square distinguishes the position",
				"8/8/8/3pP3/8/8/8/K6k w - d6 0 1",
				"8/8/8/3pP3/8/8/8/K6k w - - 0 1",
				false,
			},
			{
				"EP square with no capturing pawn is identical",
				"rnbqkbnr/pppppppp/8/8/4P3/8/PPPP1PPP/RNBQKBNR b KQkq e3 0 1",
				"rnbqkbnr/pppppppp/8/8/4P3/8/PPPP1PPP/RNBQKBNR b KQkq - 0 1",
				true,
			},
			{
				"pin-illegal EP square is identical",
				"8/8/8/K2pP2r/8/8/8/7k w - d6 0 1",
				"8/8/8/K2pP2r/8/8/8/7k w - - 0 1",
				true,
			},
			{
				"castling rights distinguish the position",
				"r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1",
				"r3k2r/8/8/8/8/8/8/R3K2R w Kkq - 0 1",
				false,
			},
			{
				"side to move distinguishes the position",
				"r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1",
				"r3k2r/8/8/8/8/8/8/R3K2R b KQkq - 0 1",
				false,
			},
		}
		for _, tc := range cases {
			a := miniproMustFEN(t, tc.a)
			b := miniproMustFEN(t, tc.b)
			if same := a.Hash == b.Hash; same != tc.same {
				t.Fatalf("%s: hash equal=%v, want %v (%x vs %x)", tc.name, same, tc.same, a.Hash, b.Hash)
			}
		}
	})

	t.Run("knight shuffle reaches threefold claimable then fivefold automatic", func(t *testing.T) {
		p := NewGame()
		occurrences := map[uint64]int{p.Hash: 1}
		cycle := []string{"g1f3", "g8f6", "f3g1", "f6g8"}
		initialHash := p.Hash
		for ply := 1; ply <= 16; ply++ {
			miniproPlay(t, &p, cycle[(ply-1)%4])
			occurrences[p.Hash]++
			if ply%4 == 0 && p.Hash != initialHash {
				t.Fatalf("ply %d: position did not repeat after knight shuffle (%s)", ply, p.FEN())
			}
			switch ply {
			case 4:
				if n := occurrences[p.Hash]; n != 2 || ClaimableThreefold(n) {
					t.Fatalf("ply 4: occurrences=%d must not be claimable yet", n)
				}
			case 8:
				if n := occurrences[p.Hash]; n != 3 || !ClaimableThreefold(n) || AutomaticFivefold(n) {
					t.Fatalf("ply 8: occurrences=%d must be claimable threefold, not automatic", n)
				}
			case 12:
				if n := occurrences[p.Hash]; n != 4 || AutomaticFivefold(n) {
					t.Fatalf("ply 12: occurrences=%d must not be automatic fivefold yet", n)
				}
			case 16:
				if n := occurrences[p.Hash]; n != 5 || !AutomaticFivefold(n) {
					t.Fatalf("ply 16: occurrences=%d must be automatic fivefold", n)
				}
			}
		}
	})

	t.Run("fifty-move claimable at 100 plies and seventy-five automatic at 150", func(t *testing.T) {
		p := NewGame()
		for half, want := range map[int]bool{0: false, 99: false, 100: true, 149: true} {
			p.Halfmove = half
			if got := ClaimableFiftyMove(&p); got != want {
				t.Fatalf("halfmove=%d ClaimableFiftyMove=%v want %v", half, got, want)
			}
		}
		if SeventyFiveMovePlies != 150 {
			t.Fatalf("SeventyFiveMovePlies=%d, want 150 plies (75 moves)", SeventyFiveMovePlies)
		}
		// The automatic 75-move rule itself is enforced by the server game
		// ending check (internal/server game.go: halfmove >= 150, checked
		// after mate/stalemate so a mating final move still wins); the
		// chess-package contract is the threshold constant pinned here.
		p.Halfmove = 149
		if p.Halfmove >= SeventyFiveMovePlies {
			t.Fatal("149 plies wrongly reaches the 75-move threshold")
		}
		p.Halfmove = 150
		if p.Halfmove < SeventyFiveMovePlies {
			t.Fatal("150 plies fails to reach the 75-move threshold")
		}
		// Threshold constants must stay consistent with each other.
		if FiftyMoveClaimPlies*3 != SeventyFiveMovePlies*2 {
			t.Fatalf("50/75 constants inconsistent: %d vs %d", FiftyMoveClaimPlies, SeventyFiveMovePlies)
		}
	})
}

// ------------------------------------------------------- make/unmake invariant

func miniproWalkInvariant(t *testing.T, p *Position, depth int) {
	t.Helper()
	if p.Hash != computeHash(p) {
		t.Fatalf("hash drift at %s: incremental %x != recomputed %x", p.FEN(), p.Hash, computeHash(p))
	}
	if depth == 0 {
		return
	}
	for _, m := range GenerateLegalMoves(p) {
		before := *p
		u := MakeMove(p, m)
		if p.Hash != computeHash(p) {
			t.Fatalf("after %s: incremental %x != recomputed %x (%s)", m.name(), p.Hash, computeHash(p), p.FEN())
		}
		miniproWalkInvariant(t, p, depth-1)
		UnmakeMove(p, m, u)
		miniproAssertSamePosition(t, before, *p, "unmake of "+m.name())
	}
}

func TestMinipro1MakeUnmakeInvariant(t *testing.T) {
	cases := []struct{ name, fen string }{
		{"kiwipete", "r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1"},
		{"position3", "8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1"},
		{"position4", "r3k2r/Pppp1ppp/1b3nbN/nP6/BBP1P3/q4N2/Pp1P2PP/R2Q1RK1 w kq - 0 1"},
		{"position4-mirror", "r2q1rk1/pP1p2pp/Q4n2/bbp1p3/Np6/1B3NBn/pPPP1PPP/R3K2R b KQ - 0 1"},
		{"position5", "rnbq1k1r/pp1Pbppp/2p5/8/2B5/8/PPP1NnPP/RNBQK2R w KQ - 1 8"},
		{"castling-and-ep", "r3k2r/P1pp1p2/8/3pP3/8/8/8/R3K2R w KQkq d6 0 1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := miniproMustFEN(t, tc.fen)
			miniproWalkInvariant(t, &p, 3)
		})
	}
	t.Run("startpos depth 3", func(t *testing.T) {
		p := NewGame()
		miniproWalkInvariant(t, &p, 3)
	})
	t.Run("unmake restores rights after promotion capture and rook capture", func(t *testing.T) {
		// b7xa8 promotes by capturing the rook that carried black's
		// queenside castling right; unmake must restore pawn, rook and right.
		p := miniproMustFEN(t, "r3k3/1P6/8/8/8/8/8/4K3 w q - 0 1")
		before := p
		m := miniproMustMove(t, &p, "b7", "a8", Queen)
		u := MakeMove(&p, m)
		if p.Castling&CastleBQ != 0 {
			t.Fatal("black queenside right survives rook capture (forward direction)")
		}
		UnmakeMove(&p, m, u)
		miniproAssertSamePosition(t, before, p, "promotion-capture unmake")
	})
}

// ------------------------------------------------------------------ Zobrist

func TestMinipro1ZobristRandomGames(t *testing.T) {
	// Fixed seed: fully deterministic (no wall clock, no time.Sleep).
	rng := rand.New(rand.NewSource(20261211))
	templates := []Position{NewGame()}
	for _, fen := range []string{
		"r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1",
		"8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1",
		"r3k2r/Pppp1ppp/1b3nbN/nP6/BBP1P3/q4N2/Pp1P2PP/R2Q1RK1 w kq - 0 1",
		"rnbq1k1r/pp1Pbppp/2p5/8/2B5/8/PPP1NnPP/RNBQK2R w KQ - 1 8",
		"r4rk1/1pp1qppp/p1np1n2/2b1p1B1/2B1P1b1/P1NP1N2/1PP1QPPP/R4RK1 w - - 0 10",
	} {
		templates = append(templates, miniproMustFEN(t, fen))
	}
	// Full runs cover the required 1000 games; -short cuts the count (the
	// invariant itself is identical) to keep phone runs to a few seconds.
	games := 1000
	if testing.Short() {
		games = 200
	}
	const maxPlies = 250
	totalPlies := 0
	for g := 0; g < games; g++ {
		p := templates[g%len(templates)]
		if p.Hash != computeHash(&p) {
			t.Fatalf("game %d: template hash drift at %s", g, p.FEN())
		}
		for ply := 0; ply < maxPlies; ply++ {
			moves := GenerateLegalMoves(&p)
			if len(moves) == 0 {
				break
			}
			m := moves[rng.Intn(len(moves))]
			MakeMove(&p, m)
			totalPlies++
			if p.Hash != computeHash(&p) {
				t.Fatalf("game %d ply %d after %s: incremental %x != recomputed %x (%s)",
					g, ply, m.name(), p.Hash, computeHash(&p), p.FEN())
			}
		}
	}
	t.Logf("zobrist random games: %d games, %d plies, seed 20261211", games, totalPlies)
	if totalPlies == 0 {
		t.Fatal("random games made no moves")
	}
}
