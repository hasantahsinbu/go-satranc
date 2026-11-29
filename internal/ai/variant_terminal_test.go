package ai

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestVariantPositionsAreNotDeadByMaterial(t *testing.T) {
	for _, fen := range []string{
		"8/8/8/8/8/8/6k1/4K1N1 w - - 0 1 +koth",
		"8/8/8/8/8/8/6k1/4K1N1 w - - 0 1 +0+0",
	} {
		p, err := chess.FromFEN(fen)
		if err != nil {
			t.Fatal(err)
		}
		if !chess.InsufficientMaterial(&p) {
			t.Errorf("fixture is not thin material: %s", fen)
		}
		if p.IsStandardChess() {
			t.Errorf("variant treated as standard: %s", fen)
		}
	}
}

func TestKOTHSearchWithBareKingsSeeksCenter(t *testing.T) {
	p, err := chess.FromFEN("8/8/8/8/8/2K5/8/4k3 w - - 0 1 +koth")
	if err != nil {
		t.Fatal(err)
	}
	mv := Search(p, Hard, time.Now().Add(300*time.Millisecond))
	if mv.From != chess.ParseSquare("c3") || mv.To != chess.ParseSquare("d4") {
		t.Fatalf("expected c3d4 KOTH win, got %s%s", chess.SquareName(mv.From), chess.SquareName(mv.To))
	}
}

// TestVariantTerminalScoring asserts that variant win conditions become
// decisive scores in search, not quiet evaluations. KOTH reaching the centre
// and Three-Check's third check both terminate the game.
func TestVariantTerminalScoring(t *testing.T) {
	koth, err := chess.FromFEN("8/8/8/8/8/2K5/8/4k3 w - - 0 1 +koth")
	if err != nil {
		t.Fatal(err)
	}
	if score, terminal := variantTerminalScore(&koth, 3); terminal {
		t.Fatalf("KOTH position before reaching the centre is terminal: %d", score)
	}
	u := chess.MakeMove(&koth, chess.Move{From: chess.ParseSquare("c3"), To: chess.ParseSquare("d4")})
	score, terminal := variantTerminalScore(&koth, 3)
	chess.UnmakeMove(&koth, chess.Move{From: chess.ParseSquare("c3"), To: chess.ParseSquare("d4")}, u)
	if !terminal {
		t.Fatal("KOTH king reaching the centre did not produce a terminal score")
	}
	// After White's centre move it is Black's turn, so the score is from
	// Black's perspective: White's win is negative for the side to move.
	if score != -MATE+3 {
		t.Fatalf("KOTH terminal score = %d, want %d", score, -MATE+3)
	}

	standard, err := chess.FromFEN("6k1/5ppp/8/8/8/8/5PPP/R5K1 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	if _, terminal := variantTerminalScore(&standard, 0); terminal {
		t.Fatal("standard position reported a variant terminal")
	}
}

// TestThreeCheckEvalBounded guards the q-leaf allocation budget. The
// Three-Check checking-potential term used to regenerate and make/unmake every
// legal move for every checking candidate; it now scans at most
// maxThreeCheckScanMoves moves with a direct king-attack test.
func TestThreeCheckEvalBounded(t *testing.T) {
	pos, err := chess.FromFEN("r3k2r/ppp2ppp/2n2n2/3pp3/8/2N2N2/PPP2PPP/R3K2R b KQkq - 0 8 +0+0")
	if err != nil {
		t.Fatal(err)
	}
	cfg := Analysis
	allocs := testing.AllocsPerRun(200, func() { _ = evaluateForSearch(&pos, cfg) })
	if allocs > 8 {
		t.Fatalf("Three-Check leaf allocations = %v/op, want <= 8", allocs)
	}
	if score := evaluateForSearch(&pos, cfg); score == 0 {
		t.Fatal("Three-Check leaf returned no score")
	}
}
