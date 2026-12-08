package custom

import "testing"

func TestMakeUnmakeRoundTrip(t *testing.T) {
	p, err := FromFEN("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", 8, 8)
	if err != nil {
		t.Fatal(err)
	}
	rules := standardRules(8, 8)
	before := p.FEN()
	moves := GenerateLegalMoves(&p, rules)
	for _, m := range moves {
		u := MakeMove(&p, m, rules)
		UnmakeMove(&p, m, u)
		if got := p.FEN(); got != before {
			t.Fatalf("after %s-%s: %q != %q", SquareName(m.From, 8), SquareName(m.To, 8), got, before)
		}
	}
	// Two plies deep.
	for _, m1 := range moves {
		u1 := MakeMove(&p, m1, rules)
		reply := GenerateLegalMoves(&p, rules)
		for _, m2 := range reply {
			u2 := MakeMove(&p, m2, rules)
			UnmakeMove(&p, m2, u2)
			if got := p.FEN(); got == "" {
				t.Fatal("empty FEN")
			}
		}
		UnmakeMove(&p, m1, u1)
		if p.FEN() != before {
			t.Fatalf("after two plies: %q != %q", p.FEN(), before)
		}
	}
}

func TestPerftStandardFreshPositions(t *testing.T) {
	rules := standardRules(8, 8)
	for depth, want := range map[int]uint64{1: 20, 2: 400, 3: 8902, 4: 197281} {
		p, err := FromFEN("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", 8, 8)
		if err != nil {
			t.Fatal(err)
		}
		if got := Perft(&p, rules, depth); got != want {
			t.Errorf("perft(%d) = %d, want %d", depth, got, want)
		}
	}
}
