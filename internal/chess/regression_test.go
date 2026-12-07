package chess

import (
	"strings"
	"testing"
)

func TestInsufficientMaterialPerColour(t *testing.T) {
	cases := []struct {
		fen  string
		want bool
	}{
		{"8/8/8/8/8/8/6k1/4K3 w - - 0 1", true},      // bare kings
		{"8/8/8/8/8/8/6k1/4K1N1 w - - 0 1", true},    // K+N vs K
		{"8/8/8/8/8/8/6k1/4K1B1 w - - 0 1", true},    // K+B vs K
		{"6k1/5n2/8/8/8/8/8/4K1B1 w - - 0 1", false}, // K+B vs K+N
		{"b3k3/8/8/8/8/8/8/2B1K3 w - - 0 1", false},  // opposite-colour bishops
		{"4kb2/8/8/8/8/8/8/2B1K3 w - - 0 1", true},   // same-colour bishops
		{"8/8/8/8/8/8/6k1/4K1N1 w - - 0 1", true},    // K+N vs K (repeat)
		{"6k1/8/8/8/8/4B3/8/2B1K3 w - - 0 1", true},  // K+B+B same colour vs K is dead
	}
	for _, fen := range []string{
		"8/8/8/8/8/8/6k1/4K1N1 w - - 0 1 +koth",
		"8/8/8/8/8/8/6k1/4K1N1 w - - 0 1 +0+0",
	} {
		p, err := FromFEN(fen)
		if err != nil {
			t.Fatalf("FEN %s: %v", fen, err)
		}
		if p.IsStandardChess() {
			t.Errorf("%s must not use the standard dead-material rule", fen)
		}

	}
	for _, tc := range cases {
		p, err := FromFEN(tc.fen)
		if err != nil {
			t.Fatalf("FEN %s: %v", tc.fen, err)
		}
		if got := InsufficientMaterial(&p); got != tc.want {
			t.Errorf("InsufficientMaterial(%s) = %v, want %v", tc.fen, got, tc.want)
		}
	}
}

func TestPGNBlackToStart(t *testing.T) {
	pgn := ExportPGN(PGNInfo{White: "A", Black: "B", Result: "*",
		Moves: []string{"e5", "Nf3", "Nc6"}, StartMove: 1, StartBlack: true})
	if !strings.Contains(pgn, "1... e5") || !strings.Contains(pgn, "2. Nf3") {
		t.Fatalf("bad black-first numbering: %s", pgn)
	}
}

func TestFromFENRejectsStructurallyInvalid(t *testing.T) {
	for _, fen := range []string{
		"8/8/8/8/8/8/8/4K3 w - - 0 1",    // one king
		"4k3/8/8/8/8/8/8/3KK3 w - - 0 1", // two white kings
		"P7/4k3/8/8/8/8/8/4K3 w - - 0 1", // pawn on rank 8
		"4k3/8/8/8/8/8/8/4K3 w KK - 0 1", // duplicate castling
		"4k3/8/8/8/8/8/8/4K3 w - - -1 1", // negative clock
	} {
		if _, err := FromFEN(fen); err == nil {
			t.Errorf("FromFEN accepted invalid position %q", fen)
		}
	}
}
