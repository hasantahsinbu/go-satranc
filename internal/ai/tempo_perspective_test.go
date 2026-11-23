package ai

import (
	"testing"

	"go-satranc/internal/chess"
)

func TestTempoFallbackWhitePerspective(t *testing.T) {
	cfg := Profile{Weights: EvalWeights{TempoBonus: 8}}
	white := applyTempoFallback(Evaluation{}, cfg, chess.White)
	black := applyTempoFallback(Evaluation{}, cfg, chess.Black)
	if white.Centipawns != 8 {
		t.Fatalf("white tempo bonus = %d, want 8", white.Centipawns)
	}
	if black.Centipawns != -8 {
		t.Fatalf("black tempo bonus = %d, want -8 (White POV)", black.Centipawns)
	}
}
