package ai

import (
	"testing"

	"go-satranc/internal/chess"
)

func replayOpeningLine(t *testing.T, moves ...string) chess.Position {
	t.Helper()
	pos := chess.NewGame()
	for _, token := range moves {
		mv, ok := findUCIMove(&pos, token)
		if !ok {
			t.Fatalf("illegal test move %s in %s", token, pos.FEN())
		}
		chess.MakeMove(&pos, mv)
	}
	return pos
}

func TestEmbeddedECOFullCoverageAndReferenceCounts(t *testing.T) {
	if err := ValidateEcoDataset(EcoLines); err != nil {
		t.Fatal(err)
	}
	for i, entry := range EcoLines {
		if i > 0 && EcoLines[i-1].Code >= entry.Code {
			t.Fatalf("dataset is not strictly sorted at %s", entry.Code)
		}
		if entry.White+entry.Draw+entry.Black != entry.Games || entry.Games == 0 {
			t.Fatalf("invalid counts for %s", entry.Code)
		}
	}
}

func TestCanonicalOpeningTranspositionAndDeepestMatch(t *testing.T) {
	direct := replayOpeningLine(t, "e2e4", "e7e5", "g1f3", "b8c6", "b1c3", "g8f6")
	transposed := replayOpeningLine(t, "b1c3", "b8c6", "g1f3", "e7e5", "e2e4", "g8f6")
	if CanonicalOpeningKey(direct.FEN()) != CanonicalOpeningKey(transposed.FEN()) {
		t.Fatal("equivalent transpositions have different canonical keys")
	}
	first, ok := LookupOpening(direct.FEN())
	if !ok || first.Code != "C47" {
		t.Fatalf("direct opening = %+v, %v", first, ok)
	}
	second, ok := LookupOpening(transposed.FEN())
	if !ok || first != second {
		t.Fatalf("transposed opening = %+v, %v", second, ok)
	}
	deeper := replayOpeningLine(t, "e2e4", "e7e5", "g1f3", "b8c6", "b1c3", "g8f6", "f1b5")
	opening, ok := LookupOpening(deeper.FEN())
	if !ok || opening.Code != "C48" {
		t.Fatalf("deepest match = %+v, %v", opening, ok)
	}
}

func TestCanonicalOpeningLegalityStateSensitivity(t *testing.T) {
	// MINIPRO-2: rok hakları için kaleler şahın yanında olmalı ve EP
	// yalnızca beyaz sıradayken d6 olabilir; fixture'lar buna göre yasal.
	base := "4k3/8/8/3pP3/8/8/8/R3K2R w KQ d6 0 2"
	withoutEP := "4k3/8/8/3pP3/8/8/8/R3K2R w KQ - 0 2"
	withoutCastle := "4k3/8/8/3pP3/8/8/8/R3K2R w - d6 0 2"
	black := "4k3/8/8/3pP3/8/8/8/R3K2R b KQ - 0 2"
	keys := map[string]string{
		"base": CanonicalOpeningKey(base), "ep": CanonicalOpeningKey(withoutEP),
		"castle": CanonicalOpeningKey(withoutCastle), "side": CanonicalOpeningKey(black),
	}
	for name, key := range keys {
		if key == "" || key == keys["base"] && name != "base" {
			t.Fatalf("state %s was not distinguished: %+v", name, keys)
		}
	}
	noCaptureA := CanonicalOpeningKey("4k3/8/8/3p4/8/8/8/4K3 w - d6 0 2")
	noCaptureB := CanonicalOpeningKey("4k3/8/8/3p4/8/8/8/4K3 w - - 0 2")
	if noCaptureA != noCaptureB {
		t.Fatal("uncapturable en-passant target must normalize away")
	}
}

func TestOpeningLookupContinuationsAreLegalAndCounted(t *testing.T) {
	pos := chess.NewGame()
	ref := OpeningLookup(pos.FEN())
	if ref.SourceKey == "" || len(ref.Moves) == 0 {
		t.Fatalf("start reference = %+v", ref)
	}
	for _, continuation := range ref.Moves {
		if continuation.Games <= 0 || continuation.White+continuation.Draw+continuation.Black != continuation.Games || continuation.SourceKey == "" {
			t.Fatalf("invalid continuation counts: %+v", continuation)
		}
		if _, ok := parseOpeningMoveForTest(&pos, continuation.UCI); !ok {
			t.Fatalf("illegal continuation: %+v", continuation)
		}
	}
}

func parseOpeningMoveForTest(pos *chess.Position, uci string) (chess.Move, bool) {
	return findUCIMove(pos, uci)
}
