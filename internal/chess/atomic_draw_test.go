package chess

import "testing"

func TestAtomicDoubleKingExplosionIsDraw(t *testing.T) {
	p, err := FromFEN("8/8/8/2K1k3/3p4/8/3R4/8 w - - 0 1 +atomic")
	if err != nil {
		t.Fatal(err)
	}
	from, to := ParseSquare("d2"), ParseSquare("d4")
	var capture Move
	found := false
	for _, m := range GenerateLegalMoves(&p) {
		if m.From == from && m.To == to {
			capture, found = m, true
		}
	}
	if !found {
		t.Fatal("double-king capture is not legal")
	}
	clone := p.Clone()
	_ = MakeMove(&clone, capture)
	if !AtomicDraw(&clone) {
		t.Fatalf("both kings exploded but draw not detected: white=%v black=%v", clone.KingSq[0], clone.KingSq[1])
	}
	if w := AtomicWinner(&clone); w != 0 {
		t.Fatalf("double explosion reported a winner: %v", w)
	}
	if w := VariantWinner(&clone); w != 0 {
		t.Fatalf("variant winner reported for drawn explosion: %v", w)
	}
	// Undo must restore both kings.
	p2 := p.Clone()
	u := MakeMove(&p2, capture)
	UnmakeMove(&p2, capture, u)
	if p2.FEN() != p.FEN() {
		t.Fatalf("unmake failed: %s vs %s", p2.FEN(), p.FEN())
	}
}
