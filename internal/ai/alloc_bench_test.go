package ai

import (
	"testing"

	"go-satranc/internal/chess"
)

func TestEvaluatePositionZeroAllocations(t *testing.T) {
	p := chess.NewGame()
	allocs := testing.AllocsPerRun(2000, func() {
		_ = Evaluate(&p)
	})
	if allocs != 0 {
		t.Fatalf("evaluate allocates %.2f/op, want 0", allocs)
	}
}
