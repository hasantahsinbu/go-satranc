//go:build heavy

package chess

import (
	"testing"
	"time"
)

// TestPerftHeavyStartPositionD5 is the heaviest reference count in the
// MINIPRO-1 table (starting position, depth 5 = 4,865,609 nodes). It lives
// behind the `heavy` build tag so a phone run can stay short:
//
//	go test -tags=heavy ./internal/chess/ -run TestPerftHeavy -count=1
//
// Without -short the same count is also covered by TestPerftStartPosition;
// this tag-gated copy additionally forces it under -short on demand.
func TestPerftHeavyStartPositionD5(t *testing.T) {
	p := NewGame()
	start := time.Now()
	got := perft(&p, 5)
	t.Logf("startpos depth 5: got %d want 4865609 (%s)", got, time.Since(start))
	if got != 4865609 {
		t.Fatalf("startpos perft(5) = %d, want 4865609", got)
	}
}
