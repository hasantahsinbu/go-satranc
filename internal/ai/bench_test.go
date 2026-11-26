package ai

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func BenchmarkIterativeDeepeningTT(b *testing.B) {
	p, _ := chess.FromFEN("r1bqkbnr/pppp1ppp/2n5/4p3/4P3/5N2/PPPP1PPP/RNBQKB1R w KQkq - 2 3")
	cfg := Profile{
		Name: "Bench", MaxDepth: 8, TimeBudget: 2 * time.Second,
		UseKillers: true, UseQuiescence: true, QuiescenceDepth: 2, MaxCheckPlies: 4,
		UseNullMove: true, NullReduction: 3, LMRMinMove: 4, LMRMinDepth: 3,
		CaptureScale: 16, HistoryScale: 1, UseHistory: true,
	}
	for i := 0; i < b.N; i++ {
		ClearTT()
		res := IterativeDeepening(p, cfg, time.Now().Add(2*time.Second), nil)
		if res.Nodes > 0 && TTFill() == 0 {
			b.Fatal("TT was not populated")
		}
	}
}

func BenchmarkEvaluatePosition(b *testing.B) {
	p, _ := chess.FromFEN("r1bqkbnr/pppp1ppp/2n5/4p3/4P3/5N2/PPPPPPPP/RNBQKB1R w KQkq - 2 3")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if EvaluatePosition(&p).Centipawns == 0 {
			b.Fatal("empty evaluation")
		}
	}
}

func BenchmarkTTProbeStore(b *testing.B) {
	ClearTT()
	key := uint64(0xBEEFCAFE)
	entry := ttEntry{key: key, depth: 4, score: 42, flag: ttExact}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		TTStore(entry)
		if _, _, _, found := TTProbe(key, 4, -INF, INF, 0); !found {
			b.Fatal("TT probe miss")
		}
	}
}

func BenchmarkOrderMoves(b *testing.B) {
	p, _ := chess.FromFEN("r1bqkbnr/pppp1ppp/2n5/4p3/4P3/5N2/PPPPPPPP/RNBQKB1R w KQkq - 2 3")
	moves := chess.GenerateLegalMoves(&p)
	s := &searchCtx{cfg: Profile{CaptureScale: 16, UseKillers: true, UseHistory: true}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ordered := append([]chess.Move(nil), moves...)
		orderMoves(s, &p, ordered, 0, chess.Move{})
	}
}
