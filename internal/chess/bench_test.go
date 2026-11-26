package chess

import "testing"

var benchFENs = []string{
	"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
	"r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1",
	"8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1",
}

func BenchmarkGenerateLegalMoves(b *testing.B) {
	p, err := FromFEN(benchFENs[1])
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		moves := GenerateLegalMoves(&p)
		if len(moves) == 0 {
			b.Fatal("no legal moves")
		}
	}
}

func BenchmarkFromFEN(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p, err := FromFEN(benchFENs[i%len(benchFENs)])
		if err != nil {
			b.Fatal(err)
		}
		if p.Hash == 0 {
			b.Fatal("empty hash")
		}
	}
}

func BenchmarkComputeHash(b *testing.B) {
	p, err := FromFEN(benchFENs[1])
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if computeHash(&p) == 0 {
			b.Fatal("empty hash")
		}
	}
}
