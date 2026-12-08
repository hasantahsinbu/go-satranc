package chess

import "testing"

func TestAttackDetectionZeroAllocations(t *testing.T) {
	p := NewGame()
	sq := ParseSquare("e4")
	allocs := testing.AllocsPerRun(2000, func() {
		_ = IsSquareAttacked(&p, sq, White)
		_ = InCheck(&p)
	})
	if allocs != 0 {
		t.Fatalf("attack detection allocates %.2f/op, want 0", allocs)
	}
}

func TestLegalMoveGenerationAllocationBudget(t *testing.T) {
	p := NewGame()
	allocs := testing.AllocsPerRun(1000, func() {
		_ = GenerateLegalMoves(&p)
	})
	if allocs > 2 {
		t.Fatalf("legal move generation allocates %.2f/op, want <=2", allocs)
	}
}

func BenchmarkIsSquareAttacked(b *testing.B) {
	p := NewGame()
	sq := ParseSquare("e4")
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = IsSquareAttacked(&p, sq, White)
	}
}

func BenchmarkMakeUnmake(b *testing.B) {
	p := NewGame()
	m := GenerateLegalMoves(&p)[0]
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		u := MakeMove(&p, m)
		UnmakeMove(&p, m, u)
	}
}

func BenchmarkFENParse(b *testing.B) {
	pos := NewGame()
	fen := pos.FEN()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = FromFEN(fen)
	}
}
