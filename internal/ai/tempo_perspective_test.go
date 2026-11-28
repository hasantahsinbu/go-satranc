package ai

import (
	"testing"

	"go-satranc/internal/chess"
)

func TestTempoFallbackWhitePerspective(t *testing.T) {
	cfg := Profile{Weights: EvalWeights{TempoBonus: 8}}
	white := applyTempoFallback(Evaluation{}, cfg, chess.White)
	black := applyTempoFallback(Evaluation{}, cfg, chess.Black)
	if white.Centipawns != 0 || black.Centipawns != 0 {
		t.Fatalf("zero evaluation was fabricated: white=%d black=%d", white.Centipawns, black.Centipawns)
	}
}
