package chess

import (
	"math/rand"
	"testing"
)

// MINIPRO-9 baseline benchmarks. BenchmarkMoveGen / BenchmarkPerft /
// BenchmarkSAN / BenchmarkPGNParse complete the requested set alongside the
// pre-existing BenchmarkMakeUnmake, BenchmarkFENParse, BenchmarkFromFEN,
// BenchmarkGenerateLegalMoves and BenchmarkComputeHash.

func BenchmarkMoveGen(b *testing.B) {
	p, err := FromFEN(benchFENs[1])
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if len(GenerateLegalMoves(&p)) != 48 {
			b.Fatal("unexpected kiwipete move count")
		}
	}
}

func BenchmarkPerft(b *testing.B) {
	cases := []struct {
		name string
		fen  string
		want uint64
	}{
		{"StartD4", benchFENs[0], 197281},
		{"KiwipeteD4", benchFENs[1], 4085603},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			p, err := FromFEN(tc.fen)
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if got := perft(&p, 4); got != tc.want {
					b.Fatalf("perft(4) = %d, want %d", got, tc.want)
				}
			}
		})
	}
}

func BenchmarkSAN(b *testing.B) {
	p, err := FromFEN(benchFENs[1])
	if err != nil {
		b.Fatal(err)
	}
	moves := GenerateLegalMoves(&p)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, m := range moves {
			if san := MoveToSAN(&p, m); len(san) == 0 {
				b.Fatal("empty SAN")
			}
		}
	}
	b.ReportMetric(float64(len(moves)), "moves/op-call")
}

// benchmarkPGNText builds one long, fully legal game (fixed seed) so
// BenchmarkPGNParse measures replay of hundreds of plies, not a toy line.
func benchmarkPGNText(b *testing.B) string {
	b.Helper()
	p := NewGame()
	rng := rand.New(rand.NewSource(20261211))
	var sans []string
	for ply := 0; ply < 240; ply++ {
		moves := GenerateLegalMoves(&p)
		if len(moves) == 0 {
			break
		}
		m := moves[rng.Intn(len(moves))]
		sans = append(sans, MoveToSAN(&p, m))
		MakeMove(&p, m)
		if p.NoLegalMoves() {
			break
		}
	}
	if len(sans) < 100 {
		b.Fatalf("generated PGN too short: %d plies", len(sans))
	}
	return ExportPGN(PGNInfo{Event: "MINIPRO-9 bench", Moves: sans, Result: "*"})
}

func BenchmarkPGNParse(b *testing.B) {
	pgn := benchmarkPGNText(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		g, err := ParsePGN(pgn)
		if err != nil {
			b.Fatal(err)
		}
		if len(g.Moves) == 0 {
			b.Fatal("no moves parsed")
		}
	}
}

func BenchmarkFENGenerate(b *testing.B) {
	p, err := FromFEN(benchFENs[1])
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if len(p.FEN()) == 0 {
			b.Fatal("empty FEN")
		}
	}
}
