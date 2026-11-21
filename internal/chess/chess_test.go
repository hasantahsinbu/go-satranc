package chess

import (
	"strings"
	"testing"
)

func perft(p *Position, depth int) uint64 {
	if depth == 0 {
		return 1
	}
	moves := GenerateLegalMoves(p)
	if depth == 1 {
		return uint64(len(moves))
	}
	var n uint64
	for _, m := range moves {
		u := MakeMove(p, m)
		n += perft(p, depth-1)
		UnmakeMove(p, m, u)
	}
	return n
}

func TestPerftStartPosition(t *testing.T) {
	p := NewGame()
	want := []uint64{20, 400, 8902, 197281}
	for d, expected := range want {
		got := perft(&p, d+1)
		if got != expected {
			t.Fatalf("perft depth %d: got %d want %d", d+1, got, expected)
		}
	}
}

func hashWalk(p *Position, depth int, t *testing.T) {
	t.Helper()
	if want := computeHash(p); p.Hash != want {
		t.Fatalf("incremental hash %x != recomputed %x for %s", p.Hash, want, p.FEN())
	}
	if depth == 0 {
		return
	}
	for _, m := range GenerateLegalMoves(p) {
		u := MakeMove(p, m)
		hashWalk(p, depth-1, t)
		UnmakeMove(p, m, u)
	}
}

func TestIncrementalHashMatchesFullHash(t *testing.T) {
	p := NewGame()
	hashWalk(&p, 3, t)
	special, err := FromFEN("r3k2r/P1pp1p2/8/3pP3/8/8/8/R3K2R w KQkq d6 0 1")
	if err != nil {
		t.Fatal(err)
	}
	hashWalk(&special, 2, t)
}

func TestMakeUnmakeRestoresFEN(t *testing.T) {
	p := NewGame()
	before := p.FEN()
	for _, m := range GenerateLegalMoves(&p) {
		u := MakeMove(&p, m)
		UnmakeMove(&p, m, u)
		if p.FEN() != before {
			t.Fatalf("FEN changed after unmake of %s: %s", m.name(), p.FEN())
		}
	}
}

func TestCastling(t *testing.T) {
	p, err := FromFEN("r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	var found int
	for _, m := range GenerateLegalMoves(&p) {
		if m.Flags.Has(FlagCastleK) && m.name() == "e1g1" {
			found++
			u := MakeMove(&p, m)
			if p.Board[squareAt(5, 0)] != WR || p.Board[squareAt(7, 0)] != Empty {
				t.Fatal("kingside castling did not move the rook")
			}
			UnmakeMove(&p, m, u)
			if p.Board[squareAt(7, 0)] != WR {
				t.Fatal("rook not restored after castling unmake")
			}
		}
	}
	if found != 1 {
		t.Fatalf("expected one O-O move, got %d", found)
	}
}

func TestEnPassant(t *testing.T) {
	p, err := FromFEN("8/8/8/3pP3/8/8/8/K6k w - d6 0 1")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range GenerateLegalMoves(&p) {
		if m.Flags.Has(FlagEnPassant) && m.name() == "e5d6" {
			found = true
			u := MakeMove(&p, m)
			if p.Board[squareAt(3, 4)] != Empty {
				t.Fatal("captured pawn still on board after en passant")
			}
			UnmakeMove(&p, m, u)
			if p.Board[squareAt(3, 4)] != BP {
				t.Fatal("pawn not restored after en passant unmake")
			}
		}
	}
	if !found {
		t.Fatal("en passant move not generated")
	}
}

func TestPromotion(t *testing.T) {
	p, err := FromFEN("8/P7/8/8/8/8/8/K6k w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	var promos int
	for _, m := range GenerateLegalMoves(&p) {
		if m.Flags.Has(FlagPromotion) {
			promos++
		}
	}
	if promos != 4 {
		t.Fatalf("expected 4 promotion moves, got %d", promos)
	}
}

func TestSANAndPGN(t *testing.T) {
	p := NewGame()
	m := Move{From: squareAt(4, 1), To: squareAt(4, 3)}
	san := MoveToSAN(&p, m)
	if san != "e4" {
		t.Fatalf("SAN for e2e4: got %q", san)
	}
	pgn := ExportPGN(PGNInfo{White: "Human", Black: "Engine", Result: "1-0", Moves: []string{"e4", "e5", "Nf3"}})
	if !strings.Contains(pgn, "1. e4 e5 2. Nf3") {
		t.Fatalf("unexpected PGN: %s", pgn)
	}
}

func TestCheckmateAndStalemate(t *testing.T) {
	mate, _ := FromFEN("7k/6Q1/6K1/8/8/8/8/8 b - - 0 1")
	if !InCheck(&mate) || !mate.NoLegalMoves() {
		t.Fatal("expected checkmate position")
	}
	stale, _ := FromFEN("7k/5Q2/6K1/8/8/8/8/8 b - - 0 1")
	if InCheck(&stale) || !stale.NoLegalMoves() {
		t.Fatal("expected stalemate position")
	}
}
