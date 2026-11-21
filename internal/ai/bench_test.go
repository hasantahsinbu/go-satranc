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
