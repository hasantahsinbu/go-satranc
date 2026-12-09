package tb5

import (
	"os"
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func slowTB5(t *testing.T) {
	if os.Getenv("GO_SATRANC_SLOW_TB5") != "1" {
		t.Skip("exact table build is exercised by --gen-tb5; set GO_SATRANC_SLOW_TB5=1 to run")
	}
}

func TestThreeQueenMateInOne(t *testing.T) {
	slowTB5(t)
	p, err := chess.FromFEN("7k/8/5KQ1/8/8/8/8/8 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	w, d, ok := threeResult(chess.Queen, &p)
	t.Logf("queen table in %v: wdl=%d dtm=%d ok=%v", time.Since(start), w, d, ok)
	if !ok || w != threeWin || d != 1 {
		t.Fatalf("got %d %d %v", w, d, ok)
	}
}
func TestThreePawn(t *testing.T) {
	slowTB5(t)
	p, err := chess.FromFEN("8/8/8/8/8/8/4P3/4K1k1 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	w, d, ok := threeResult(chess.Pawn, &p)
	t.Logf("pawn: %d %d %v", w, d, ok)
}

func TestThreeResultKnownTerminalAndPromotion(t *testing.T) {
	p, err := chess.FromFEN("7k/6Q1/5K2/8/8/8/8/8 b - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	w, d, ok := threeResult(chess.Queen, &p)
	if !ok || w != threeLoss || d != 0 {
		t.Fatalf("KQvK mate = %d %d %v", w, d, ok)
	}
	p, err = chess.FromFEN("7k/P7/2K5/8/8/8/8/8 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	w, _, ok = threeResult(chess.Pawn, &p)
	if !ok || w != threeWin {
		t.Fatalf("KPvK promotion = %d %v", w, ok)
	}
}
