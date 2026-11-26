package chess

import (
	"strings"
	"testing"
)

func TestPGNRoundTrip(t *testing.T) {
	p := NewGame()
	sans := []string{"e4", "e5", "Nf3", "Nc6"}
	var moves []Move
	for _, san := range sans {
		found := false
		for _, m := range GenerateLegalMoves(&p) {
			if MoveToSAN(&p, m) == san {
				moves = append(moves, m)
				MakeMove(&p, m)
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("setup SAN %s not legal", san)
		}
	}
	pgn := ExportPGN(PGNInfo{
		Event: "RoundTrip", White: "A", Black: "B", Result: "*", Moves: sans,
	})
	game, err := ParsePGN(pgn)
	if err != nil {
		t.Fatal(err)
	}
	if len(game.Moves) != len(moves) {
		t.Fatalf("parsed %d moves, want %d: %s", len(game.Moves), len(moves), pgn)
	}
	for i := range moves {
		if game.Moves[i] != moves[i] {
			t.Fatalf("move %d mismatch: got %v want %v", i, game.Moves[i], moves[i])
		}
	}
	reexport := ExportPGN(PGNInfo{
		Event: "RoundTrip", White: "A", Black: "B", Result: "*", Moves: game.SANs,
	})
	if !strings.Contains(reexport, "1. e4 e5 2. Nf3 Nc6") {
		t.Fatalf("round-trip movetext mismatch: %s", reexport)
	}
}

func TestPGNImportWithFENCommentsVariationsAndPromotion(t *testing.T) {
	pgn := `[Event "Custom"]
[FEN "8/P7/8/8/8/8/8/K6k w - - 0 1"]

1. a8=Q {promote} (1. a8=N) 1... Kh2 2. Qb8`
	game, err := ParsePGN(pgn)
	if err != nil {
		t.Fatal(err)
	}
	if len(game.Moves) != 3 {
		t.Fatalf("parsed %d moves, want 3", len(game.Moves))
	}
	if game.Moves[0].Promo != Queen {
		t.Fatalf("promotion piece = %v, want queen", game.Moves[0].Promo)
	}
	if game.Tags["FEN"] == "" {
		t.Fatal("FEN tag not parsed")
	}
	if game.SANs[2] != "Qb8+" {
		t.Fatalf("final SAN = %q", game.SANs[2])
	}
}
