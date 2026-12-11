package ai

import "testing"

func TestTTWireRoundTripAndValidation(t *testing.T) {
	ClearTT()
	mv := ttParseMove("e2e4")
	TTStore(ttEntry{key: 0x1234, depth: 6, score: 42, flag: ttExact, move: mv})
	hints := ExportTTHints(16)
	if len(hints) == 0 {
		t.Fatal("no TT hints exported")
	}
	ClearTT()
	if imported := ImportTTHints(hints); imported == 0 {
		t.Fatal("no TT hints imported")
	}
	if _, _, _, ok := TTProbe(0x1234, 6, -100, 100, 0); !ok {
		t.Fatal("imported hint not probeable")
	}
	if imported := ImportTTHints([]TTWireEntry{
		{Key: 0, Depth: 1, Score: 1, Flag: 0},
		{Key: 1, Depth: 99, Score: 1, Flag: 0},
		{Key: 2, Depth: 1, Score: 1, Flag: 9},
		{Key: 3, Depth: 1, Score: 1, Flag: 0, Move: "../../"},
	}); imported != 0 {
		t.Fatalf("invalid hints imported: %d", imported)
	}
	if ParseTTLimit("0") != 4096 || ParseTTLimit("999999") != 4096 || ParseTTLimit("12") != 12 {
		t.Fatal("ParseTTLimit bounds")
	}
}

func TestTTMoveWirePromotionAndInvalid(t *testing.T) {
	moves := []string{"e7e8q", "e7e8r", "e7e8b", "e7e8n", "e7e8"}
	for _, uci := range moves {
		m := ttParseMove(uci)
		if m.From == 0 && m.To == 0 {
			t.Fatalf("move %s not parsed", uci)
		}
		_ = ttMoveUCI(m)
	}
	if ttValidMoveEncoding("x") || ttValidMoveEncoding("e7e8x") || ttValidMoveEncoding("e7e8qq") {
		t.Fatal("invalid encoding accepted")
	}
}

// MINIPRO-2 regresyonu: boyu 4'ten küçük girdiler ttParseMove'u panic
// etmemeli (önceden uci[2:4] slicing panik üretiyordu).
func TestTTParseMoveShortInputNoPanic(t *testing.T) {
	for _, s := range []string{"", "e", "e2", "e2e", "e2e4qq", "z9z9"} {
		m := ttParseMove(s)
		if s == "z9z9" || len(s) < 4 || len(s) > 5 {
			if m.From != 0 && m.To != 0 {
				t.Fatalf("ttParseMove(%q) = %+v, want zero move", s, m)
			}
		}
	}
	if m := ttParseMove("e2e4"); m.From == 0 || m.To == 0 {
		t.Fatalf("ttParseMove(e2e4) broken: %+v", m)
	}
}
