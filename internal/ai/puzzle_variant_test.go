package ai

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestPuzzleVariantJSONAndMotifConstants(t *testing.T) {
	for _, motif := range []string{MotifFork, MotifPin, MotifSkewer, MotifDiscoveredCheck,
		MotifSmotheredMate, MotifCorridorMate, MotifSacrificialMate,
		MotifBackRank, MotifDiscoveredAttack, MotifMateInN, MotifTactic} {
		if motif == "" {
			t.Fatal("empty motif constant")
		}
	}
	p := Puzzle{ID: "v1", FEN: "4k3/8/8/8/8/8/8/4K3 w - - 0 1", Solution: []string{"e1e2"},
		Theme: "tactic", Motif: MotifTactic, Rating: 900, Variant: "antichess"}
	data, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var decoded Puzzle
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Variant != "antichess" {
		t.Fatalf("variant did not round trip: %s", data)
	}
	// An empty variant must stay omitted for backwards-compatible payloads.
	plain, _ := json.Marshal(Puzzle{ID: "s"})
	if string(plain) == "" || json.Valid(plain) == false {
		t.Fatal("invalid JSON")
	}
	var fields map[string]any
	_ = json.Unmarshal(plain, &fields)
	if _, present := fields["variant"]; present {
		t.Fatal("empty variant should be omitted")
	}
}

func TestAntichessPuzzleSolutionSupportsKingPromotion(t *testing.T) {
	p := Puzzle{ID: "anti-promo", FEN: "4k3/P7/8/8/8/8/8/4K3 w - - 0 1 +antichess",
		Solution: []string{"a7a8k"}, Theme: "tactic", Variant: "antichess"}
	if err := VerifyPuzzleSolution(p); err != nil {
		t.Fatalf("Antichess king-promotion solution rejected: %v", err)
	}
}

func TestCrazyhousePuzzleSolutionSupportsDrops(t *testing.T) {
	house := chess.NewCrazyhouseGame()
	house.AddPocket(chess.White, chess.Knight, 1)
	house.Hash = house.ComputeHash()
	p := Puzzle{ID: "house-drop", FEN: house.FEN(), Solution: []string{"N@f3"},
		Theme: "tactic", Variant: "crazyhouse"}
	if err := VerifyPuzzleSolution(p); err != nil {
		t.Fatalf("Crazyhouse drop solution rejected: %v", err)
	}
}

func TestVerifyPuzzleSoundnessVariantStarved(t *testing.T) {
	p := Puzzle{ID: "anti", FEN: "4k3/8/8/3q4/4P3/8/8/4K3 w - - 0 1 +antichess",
		Solution: []string{"e4d5"}, Theme: "tactic", Variant: "antichess"}
	if _, err := VerifyPuzzleSoundnessVariant(p, time.Millisecond); !errors.Is(err, ErrSearchStarved) {
		t.Fatalf("starved variant budget returned %v", err)
	}
	// The standard wrapper remains available and behaves identically for the
	// starved-budget guard.
	if _, err := VerifyPuzzleSoundness(p, time.Millisecond); !errors.Is(err, ErrSearchStarved) {
		t.Fatalf("starved standard budget returned %v", err)
	}
}

func TestVerifyPuzzleSoundnessVariantUsesFENMarker(t *testing.T) {
	// A moveless Antichess position completes no MultiPV sweep; the important
	// contract is that the variant-aware path parses the marker and returns a
	// deterministic incomplete-proof error instead of panicking or using the
	// standard evaluator.
	p := Puzzle{ID: "anti-terminal", FEN: "4k3/8/8/8/8/p7/P7/8 w - - 0 1 +antichess",
		Solution: []string{"a2a3"}, Theme: "tactic"}
	if _, err := VerifyPuzzleSoundnessVariant(p, 100*time.Millisecond); err == nil {
		t.Fatal("moveless Antichess puzzle produced a soundness proof")
	}
}
