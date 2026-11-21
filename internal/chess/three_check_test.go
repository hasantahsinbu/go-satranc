package chess

import "testing"

func TestThreeCheckCounting(t *testing.T) {
	p, err := FromFEN("6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1 +0+0")
	if err != nil {
		t.Fatal(err)
	}
	if !p.IsThreeCheck() {
		t.Fatal("position not marked threecheck")
	}
	// Ra8+ gives the first check.
	mv, ok := findMoveByUCI(&p, "a1a8")
	if !ok {
		t.Fatal("a1a8 not legal")
	}
	u := MakeMove(&p, mv)
	if p.WhiteChecks != 1 || p.BlackChecks != 0 {
		t.Fatalf("check not counted: w=%d b=%d", p.WhiteChecks, p.BlackChecks)
	}
	if p.FEN() == "" {
		t.Fatal("empty FEN")
	}
	if ThreeCheckResult(&p) != 0 {
		t.Fatal("premature three-check win")
	}
	UnmakeMove(&p, mv, u)
	if p.WhiteChecks != 0 {
		t.Fatal("check count not restored on unmake")
	}
}

func TestThreeCheckWin(t *testing.T) {
	p, err := FromFEN("6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1 +3+0")
	if err != nil {
		t.Fatal(err)
	}
	if ThreeCheckResult(&p) != White {
		t.Fatalf("expected white win, got %v", ThreeCheckResult(&p))
	}
}

func findMoveByUCI(p *Position, uci string) (Move, bool) {
	from := ParseSquare(uci[:2])
	to := ParseSquare(uci[2:4])
	for _, m := range GenerateLegalMoves(p) {
		if m.From == from && m.To == to {
			return m, true
		}
	}
	return Move{}, false
}
