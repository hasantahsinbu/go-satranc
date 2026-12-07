package chess

import (
	"strings"
	"testing"
)

// TestExportPGNInfersVariantStartFEN covers D1: a bare library export must
// remain replayable for every variant, not only when the caller passes FEN.
func TestExportPGNInfersVariantStartFEN(t *testing.T) {
	house := NewCrazyhouseGame()
	house.AddPocket(White, Knight, 1)
	house.Hash = house.ComputeHash()
	houseFEN := house.FEN()

	chess960Start := Chess960StartPosition(518)
	chess960FEN := chess960Start.FEN()
	customFEN := "7k/P7/8/8/8/8/8/7K w - - 0 1"

	cases := []struct {
		name      string
		variant   string
		fen       string
		moves     []string
		wantSetup bool
		// substrings that must appear in the exported FEN (when non-empty)
		fenContains []string
		wantVariant string
	}{
		{"standard", "standard", "", []string{"e4", "e5"}, false, nil, "standard"},
		{"standard-with-fen", "standard", customFEN, []string{"a8=Q+"}, true, nil, "standard"},
		{"crazyhouse-inferred", "crazyhouse", "", []string{"N@c3"}, true, []string{"[N]"}, "crazyhouse"},
		{"crazyhouse-with-fen", "crazyhouse", houseFEN, []string{"N@c3"}, true, []string{"[N]"}, "crazyhouse"},
		{"chess960-inferred", "chess960", "", []string{"e4", "e5"}, true, nil, "chess960"},
		{"chess960-with-fen", "chess960", chess960FEN, []string{"e4", "e5"}, true, nil, "chess960"},
		{"antichess", "antichess", "", []string{"e3", "e6"}, true, []string{"+antichess"}, "antichess"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pgn := ExportPGN(PGNInfo{Variant: tc.variant, FEN: tc.fen, Result: "*", Moves: tc.moves})
			hasSetup := strings.Contains(pgn, `[SetUp "1"]`)
			hasFEN := strings.Contains(pgn, `[FEN "`)
			if hasSetup != tc.wantSetup || hasFEN != tc.wantSetup {
				t.Fatalf("SetUp=%v FEN=%v, want %v:\n%s", hasSetup, hasFEN, tc.wantSetup, pgn)
			}
			if tc.wantSetup && tc.fen != "" && !strings.Contains(pgn, `"[FEN "`+tc.fen+`"]`) &&
				!strings.Contains(pgn, tc.fen) {
				t.Fatalf("explicit FEN not preserved:\n%s", pgn)
			}
			if tc.wantSetup {
				for _, want := range tc.fenContains {
					if !strings.Contains(pgn, want) {
						t.Fatalf("FEN missing %q:\n%s", want, pgn)
					}
				}
			}
			parsed, err := ParsePGN(pgn)
			if err != nil {
				t.Fatalf("ParsePGN: %v\n%s", err, pgn)
			}
			if got := NormalizeVariant(parsed.Variant); got != tc.wantVariant {
				t.Fatalf("parsed variant = %q, want %q", got, tc.wantVariant)
			}
			if tc.wantSetup && parsed.StartFEN == "" {
				t.Fatal("non-standard export lost its start FEN")
			}
			if tc.fen != "" && parsed.StartFEN != tc.fen {
				t.Fatalf("start FEN = %q, want %q", parsed.StartFEN, tc.fen)
			}
			if len(parsed.SANs) != len(tc.moves) {
				t.Fatalf("parsed %v, want %v", parsed.SANs, tc.moves)
			}
			for i := range tc.moves {
				if parsed.SANs[i] != tc.moves[i] {
					t.Fatalf("ply %d = %q, want %q", i+1, parsed.SANs[i], tc.moves[i])
				}
			}
		})
	}
}

func TestAntichessPGNParseVariantWithoutMarker(t *testing.T) {
	// Some exporters supply only the Variant tag plus an orthodox FEN. The
	// parser must apply the tag so king captures and mandatory captures work.
	pgn := `[Variant "antichess"]
[FEN "4k3/7p/8/8/8/8/4R3/4K3 w - - 0 1"]

1. Rxe8`
	game, err := ParsePGN(pgn)
	if err != nil {
		t.Fatalf("ParsePGN: %v", err)
	}
	if len(game.Moves) != 1 || game.SANs[0] != "Rxe8" {
		t.Fatalf("moves = %v", game.SANs)
	}
}
