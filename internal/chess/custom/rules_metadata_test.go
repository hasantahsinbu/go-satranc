package custom

import "testing"

func rulesForFEN(t *testing.T, fen string, rules *Rules) Position {
	t.Helper()
	p, err := FromFEN(fen, rules.Width, rules.Height)
	if err != nil {
		t.Fatalf("FromFEN(%q): %v", fen, err)
	}
	return p
}

func TestValidateSpecRetainsCustomRuleParameters(t *testing.T) {
	spec := &VariantSpec{
		SchemaVersion: 1,
		Name:          "Metadata",
		Board:         BoardSpec{Width: 8, Height: 8},
		StartFEN:      "4k3/8/8/8/8/8/8/4K3 w - - 0 1",
		WinConditions: []WinCondition{
			{Type: "checkmate"},
			{Type: "kingOfTheHill", Squares: []string{"d4", "e5"}},
			{Type: "threeCheck", Count: 5},
		},
		DrawConditions: []DrawCond{
			{Type: "threefoldRepetition"},
			{Type: "moveLimit", Limit: 42},
		},
		Promotion: PromotionSpec{Enabled: true, Ranks: []int{7}, Pieces: []string{"Q"}},
	}
	rules, err := ValidateSpec(spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(rules.WinSpecs) != 3 {
		t.Fatalf("win specs = %d, want 3", len(rules.WinSpecs))
	}
	if len(rules.DrawSpecs) != 2 {
		t.Fatalf("draw specs = %d, want 2", len(rules.DrawSpecs))
	}
	if len(rules.PromotionRanks) != 1 || rules.PromotionRanks[0] != 6 {
		t.Fatalf("promotion ranks = %v, want [6]", rules.PromotionRanks)
	}
	if got, _ := rules.winSpec("kingOfTheHill"); len(got.Squares) != 2 || got.Squares[1] != "e5" {
		t.Fatalf("kingOfTheHill spec lost squares: %+v", got)
	}
	if got, _ := rules.winSpec("threeCheck"); got.Count != 5 {
		t.Fatalf("threeCheck spec lost count: %+v", got)
	}
	if got, _ := rules.drawSpec("moveLimit"); got.Limit != 42 {
		t.Fatalf("moveLimit spec lost limit: %+v", got)
	}
}

func TestStatusUsesCustomKingOfTheHillSquares(t *testing.T) {
	rules := &Rules{Width: 8, Height: 8, Pieces: map[string]PieceDef{},
		WinConditions: []string{"kingOfTheHill"},
		WinSpecs:      []WinCondition{{Type: "kingOfTheHill", Squares: []string{"f2"}}}}
	// White king on f2 (a declared target) wins immediately; the centre
	// squares used by the standard rule must not be consulted.
	p := rulesForFEN(t, "4k3/8/8/8/8/8/5K2/8 w - - 0 1", rules)
	out := Status(&p, rules, 1)
	if !out.Over || out.Winner != White || out.Reason != "kingOfTheHill" {
		t.Fatalf("custom KOTH = %+v", out)
	}
	// A king on d4 (the default centre) must not win under the declared list.
	p = rulesForFEN(t, "4k3/8/8/8/3K4/8/8/8 w - - 0 1", rules)
	if out := Status(&p, rules, 1); out.Over {
		t.Fatalf("default centre incorrectly won: %+v", out)
	}
}

func TestStatusUsesCustomThreeCheckCount(t *testing.T) {
	rules := &Rules{Width: 8, Height: 8, Pieces: map[string]PieceDef{},
		WinConditions: []string{"threeCheck"},
		WinSpecs:      []WinCondition{{Type: "threeCheck", Count: 5}}}
	p := rulesForFEN(t, "4k3/8/8/8/8/8/8/4K3 w - - 0 1", rules)
	p.WhiteChecks = 4
	if out := Status(&p, rules, 1); out.Over {
		t.Fatalf("four checks ended a five-check game: %+v", out)
	}
	p.WhiteChecks = 5
	if out := Status(&p, rules, 1); !out.Over || out.Winner != White {
		t.Fatalf("five checks did not win: %+v", out)
	}
}

func TestStatusUsesCustomMoveLimitAndThreefoldSpelling(t *testing.T) {
	rules := &Rules{Width: 8, Height: 8, Pieces: map[string]PieceDef{},
		WinConditions:  []string{"checkmate"},
		DrawConditions: []string{"threefoldRepetition", "moveLimit"},
		DrawSpecs:      []DrawCond{{Type: "threefoldRepetition"}, {Type: "moveLimit", Limit: 10}}}
	p := rulesForFEN(t, "4k3/8/8/8/8/8/8/4K3 w - - 0 10", rules)
	if out := Status(&p, rules, 1); !out.Over || out.Reason != "moveLimit" {
		t.Fatalf("custom move limit = %+v", out)
	}
	p = rulesForFEN(t, "4k3/8/8/8/8/8/8/4K3 w - - 0 1", rules)
	if out := Status(&p, rules, 3); !out.Over || out.Reason != "threefoldRepetition" {
		t.Fatalf("threefoldRepetition spelling = %+v", out)
	}
}

func TestPromotionRanksOutsideFarRank(t *testing.T) {
	rules := &Rules{Width: 8, Height: 8, Pieces: map[string]PieceDef{},
		Promotion: []Kind{Queen}, PromotionRanks: []int{6},
		WinConditions: []string{"checkmate"}}
	p := rulesForFEN(t, "4k3/8/4P3/8/8/8/8/4K3 w - - 0 1", rules)
	found := false
	for _, mv := range GenerateLegalMoves(&p, rules) {
		if SquareName(mv.From, 8) == "e6" && SquareName(mv.To, 8) == "e7" && mv.Promo == Queen {
			found = true
		}
	}
	if !found {
		t.Fatal("declared early promotion rank did not generate e6e7q")
	}
}

func TestBareKingWinCondition(t *testing.T) {
	rules := &Rules{Width: 8, Height: 8, Pieces: map[string]PieceDef{},
		WinConditions: []string{"bareKing"}}
	p := rulesForFEN(t, "4k3/8/8/8/8/8/8/4K3 w - - 0 1", rules)
	if out := Status(&p, rules, 1); out.Over {
		t.Fatalf("both bare kings awarded a win: %+v", out)
	}
	p = rulesForFEN(t, "4k3/8/8/8/8/8/4P3/4K3 w - - 0 1", rules)
	if out := Status(&p, rules, 1); !out.Over || out.Winner != White || out.Reason != "bareKing" {
		t.Fatalf("bare black king = %+v", out)
	}
}
