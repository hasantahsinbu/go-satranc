package ai

import (
	"testing"
	"time"

	"go-satranc/internal/chess/custom"
)

func TestCustomSearchReturnsLegalMove(t *testing.T) {
	p, err := custom.FromFEN("4k3/8/8/8/8/8/4P3/4K1N1 w - - 0 1", 8, 8)
	if err != nil {
		t.Fatal(err)
	}
	rules := &custom.Rules{Width: 8, Height: 8, Pieces: map[string]custom.PieceDef{},
		Promotion: []custom.Kind{custom.Queen, custom.Rook, custom.Bishop, custom.Knight}}
	mv, ok := CustomBestMove(p, rules, "3")
	if !ok {
		t.Fatal("no move returned")
	}
	legal := false
	for _, m := range custom.GenerateLegalMoves(&p, rules) {
		if m.From == mv.From && m.To == mv.To && m.Promo == mv.Promo {
			legal = true
		}
	}
	if !legal {
		t.Fatalf("illegal custom move %+v", mv)
	}
	// A terminal position must return no move, never panic.
	terminal, err := custom.FromFEN("7k/6Q1/5K2/8/8/8/8/8 b - - 0 1", 8, 8)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := CustomBestMove(terminal, rules, "3"); ok {
		t.Fatal("terminal position returned a move")
	}
}

func TestCustomSearchDifficultyAndBudgetBranches(t *testing.T) {
	p, err := custom.FromFEN("4k3/8/8/8/8/8/4P3/4K1N1 w - - 0 1", 8, 8)
	if err != nil {
		t.Fatal(err)
	}
	rules := &custom.Rules{Width: 8, Height: 8, Pieces: map[string]custom.PieceDef{},
		Promotion: []custom.Kind{custom.Queen}}
	for _, d := range []string{"1", "3", "6", "8", "weird", ""} {
		if _, ok := CustomSearch(p, rules, d, time.Millisecond); !ok {
			t.Fatalf("difficulty %q returned no move", d)
		}
	}
	if _, ok := CustomSearch(p, nil, "3", time.Millisecond); ok {
		t.Fatal("nil rules returned a move")
	}
}
