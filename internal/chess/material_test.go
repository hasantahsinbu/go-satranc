package chess

import "testing"

func TestMaterialOf(t *testing.T) {
	start := NewGame()
	pos, err := FromFEN("rnbqkbnr/pppp1ppp/8/4p3/4P3/8/PPPP1PPP/RNBQKBNR w KQkq e6 0 2")
	if err != nil {
		t.Fatal(err)
	}
	m := MaterialOf(&pos, &start)
	if m.Advantage != 0 {
		t.Fatalf("equal material expected, got %+v", m)
	}
	if len(m.CapturedWhite) != 0 || len(m.CapturedBlack) != 0 {
		t.Fatalf("no captures expected, got %+v", m)
	}

	pos, err = FromFEN("6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	m = MaterialOf(&pos, &start)
	if m.Advantage <= 0 || len(m.CapturedBlack) == 0 {
		t.Fatalf("white material advantage expected, got %+v", m)
	}
	for _, c := range m.CapturedBlack {
		if c == "" {
			t.Fatal("empty captured piece letter")
		}
	}
}
