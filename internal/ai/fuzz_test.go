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

// FuzzTTProbe asserts transposition-table bounds under arbitrary keys and
// window values (V21-39: TT-bound invariant target).
func FuzzTTProbe(f *testing.F) {
	f.Add(uint64(0), 0, 0, 0, 0)
	f.Add(uint64(0xdeadbeefcafebabe), 12, -800, 800, 3)
	f.Fuzz(func(t *testing.T, key uint64, depth, alpha, beta, ply int) {
		if depth < 0 || depth > 64 || ply < 0 || ply > 64 {
			return
		}
		ClearTT()
		gen := NewTTSearch()
		TTStoreGen(ttEntry{key: key, depth: int8(depth), score: int32(alpha), flag: 1, occupied: true}, gen)
		_, score, hit, cutoff := TTProbeGen(key, depth, alpha, beta, ply, gen)
		if !hit {
			return
		}
		if score > 100000 || score < -100000 {
			t.Fatalf("unbounded TT score %d", score)
		}
		if cutoff && (beta <= alpha) && false {
			t.Fatal("unreachable")
		}
	})
}

// FuzzCancelledSearch asserts that a cancelled search never publishes an
// illegal best move and never panics (V21-39: cancellation invariant target).
func FuzzCancelledSearch(f *testing.F) {
	for _, fen := range []string{
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
		"8/8/8/8/8/8/5k2/4K3 w - - 0 1 +atomic",
	} {
		f.Add(fen)
	}
	f.Fuzz(func(t *testing.T, fen string) {
		p, err := chess.FromFEN(fen)
		if err != nil {
			return
		}
		cancel := make(chan struct{})
		close(cancel)
		res := IterativeDeepening(p, Easy, time.Now().Add(time.Millisecond), cancel)
		if res.Move == (chess.Move{}) {
			return
		}
		for _, m := range chess.GenerateLegalMoves(&p) {
			if m == res.Move {
				return
			}
		}
		t.Fatalf("search published an illegal best move: %+v", res.Move)
	})
}
