package chess

import (
	"strings"
	"testing"
)

func TestCrazyhouseFENRoundTripAndPockets(t *testing.T) {
	fen := "4k3/8/8/8/8/8/8/4K3[Qnpp] w - - 0 1"
	p, err := FromFEN(fen)
	if err != nil {
		t.Fatal(err)
	}
	if !p.IsCrazyhouse() {
		t.Fatal("pocket FEN did not select crazyhouse")
	}
	if p.PocketCount(White, Queen) != 1 || p.PocketCount(Black, Pawn) != 2 || p.PocketCount(Black, Knight) != 1 {
		t.Fatalf("unexpected pockets: %+v", p.Pockets)
	}
	out := p.FEN()
	if !strings.Contains(out, "[Qnpp]") {
		t.Fatalf("FEN lost pockets: %s", out)
	}
	back, err := FromFEN(out)
	if err != nil || back.Hash != p.Hash {
		t.Fatalf("roundtrip hash mismatch: %v %x %x", err, p.Hash, back.Hash)
	}
}

func TestCrazyhouseCaptureAndPromotedRevert(t *testing.T) {
	p, err := FromFEN("4k3/8/8/8/8/8/4p3/4K3[N] w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	mv := DropMove(Knight, ParseSquare("d4"))
	u := MakeMove(&p, mv)
	if p.PocketCount(White, Knight) != 0 || p.Board[ParseSquare("d4")] != WN {
		t.Fatalf("drop failed: %s pockets=%v", p.FEN(), p.Pockets)
	}
	if p.Hash != p.ComputeHash() {
		t.Fatal("drop hash mismatch")
	}
	UnmakeMove(&p, mv, u)
	if p.Hash != p.ComputeHash() || p.PocketCount(White, Knight) != 1 {
		t.Fatal("drop unmake did not restore pocket/hash")
	}

	// A black king captures a promoted white queen; the pocket must receive a
	// pawn, not a queen.
	q, err := FromFEN("8/8/4k3/4Q3/8/8/8/K7[] b - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	q.Promoted[ParseSquare("e5")] = true
	q.Hash = q.ComputeHash()
	var capture Move
	for _, m := range GenerateLegalMoves(&q) {
		if m.From == ParseSquare("e6") && m.To == ParseSquare("e5") {
			capture = m
		}
	}
	if capture == (Move{}) {
		t.Fatal("expected Kxe5 capture")
	}
	u = MakeMove(&q, capture)
	if q.PocketCount(Black, Pawn) != 1 || q.PocketCount(Black, Queen) != 0 {
		t.Fatalf("promoted capture did not revert to pawn: %+v", q.Pockets)
	}
	UnmakeMove(&q, capture, u)
	if q.Board[ParseSquare("e5")] != WQ || !q.Promoted[ParseSquare("e5")] {
		t.Fatal("unmake did not restore promoted flag")
	}
}

func TestCrazyhouseLegalDropsAndSAN(t *testing.T) {
	p, err := FromFEN("4k3/8/8/8/8/8/8/4K3[PN] w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	moves := GenerateLegalMoves(&p)
	seenKnight, seenPawn := false, false
	for _, m := range moves {
		if !m.IsDrop() {
			continue
		}
		if m.Promo == Knight {
			seenKnight = true
		}
		if m.Promo == Pawn {
			seenPawn = true
			if rankOf(m.To) == 0 || rankOf(m.To) == 7 {
				t.Fatalf("pawn drop on back rank: %s", m.name())
			}
		}
	}
	if !seenKnight || !seenPawn {
		t.Fatal("pocket drops missing")
	}
	dm := DropMove(Knight, ParseSquare("f3"))
	if san := MoveToSAN(&p, dm); san != "N@f3" {
		t.Fatalf("drop SAN = %q", san)
	}
}

func TestCrazyhouseMakeUnmakeHashInvariant(t *testing.T) {
	p := NewCrazyhouseGame()
	for i := 0; i < 40; i++ {
		moves := GenerateLegalMoves(&p)
		if len(moves) == 0 {
			break
		}
		m := moves[i%len(moves)]
		u := MakeMove(&p, m)
		if p.Hash != p.ComputeHash() {
			t.Fatalf("ply %d hash mismatch after %s", i, m.name())
		}
		UnmakeMove(&p, m, u)
		if p.Hash != p.ComputeHash() {
			t.Fatalf("ply %d hash mismatch after unmake", i)
		}
		MakeMove(&p, m)
	}
}
