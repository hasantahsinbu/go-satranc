package chess

import "testing"

func TestKOTHVariantStartup(t *testing.T) {
	p := NewKOTHGame()
	if !p.IsKOTH() || p.Variant != string(VariantKOTH) {
		t.Fatal("not a KOTH position")
	}
	if p.KOTHWinner() != 0 {
		t.Fatal("unexpected starting winner")
	}
	q, err := FromFEN(p.FEN())
	if err != nil {
		t.Fatal(err)
	}
	if !q.IsKOTH() || q.FEN() != p.FEN() {
		t.Fatalf("KOTH FEN round trip failed: %s vs %s", p.FEN(), q.FEN())
	}
}

func TestKOTHWinByKingOnCenter(t *testing.T) {
	// White king already on d4: the position itself must be terminal.
	p, err := FromFEN("4k3/8/8/8/3K4/8/8/8 w - - 0 1 +koth")
	if err != nil {
		t.Fatal(err)
	}
	if w := p.KOTHWinner(); w != White {
		t.Fatalf("expected white KOTH winner, got %v", w)
	}
}

func TestKOTHKingMoveCreatesWinner(t *testing.T) {
	p, err := FromFEN("4k3/8/8/8/8/3K4/8/8 w - - 0 1 +koth")
	if err != nil {
		t.Fatal(err)
	}
	mv, ok := findMoveByUCI(&p, "d3d4")
	if !ok {
		t.Fatal("d3d4 not legal")
	}
	MakeMove(&p, mv)
	if p.KOTHWinner() != White {
		t.Fatal("king move to d4 did not win")
	}
	if w := VariantWinner(&p); w != White {
		t.Fatalf("VariantWinner did not report KOTH win: %v", w)
	}
}

func TestKOTHEcoNotAffectedInChessEngine(t *testing.T) {
	// Sanity: standard start position must not report a KOTH winner.
	p := NewGame()
	if p.KOTHWinner() != 0 || VariantWinner(&p) != 0 {
		t.Fatal("standard game reported variant winner")
	}
}
