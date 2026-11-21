package chess

import "testing"

func TestValidateFEN(t *testing.T) {
	valid := []string{
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
		"6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1",
		"r1bqkbnr/pppp1ppp/2n5/4p3/4P3/5N2/PPPP1PPP/RNBQKB1R w KQkq - 4 3",
		"4k3/8/8/8/4P3/8/8/4K3 b - e3 0 2",
	}
	for _, fen := range valid {
		if err := ValidateFEN(fen); err != nil {
			t.Errorf("valid FEN rejected %q: %v", fen, err)
		}
	}

	invalid := []string{
		"8/8/8/8/8/8/8/8 w - - 0 1",
		"6k1/5ppp/8/8/8/8/8/R5K1 w KK - 0 1",
		"6k1/5ppp/8/8/8/8/8/R5K1 w X - 0 1",
		"6k1/5ppp/8/8/8/8/8/R5K1 w - - -1 1",
		"6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 0",
		"6k1/5ppp/8/8/8/8/8/R5K1 w - e6 0 1",
		"4k3/8/8/8/4P3/8/8/4K3 w - e3 0 1",
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0",
	}
	for _, fen := range invalid {
		if err := ValidateFEN(fen); err == nil {
			t.Errorf("invalid FEN accepted %q", fen)
		}
	}
}

func TestPawnOnBackRankRejected(t *testing.T) {
	if err := ValidateFEN("P7/4k3/8/8/8/8/8/4K3 w - - 0 1"); err == nil {
		t.Fatal("pawn on rank 8 should be rejected")
	}
}
