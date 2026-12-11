package chess

import "testing"

func TestChess960BackRankSPID(t *testing.T) {
	seen := map[[8]Piece]bool{}
	for id := 0; id < 960; id++ {
		back := Chess960BackRank(id)
		if seen[back] {
			t.Fatalf("duplicate back rank for SP-ID %d", id)
		}
		seen[back] = true
		kings, rooks, bishops := 0, 0, 0
		darkBishops, lightBishops := 0, 0
		for f, pc := range back {
			switch pieceType(pc) {
			case King:
				kings++
			case Rook:
				rooks++
			case Bishop:
				bishops++
				if f%2 == 0 {
					lightBishops++
				} else {
					darkBishops++
				}
			}
		}
		if kings != 1 || rooks != 2 || bishops != 2 || darkBishops != 1 || lightBishops != 1 {
			t.Fatalf("SP-ID %d invalid piece counts: k=%d r=%d b=%d dark=%d light=%d", id, kings, rooks, bishops, darkBishops, lightBishops)
		}
		if SPIDFromBackRank(back) != id {
			t.Fatalf("SP-ID round trip failed for %d -> %d", id, SPIDFromBackRank(back))
		}
	}
}

func TestChess960StartFENRoundTrip(t *testing.T) {
	p := Chess960StartPosition(0)
	fen := p.FEN()
	q, err := FromFEN(fen)
	if err != nil {
		t.Fatalf("round-trip FEN rejected: %v (%s)", err, fen)
	}
	if !q.IsChess960() {
		t.Fatal("parsed position not marked chess960")
	}
	if q.FEN() != fen {
		t.Fatalf("FEN mismatch:\n%s\n%s", fen, q.FEN())
	}
	if q.Hash != p.Hash {
		t.Fatalf("hash mismatch after FEN round trip: %x vs %x", p.Hash, q.Hash)
	}
}

func TestChess960RookAndKingMoveClearRights(t *testing.T) {
	// King on g1 (off e1) with rooks on a1 and h1.
	p, err := FromFEN("r3k2r/8/8/8/8/8/8/R4K1R w HAha - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	// Move the king from f1 to f2; both white rights must be cleared.
	mv, ok := findMoveByUCI(&p, "f1f2")
	if !ok {
		t.Fatal("g1g2 not legal")
	}
	MakeMove(&p, mv)
	if p.Castling&(CastleWK|CastleWQ) != 0 {
		t.Fatalf("king move off e1 did not clear rights: %b", p.Castling)
	}

	// Rook on h1 ( kingside) moving clears only the kingside right.
	q, err := FromFEN("r3k2r/8/8/8/8/8/8/R4K1R w HAha - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	rm, ok := findMoveByUCI(&q, "h1h2")
	if !ok {
		t.Fatal("h1h2 not legal")
	}
	MakeMove(&q, rm)
	if q.Castling&CastleWK != 0 || q.Castling&CastleWQ == 0 {
		t.Fatalf("rook move cleared wrong rights: %b", q.Castling)
	}
}

func TestSingleShredderLetterRoundTrip(t *testing.T) {
	// Kingside rook on h-file with king on e1: 'H' must mean kingside.
	p, err := FromFEN("4k3/8/8/8/8/8/8/4K2R w H - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	if p.Castling&CastleWK == 0 || p.Castling&CastleWQ != 0 {
		t.Fatalf("single letter mis-assigned: %b", p.Castling)
	}
	if !p.IsChess960() {
		t.Fatal("not chess960")
	}
	q, err := FromFEN(p.FEN())
	if err != nil {
		t.Fatalf("round trip failed: %v (%s)", err, p.FEN())
	}
	if q.FEN() != p.FEN() || q.Hash != p.Hash {
		t.Fatalf("round-trip mismatch: %s / %s", p.FEN(), q.FEN())
	}

	// Queenside only: rook on a-file, king on e1 -> 'A'.
	r, err := FromFEN("4k3/8/8/8/8/8/8/R3K3 w A - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	if r.Castling&CastleWQ == 0 || r.Castling&CastleWK != 0 {
		t.Fatalf("queenside letter mis-assigned: %b", r.Castling)
	}
}

func TestChess960RookOnlyCastleMakeUnmake(t *testing.T) {
	// King already on g1, rook on f1: kingside castle has king (From==To)
	// on g1 and rook from f1 to f1 (From==To for the rook).
	p, err := FromFEN("4k3/8/8/8/8/8/8/5K1R w H - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	mv, ok := findMoveByUCI(&p, "g1g1")
	if !ok {
		castleFound := false
		for _, m := range GenerateLegalMoves(&p) {
			if m.Flags.Has(FlagCastleK) {
				mv, castleFound = m, true
			}
		}
		if !castleFound {
			t.Fatal("no kingside castle available")
		}
	}
	before := p.FEN()
	u := MakeMove(&p, mv)
	if p.Board[squareAt(6, 0)] != WK {
		t.Fatal("king was erased by rook-only castle")
	}
	UnmakeMove(&p, mv, u)
	if p.FEN() != before {
		t.Fatalf("unmake mismatch: %s vs %s", before, p.FEN())
	}
}

func TestCastlingHashDistinguishesRookFiles(t *testing.T) {
	a, err := FromFEN("r3k2r/8/8/8/8/8/8/R3K2R w HAha - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	b, err := FromFEN("r3k2r/8/8/8/8/8/8/2R1K2R w CHha - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	if a.Hash == b.Hash {
		t.Fatal("different rook files produced identical hash")
	}
}

func TestChess960Castling(t *testing.T) {
	p, err := FromFEN("r3k2r/8/8/8/8/8/8/R3K2R w HAha - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	moves := GenerateLegalMoves(&p)
	castles := 0
	for _, m := range moves {
		if m.Flags.Has(FlagCastleK) || m.Flags.Has(FlagCastleQ) {
			castles++
			u := MakeMove(&p, m)
			if m.Flags.Has(FlagCastleK) {
				if p.Board[squareAt(6, 0)] != WK || p.Board[squareAt(5, 0)] != WR {
					t.Fatalf("kingside castle placed pieces incorrectly")
				}
			} else {
				if p.Board[squareAt(2, 0)] != WK || p.Board[squareAt(3, 0)] != WR {
					t.Fatalf("queenside castle placed pieces incorrectly")
				}
			}
			UnmakeMove(&p, m, u)
			if p.FEN() != "r3k2r/8/8/8/8/8/8/R3K2R w HAha - 0 1" {
				t.Fatalf("unmake did not restore position: %s", p.FEN())
			}
		}
	}
	if castles == 0 {
		t.Fatal("expected castling moves")
	}
}

func TestVariantAliasesCanonicalize(t *testing.T) {
	cases := map[string]string{
		"": "standard", "normal": "standard",
		"koth": "koth", "king-of-the-hill": "koth", "KINGOFTHEHILL": "koth",
		"giveaway": "antichess", "three_check": "threecheck",
		"fischer random": "chess960", "crazy-house": "crazyhouse",
	}
	for raw, want := range cases {
		if got := NormalizeVariant(raw); got != want {
			t.Errorf("NormalizeVariant(%q) = %q, want %q", raw, got, want)
		}
		if !IsVariantValid(raw) && raw != "" {
			t.Errorf("IsVariantValid(%q) = false", raw)
		}
	}
	if IsVariantValid("custom:10x8") || NormalizeVariant("custom:10x8") != "standard" {
		t.Fatal("unknown custom variant accepted")
	}
}
