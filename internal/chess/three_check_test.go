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

func TestThreeCheckFENRejectsTerminalCounters(t *testing.T) {
	for _, fen := range []string{
		"6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1 +4+0",
		"6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1 +0+4",
		"6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1 +-1+0",
	} {
		if _, err := FromFEN(fen); err == nil {
			t.Fatalf("accepted terminal/out-of-range counter FEN: %s", fen)
		}
	}
	// Mixed encodings must be rejected.
	mixed := "4k3/8/8/8/8/8/8/R3K2R w HAha - 0 1 +0+0"
	if _, err := FromFEN(mixed); err == nil {
		t.Fatal("accepted mixed chess960/three-check FEN")
	}
}

func TestThreeCheckConstructor(t *testing.T) {
	p := NewThreeCheckGame()
	if !p.IsThreeCheck() || p.WhiteChecks != 0 || p.BlackChecks != 0 {
		t.Fatalf("bad three-check start: %+v", p)
	}
	if want := "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1 +0+0"; p.FEN() != want {
		t.Fatalf("unexpected FEN: %s", p.FEN())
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
