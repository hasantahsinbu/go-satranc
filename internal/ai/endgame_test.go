package ai

import (
	"strings"
	"testing"

	"go-satranc/internal/chess"
)

func applyDrillSolution(t *testing.T, d EndgameDrill) chess.Position {
	t.Helper()
	pos, err := chess.FromFEN(d.FEN)
	if err != nil {
		t.Fatalf("%s: bad FEN: %v", d.ID, err)
	}
	for _, uci := range d.Solution {
		mv, ok := puzzleMove(&pos, uci)
		if !ok {
			t.Fatalf("%s: illegal solution move %s", d.ID, uci)
		}
		chess.MakeMove(&pos, mv)
	}
	return pos
}

func TestEndgameDrillBankIsVariantAware(t *testing.T) {
	want := map[string]bool{
		"std-mate": true, "std-promo": true, "koth-center": true,
		"atomic-explode": true, "three-check": true,
	}
	seen := map[string]bool{}
	for _, d := range EndgameDrills {
		if _, ok := want[d.ID]; !ok {
			t.Fatalf("unexpected drill %s", d.ID)
		}
		seen[d.ID] = true
		if err := VerifyEndgameDrill(d); err != nil {
			t.Errorf("%s: verification failed: %v", d.ID, err)
		}
		pos := applyDrillSolution(t, d)
		switch d.Goal {
		case "mate":
			if !chess.InCheck(&pos) || !pos.NoLegalMoves() {
				t.Errorf("%s: not checkmate", d.ID)
			}
		case "promote":
			to := chess.ParseSquare(d.Solution[len(d.Solution)-1][2:4])
			if pos.Board[to] != chess.WQ {
				t.Errorf("%s: no white queen on promotion square", d.ID)
			}
		case "reachCenter":
			if !chess.InsufficientMaterial(&pos) {
				t.Errorf("%s: expected bare-king position", d.ID)
			}
			if chess.VariantWinner(&pos) != chess.White {
				t.Errorf("%s: KOTH centre win not recognised", d.ID)
			}
		case "explode":
			if chess.VariantWinner(&pos) != chess.White {
				t.Errorf("%s: atomic explosion win not recognised", d.ID)
			}
		case "thirdCheck":
			if pos.ThreeCheckWinner() != chess.White || pos.CheckCount(chess.White) < 3 {
				t.Errorf("%s: third check not recognised", d.ID)
			}
		default:
			t.Errorf("%s: unknown goal %q", d.ID, d.Goal)
		}
	}
	for id := range want {
		if !seen[id] {
			t.Errorf("missing drill %s", id)
		}
	}
}

func TestEndgameDrillLookup(t *testing.T) {
	d, ok := EndgameDrillByID("koth-center")
	if !ok || d.Variant != "koth" || d.Goal != "reachCenter" {
		t.Fatalf("bad lookup: %+v %v", d, ok)
	}
	if _, ok := EndgameDrillByID("missing"); ok {
		t.Fatal("unknown id accepted")
	}
}

func TestVerifyEndgameDrillRejectsInvalidSolution(t *testing.T) {
	d := EndgameDrill{ID: "bad", Variant: "standard", Goal: "mate",
		FEN: "4k3/8/8/8/8/8/8/R3K3 w - - 0 1", Theme: "mate", Rating: 800,
		Solution: []string{"a1a2"}}
	if err := VerifyEndgameDrill(d); err == nil {
		t.Fatal("non-mating solution accepted")
	}
	wrongVariant := d
	wrongVariant.Variant = "koth"
	wrongVariant.Solution = []string{"a1a8"}
	if err := VerifyEndgameDrill(wrongVariant); err == nil {
		t.Fatal("mislabeled variant accepted")
	}
	empty := d
	empty.Solution = nil
	if err := VerifyEndgameDrill(empty); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("empty solution error = %v", err)
	}
}
