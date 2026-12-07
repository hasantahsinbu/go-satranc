package chess

import "testing"

// TestFromFENMatchesValidateFENStructure is the D3 differential: the permissive
// historical parser must reject exactly the structural defects ValidateFEN
// rejects, while both still accept the documented Atomic/Antichess terminal
// positions.
func TestFromFENMatchesValidateFENStructure(t *testing.T) {
	invalid := []string{
		"8/8/8/8/8/8/8/4K3 w - - 0 1",                 // no black king
		"4k3/8/8/8/8/8/8/3KK3 w - - 0 1",              // two white kings
		"4k3/8/8/8/8/8/8/4K3 w KK - 0 1",              // duplicate castling
		"P7/4k3/8/8/8/8/8/4K3 w - - 0 1",              // pawn on rank 8
		"4k3/8/8/8/8/P7/PPPPPPPP/4K3 w - - 0 1",       // nine pawns
		"4k3/8/8/8/4K3/8/PPPPPPPP/QQQQQQQQ w - - 0 1", // 17 white pieces
		"4k2R/8/8/8/8/8/8/4K3 w - - 0 1",              // side not to move in check
		"4k3/8/8/8/8/8/8/4K3 w - - -1 1",              // negative halfmove
		"4k3/8/8/8/8/8/8/4K3 w - - 0 0",               // fullmove zero
		"4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 1",           // valid EP target (control)
	}
	// The final entry is valid; remove it from the invalid loop.
	control := invalid[len(invalid)-1]
	invalid = invalid[:len(invalid)-1]
	for _, fen := range invalid {
		if _, err := FromFEN(fen); err == nil {
			t.Errorf("FromFEN accepted invalid FEN %q", fen)
		}
		if err := ValidateFEN(fen); err == nil {
			t.Errorf("ValidateFEN accepted invalid FEN %q", fen)
		}
	}
	if _, err := FromFEN(control); err != nil {
		t.Errorf("FromFEN rejected valid EP FEN: %v", err)
	}
	if err := ValidateFEN(control); err != nil {
		t.Errorf("ValidateFEN rejected valid EP FEN: %v", err)
	}

	// Both parsers accept these terminal positions because the variant marker
	// relaxes the royal-king rule.
	for _, fen := range []string{
		"8/8/8/8/8/8/8/8 w - - 0 1 +atomic",
		"8/8/8/8/8/8/8/4K3 w - - 0 1 +atomic",
		"8/8/8/8/8/8/8/4K3 w - - 0 1 +antichess",
		"4k3/8/8/8/8/8/8/3KK3 w - - 0 1 +antichess",
		"8/8/8/8/8/8/8/8 w - - 0 1 +antichess",
	} {
		if _, err := FromFEN(fen); err != nil {
			t.Errorf("FromFEN rejected terminal FEN %q: %v", fen, err)
		}
		if err := ValidateFEN(fen); err != nil {
			t.Errorf("ValidateFEN rejected terminal FEN %q: %v", fen, err)
		}
	}
}
