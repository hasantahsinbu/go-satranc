package chess

import (
	"strings"
	"testing"
)

func TestAtomicAdjacentKings(t *testing.T) {
	p, err := FromFEN("8/8/8/8/8/8/5k2/4K3 w - - 0 1 +atomic")
	if err != nil {
		t.Fatalf("atomic adjacent-king FEN rejected: %v", err)
	}
	if InCheck(&p) {
		t.Fatal("adjacent kings in Atomic must not give check")
	}
	for _, mv := range GenerateLegalMoves(&p) {
		clone := p.Clone()
		san := MoveToSAN(&clone, mv)
		if strings.Contains(san, "+") || strings.Contains(san, "#") {
			t.Fatalf("spurious check suffix in Atomic SAN: %s", san)
		}
	}
	// The same geometry under standard rules still gives check. Adjacent
	// kings are not a legal strict-FEN position, so build it directly.
	var std Position
	std.Board[squareAt(4, 0)] = WK
	std.Board[squareAt(5, 1)] = BK
	std.STM = White
	std.KingSq[colorIndex(White)] = squareAt(4, 0)
	std.KingSq[colorIndex(Black)] = squareAt(5, 1)
	std.Hash = std.ComputeHash()
	if !InCheck(&std) {
		t.Fatal("standard adjacent kings must give check")
	}
}

func TestAtomicKingExplosionOverridesCheck(t *testing.T) {
	p, err := FromFEN("4k3/3p4/8/8/8/8/4r3/3RK3 w - - 0 1 +atomic")
	if err != nil {
		t.Fatal(err)
	}
	from, to := ParseSquare("d1"), ParseSquare("d7")
	var winning Move
	found := false
	for _, m := range GenerateLegalMoves(&p) {
		if m.From == from && m.To == to {
			winning, found = m, true
		}
	}
	if !found {
		t.Fatal("winning king-explosion capture is missing from legal moves")
	}
	clone := p.Clone()
	u := MakeMove(&clone, winning)
	if u.kingExploded != Black || AtomicWinner(&clone) != White {
		t.Fatalf("explosion result = %v %v, want Black king exploded / White winner", u.kingExploded, AtomicWinner(&clone))
	}
}

func TestAtomicVariantStartup(t *testing.T) {
	p := NewAtomicGame()
	if !p.IsAtomic() || p.Variant != string(VariantAtomic) {
		t.Fatal("not an Atomic position")
	}
	q, err := FromFEN(p.FEN())
	if err != nil {
		t.Fatal(err)
	}
	if !q.IsAtomic() || q.FEN() != p.FEN() {
		t.Fatalf("Atomic FEN round trip failed: %s vs %s", p.FEN(), q.FEN())
	}
}

func TestAtomicExplosionRemovesNearbyPieces(t *testing.T) {
	// White knight on f3 captures a black pawn on e5; explosion at e5 must
	// remove the knight, the pawn, and any non-pawn on adjacent squares.
	// Black rook on d6 and bishop on f6 are adjacent non-pawns -> removed.
	// Black pawn on d5 is a pawn -> survives.
	p, err := FromFEN("4k3/8/3r1b2/3pp3/8/5N2/8/4K3 w - - 0 1 +atomic")
	if err != nil {
		t.Fatal(err)
	}
	mv, ok := findMoveByUCI(&p, "f3e5")
	if !ok {
		t.Fatal("f3e5 not legal")
	}
	u := MakeMove(&p, mv)
	if len(u.exploded) == 0 {
		t.Fatal("no explosion recorded")
	}
	if p.Board[squareAt(5, 2)] != Empty { // f3 knight removed
		t.Fatal("capturing piece not exploded")
	}
	if p.Board[squareAt(3, 5)] != Empty { // d6 rook removed
		t.Fatal("adjacent rook not exploded")
	}
	if p.Board[squareAt(5, 5)] != Empty { // f6 bishop removed
		t.Fatal("adjacent bishop not exploded")
	}
	if p.Board[squareAt(3, 4)] == Empty { // d5 pawn survives
		t.Fatal("adjacent pawn incorrectly removed")
	}
	UnmakeMove(&p, mv, u)
	if p.Board[squareAt(5, 2)] != WN || p.Board[squareAt(3, 5)] != BR || p.Board[squareAt(5, 5)] != BB {
		t.Fatal("unmake did not restore exploded pieces")
	}
}

func TestAtomicKingsCannotCaptureDirectly(t *testing.T) {
	// White king adjacent to a black pawn: the king must not be able to capture.
	p, err := FromFEN("4k3/8/8/8/8/4p3/5K2/8 w - - 0 1 +atomic")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range GenerateLegalMoves(&p) {
		if m.From == squareAt(5, 1) && m.To == squareAt(4, 2) {
			t.Fatal("king was allowed to capture in Atomic")
		}
	}
}

func TestAtomicExplodingOpponentKingWins(t *testing.T) {
	// White knight on c6 can capture a black pawn on b8; the black king is on
	// a8, adjacent to b8, so the explosion removes it and white wins.
	p, err := FromFEN("k7/1p6/3N4/8/8/8/8/4K3 w - - 0 1 +atomic")
	if err != nil {
		t.Fatal(err)
	}
	mv, ok := findMoveByUCI(&p, "d6b7")
	if !ok {
		t.Fatal("d6b7 not legal")
	}
	MakeMove(&p, mv)
	if w := AtomicWinner(&p); w != White {
		t.Fatalf("expected white win after exploding black king, got %v", w)
	}
	if w := VariantWinner(&p); w != White {
		t.Fatalf("VariantWinner miss: %v", w)
	}
}

func TestAtomicSelfExplosionIllegal(t *testing.T) {
	// White knight on a5 captures b7; the white king on a6 is adjacent to b7
	// and would explode. The move must be excluded from legal moves.
	p, err := FromFEN("7k/1p6/K7/N7/8/8/8/8 w - - 0 1 +atomic")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range GenerateLegalMoves(&p) {
		if m.From == squareAt(0, 4) && m.To == squareAt(1, 6) {
			t.Fatal("self-exploding capture was legal")
		}
	}
}
