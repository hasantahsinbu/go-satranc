package chess

import (
	"strings"
	"testing"
)

func TestPGNExportEscapesHeadersAndWritesResultAndTermination(t *testing.T) {
	white := "A \"quoted\" \\ player"
	pgn := ExportPGN(PGNInfo{Event: "Test\nEvent", White: white, Black: "B", Result: "0-1",
		Moves: []string{"f3", "e5", "g4", "Qh4#"}, Termination: "checkmate", TimeControl: "3+0"})
	if !strings.HasSuffix(pgn, "Qh4# 0-1\n") {
		t.Fatalf("missing result/final newline:\n%s", pgn)
	}
	if !strings.Contains(pgn, `[Termination "checkmate"]`) || !strings.Contains(pgn, `[TimeControl "3+0"]`) {
		t.Fatalf("metadata missing:\n%s", pgn)
	}
	parsed, err := ParsePGN(pgn)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Tags["White"] != white || parsed.Tags["Event"] != "Test Event" || parsed.Tags["Result"] != "0-1" {
		t.Fatalf("escaped headers did not round trip: %+v", parsed.Tags)
	}
	if len(parsed.SANs) != 4 || parsed.SANs[3] != "Qh4#" {
		t.Fatalf("checkmate SAN did not round trip: %+v", parsed.SANs)
	}
}

func TestPGNExportRoundTripsCastlingPromotionAndVariants(t *testing.T) {
	for _, test := range []struct {
		name    string
		moves   []string
		variant string
		fen     string
	}{
		{"castle", []string{"e4", "e5", "Nf3", "Nc6", "Bb5", "a6", "Ba4", "Nf6", "O-O"}, "standard", ""},
		{"promotion", []string{"a8=Q+"}, "standard", "7k/P7/8/8/8/8/8/7K w - - 0 1"},
		{"koth", []string{"e4", "e5", "Nf3"}, "koth", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			pgn := ExportPGN(PGNInfo{White: "W", Black: "B", Result: "*", Moves: test.moves, Variant: test.variant, FEN: test.fen})
			parsed, err := ParsePGN(pgn)
			if err != nil {
				t.Fatalf("%s: %v\n%s", test.name, err, pgn)
			}
			if len(parsed.SANs) != len(test.moves) {
				t.Fatalf("moves = %+v, want %+v", parsed.SANs, test.moves)
			}
			for i := range test.moves {
				if parsed.SANs[i] != test.moves[i] {
					t.Fatalf("ply %d = %s, want %s", i+1, parsed.SANs[i], test.moves[i])
				}
			}
			if !strings.HasSuffix(pgn, "*\n") {
				t.Fatalf("unfinished result marker missing: %s", pgn)
			}
		})
	}
}
