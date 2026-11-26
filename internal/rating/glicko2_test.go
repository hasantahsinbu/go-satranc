package rating

import (
	"math"
	"testing"
)

func TestGlicko2Directions(t *testing.T) {
	start := New()
	win := Update(start, []Outcome{{Opponent: New(), Score: 1}})
	loss := Update(start, []Outcome{{Opponent: New(), Score: 0}})
	draw := Update(start, []Outcome{{Opponent: New(), Score: 0.5}})
	if win.Rating <= start.Rating {
		t.Fatalf("win did not raise rating: %+v", win)
	}
	if loss.Rating >= start.Rating {
		t.Fatalf("loss did not lower rating: %+v", loss)
	}
	if draw.Rating <= loss.Rating || draw.Rating >= win.Rating {
		t.Fatalf("draw rating %f outside [%f,%f]", draw.Rating, loss.Rating, win.Rating)
	}
	if win.Deviation >= start.Deviation || loss.Deviation >= start.Deviation {
		t.Fatal("deviation did not shrink after a rated game")
	}
	if math.IsNaN(win.Rating) || math.IsNaN(win.Deviation) || math.IsNaN(win.Volatility) {
		t.Fatal("NaN in Glicko-2 result")
	}
}

func TestGlicko2StrongOpponentWinWorthMore(t *testing.T) {
	start := New()
	weak := Rating{Rating: 1300, Deviation: 60, Volatility: 0.06}
	strong := Rating{Rating: 1800, Deviation: 60, Volatility: 0.06}
	beatWeak := Update(start, []Outcome{{Opponent: weak, Score: 1}})
	beatStrong := Update(start, []Outcome{{Opponent: strong, Score: 1}})
	if beatStrong.Rating <= beatWeak.Rating {
		t.Fatalf("strong win undervalued: %f <= %f", beatStrong.Rating, beatWeak.Rating)
	}
}

func TestGlicko2IdlePeriodIncreasesDeviation(t *testing.T) {
	start := New()
	idle := Update(start, nil)
	if idle.Deviation <= start.Deviation {
		t.Fatalf("idle rating period did not increase deviation: %+v", idle)
	}
}
