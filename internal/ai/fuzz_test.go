package ai

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func FuzzEvaluateFEN(f *testing.F) {
	for _, seed := range []string{
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
		"8/8/8/8/8/8/8/4K3 w - - 0 1",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, fen string) {
		p, err := chess.FromFEN(fen)
		if err != nil {
			return
		}
		_ = EvaluatePosition(&p)
		_, _ = Analyze(p, Easy, time.Now().Add(time.Millisecond), nil)
	})
}
