package rating

import (
	"math"
	"testing"
	"time"
)

// updateWithTimeout runs Update in a goroutine so a non-converging volatility
// iteration fails the test instead of hanging the suite (MINIPRO-6 §2).
func updateWithTimeout(t *testing.T, r Rating, outcomes []Outcome) Rating {
	t.Helper()
	done := make(chan Rating, 1)
	go func() { done <- Update(r, outcomes) }()
	select {
	case got := <-done:
		return got
	case <-time.After(5 * time.Second):
		t.Fatalf("Update did not converge within 5s for %+v against %v", r, outcomes)
		return Rating{}
	}
}

func finiteRating(r Rating) bool {
	return !math.IsNaN(r.Rating) && !math.IsInf(r.Rating, 0) &&
		!math.IsNaN(r.Deviation) && !math.IsInf(r.Deviation, 0) &&
		!math.IsNaN(r.Volatility) && !math.IsInf(r.Volatility, 0)
}

// TestMinipro6GlickmanReferenceExample is the worked example from Glickman's
// "The Glicko2 system" paper: 1500/RD200/σ0.06 (τ=0.5) plays (1400,RD30) won,
// (1550,RD100) lost, (1700,RD300) lost → r≈1464.06, RD≈151.52, σ≈0.05999.
func TestMinipro6GlickmanReferenceExample(t *testing.T) {
	start := Rating{Rating: 1500, Deviation: 200, Volatility: 0.06}
	got := updateWithTimeout(t, start, []Outcome{
		{Opponent: Rating{Rating: 1400, Deviation: 30, Volatility: 0.06}, Score: 1},
		{Opponent: Rating{Rating: 1550, Deviation: 100, Volatility: 0.06}, Score: 0},
		{Opponent: Rating{Rating: 1700, Deviation: 300, Volatility: 0.06}, Score: 0},
	})
	// The paper rounds to 2dp; assert well beyond that rounding noise.
	if math.Abs(got.Rating-1464.06) > 0.05 {
		t.Fatalf("rating %f, want ≈1464.06 (±0.05)", got.Rating)
	}
	if math.Abs(got.Deviation-151.52) > 0.05 {
		t.Fatalf("deviation %f, want ≈151.52 (±0.05)", got.Deviation)
	}
	if math.Abs(got.Volatility-0.05999) > 0.001 {
		t.Fatalf("volatility %f, want ≈0.05999 (±0.001)", got.Volatility)
	}
	t.Logf("glickman example: r=%.4f RD=%.4f sigma=%.6f", got.Rating, got.Deviation, got.Volatility)
}

// TestMinipro6VolatilityConvergesExtreme covers upset/downset extremes where
// the Illinois volatility iteration is most stressed (§2).
func TestMinipro6VolatilityConvergesExtreme(t *testing.T) {
	low := Rating{Rating: 100, Deviation: 350, Volatility: 0.06}
	high := Rating{Rating: 3000, Deviation: 350, Volatility: 0.06}
	cases := []struct {
		name     string
		start    Rating
		outcomes []Outcome
		dir      int // +1 rating must rise, -1 must fall, 0 direction not asserted
	}{
		{"upset win 100 vs 3000", low, []Outcome{{Opponent: Rating{Rating: 3000, Deviation: 50, Volatility: 0.06}, Score: 1}}, 1},
		{"upset loss 3000 vs 100", high, []Outcome{{Opponent: Rating{Rating: 100, Deviation: 50, Volatility: 0.06}, Score: 0}}, -1},
		{"favourite win 3000 vs 100", high, []Outcome{{Opponent: Rating{Rating: 100, Deviation: 50, Volatility: 0.06}, Score: 1}}, 1},
		{"underdog draw 100 vs 3000", low, []Outcome{{Opponent: Rating{Rating: 3000, Deviation: 50, Volatility: 0.06}, Score: 0.5}}, 1},
		{"tight RD upset", Rating{Rating: 1500, Deviation: 30, Volatility: 0.06},
			[]Outcome{{Opponent: Rating{Rating: 2500, Deviation: 30, Volatility: 0.06}, Score: 1}}, 1},
		// Mixed shock series: direction is not asserted (two big wins vs two
		// losses); convergence + finiteness + positive RD/σ are the point.
		{"volatility shock series", Rating{Rating: 1500, Deviation: 100, Volatility: 0.2},
			[]Outcome{
				{Opponent: Rating{Rating: 1200, Deviation: 60, Volatility: 0.06}, Score: 0},
				{Opponent: Rating{Rating: 2800, Deviation: 60, Volatility: 0.06}, Score: 1},
				{Opponent: Rating{Rating: 400, Deviation: 60, Volatility: 0.06}, Score: 0},
				{Opponent: Rating{Rating: 2400, Deviation: 200, Volatility: 0.1}, Score: 1},
			}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := updateWithTimeout(t, tc.start, tc.outcomes)
			if !finiteRating(got) {
				t.Fatalf("non-finite result %+v", got)
			}
			if got.Deviation <= 0 || got.Volatility <= 0 {
				t.Fatalf("non-positive RD/sigma in %+v", got)
			}
			if tc.dir > 0 && got.Rating <= tc.start.Rating {
				t.Fatalf("rating %f did not rise from %f", got.Rating, tc.start.Rating)
			}
			if tc.dir < 0 && got.Rating >= tc.start.Rating {
				t.Fatalf("rating %f did not fall from %f", got.Rating, tc.start.Rating)
			}
		})
	}
}

// TestMinipro6UpdateNeverReturnsNonFinite: corrupt/extreme inputs (as could
// arrive from a damaged rating record) must never poison the result with
// NaN/Inf, and RD/σ must stay positive (§2 edge cases, errors.md BE-21 note).
func TestMinipro6UpdateNeverReturnsNonFinite(t *testing.T) {
	nasty := []struct {
		name     string
		start    Rating
		outcomes []Outcome
	}{
		{"NaN rating", Rating{Rating: math.NaN(), Deviation: 200, Volatility: 0.06}, []Outcome{{Opponent: New(), Score: 1}}},
		{"NaN deviation", Rating{Rating: 1500, Deviation: math.NaN(), Volatility: 0.06}, []Outcome{{Opponent: New(), Score: 1}}},
		{"NaN volatility", Rating{Rating: 1500, Deviation: 200, Volatility: math.NaN()}, []Outcome{{Opponent: New(), Score: 1}}},
		{"Inf rating", Rating{Rating: math.Inf(1), Deviation: 200, Volatility: 0.06}, []Outcome{{Opponent: New(), Score: 0}}},
		{"zero volatility", Rating{Rating: 1500, Deviation: 200, Volatility: 0}, []Outcome{{Opponent: New(), Score: 1}}},
		{"negative volatility", Rating{Rating: 1500, Deviation: 200, Volatility: -0.05}, []Outcome{{Opponent: New(), Score: 1}}},
		{"zero RD", Rating{Rating: 1500, Deviation: 0, Volatility: 0.06}, []Outcome{{Opponent: New(), Score: 1}}},
		{"negative RD", Rating{Rating: 1500, Deviation: -100, Volatility: 0.06}, []Outcome{{Opponent: New(), Score: 1}}},
		{"huge RD", Rating{Rating: 1500, Deviation: 1e308, Volatility: 0.06}, []Outcome{{Opponent: New(), Score: 1}}},
		{"huge volatility", Rating{Rating: 1500, Deviation: 200, Volatility: 1e6}, []Outcome{{Opponent: New(), Score: 1}}},
		{"NaN opponent rating", New(), []Outcome{{Opponent: Rating{Rating: math.NaN(), Deviation: 100, Volatility: 0.06}, Score: 1}}},
		{"zero opponent RD", New(), []Outcome{{Opponent: Rating{Rating: 1500, Deviation: 0, Volatility: 0.06}, Score: 1}}},
		{"NaN score", New(), []Outcome{{Opponent: New(), Score: math.NaN()}}},
		{"score above 1", New(), []Outcome{{Opponent: New(), Score: 2}}},
		{"negative score", New(), []Outcome{{Opponent: New(), Score: -1}}},
		{"idle NaN rating", Rating{Rating: math.NaN(), Deviation: 200, Volatility: 0.06}, nil},
		{"idle zero volatility", Rating{Rating: 1500, Deviation: 200, Volatility: 0}, nil},
	}
	for _, tc := range nasty {
		t.Run(tc.name, func(t *testing.T) {
			got := updateWithTimeout(t, tc.start, tc.outcomes)
			if !finiteRating(got) {
				t.Fatalf("non-finite result %+v", got)
			}
			if got.Deviation <= 0 {
				t.Fatalf("deviation must stay positive, got %+v", got)
			}
			if got.Volatility <= 0 {
				t.Fatalf("volatility must stay positive, got %+v", got)
			}
		})
	}
	// Out-of-range scores clamp to the same outcome as the boundary score.
	win := updateWithTimeout(t, New(), []Outcome{{Opponent: New(), Score: 1}})
	if got := updateWithTimeout(t, New(), []Outcome{{Opponent: New(), Score: 2}}); got != win {
		t.Fatalf("score 2 = %+v, want clamped win %+v", got, win)
	}
	loss := updateWithTimeout(t, New(), []Outcome{{Opponent: New(), Score: 0}})
	if got := updateWithTimeout(t, New(), []Outcome{{Opponent: New(), Score: -1}}); got != loss {
		t.Fatalf("score -1 = %+v, want clamped loss %+v", got, loss)
	}
}

// TestMinipro6RatingPropertiesGrid proves the monotonicity properties of §2
// over a deterministic grid: a win never lowers the rating, a loss never
// raises it, drawing a stronger opponent gains, drawing a weaker loses, and
// beating a stronger opponent is worth at least beating a weaker one.
func TestMinipro6RatingPropertiesGrid(t *testing.T) {
	ratings := []float64{600, 1000, 1500, 2000, 2600}
	devs := []float64{30, 100, 350}
	for _, pr := range ratings {
		for _, pd := range devs {
			start := Rating{Rating: pr, Deviation: pd, Volatility: 0.06}
			prevWinGain := math.Inf(-1)
			for _, orr := range ratings {
				opp := Rating{Rating: orr, Deviation: 100, Volatility: 0.06}
				win := Update(start, []Outcome{{Opponent: opp, Score: 1}})
				loss := Update(start, []Outcome{{Opponent: opp, Score: 0}})
				draw := Update(start, []Outcome{{Opponent: opp, Score: 0.5}})
				if !finiteRating(win) || !finiteRating(loss) || !finiteRating(draw) {
					t.Fatalf("non-finite in grid pr=%v pd=%v orr=%v", pr, pd, orr)
				}
				if win.Rating <= start.Rating {
					t.Fatalf("win lowered rating: start=%+v opp=%+v win=%+v", start, opp, win)
				}
				if loss.Rating >= start.Rating {
					t.Fatalf("loss raised rating: start=%+v opp=%+v loss=%+v", start, opp, loss)
				}
				if orr > pr && draw.Rating <= start.Rating {
					t.Fatalf("draw vs stronger (%v>%v) did not gain: %+v", orr, pr, draw)
				}
				if orr < pr && draw.Rating >= start.Rating {
					t.Fatalf("draw vs weaker (%v<%v) did not lose: %+v", orr, pr, draw)
				}
				if orr == pr && math.Abs(draw.Rating-start.Rating) > 1e-9 {
					t.Fatalf("draw vs identical RD opponent changed rating: %+v -> %+v", start, draw)
				}
				if gain := win.Rating - start.Rating; gain < prevWinGain-1e-12 {
					t.Fatalf("win gain shrank vs stronger opponent: pr=%v opp=%v gain=%f prev=%f", pr, orr, gain, prevWinGain)
				} else {
					prevWinGain = gain
				}
			}
		}
	}
}

// TestMinipro6ZeroSumSymmetry documents the zero-sum structure: with equal
// ratings, deviations and volatilities a decisive game is exactly zero-sum;
// with unequal deviations Glicko-2 is NOT zero-sum (both players can gain, or
// the highly-deviated loser sheds far more than the winner gains).
func TestMinipro6ZeroSumSymmetry(t *testing.T) {
	win := Update(New(), []Outcome{{Opponent: New(), Score: 1}})
	loss := Update(New(), []Outcome{{Opponent: New(), Score: 0}})
	if sum := (win.Rating - 1500) + (loss.Rating - 1500); math.Abs(sum) > 1e-9 {
		t.Fatalf("symmetric game not zero-sum: %+v %+v sum=%f", win, loss, sum)
	}
	steady := Rating{Rating: 1500, Deviation: 50, Volatility: 0.06}
	volatile := Rating{Rating: 1500, Deviation: 300, Volatility: 0.06}
	w := Update(steady, []Outcome{{Opponent: volatile, Score: 1}})
	l := Update(volatile, []Outcome{{Opponent: steady, Score: 0}})
	if sum := (w.Rating - 1500) + (l.Rating - 1500); math.Abs(sum) < 1 {
		t.Fatalf("asymmetric-RD game unexpectedly zero-sum: winner %+v loser %+v sum=%f", w, l, sum)
	}
}

// TestMinipro6FirstGameAndIdle covers the provisional first game and the
// idle-period RD growth for a player who has not played (§2 edge cases).
func TestMinipro6FirstGameAndIdle(t *testing.T) {
	first := Update(New(), []Outcome{{Opponent: New(), Score: 1}})
	if first.Rating <= 1500 || first.Deviation >= 350 || first.Deviation <= 0 {
		t.Fatalf("first win malformed: %+v", first)
	}
	idle := Update(New(), nil)
	if idle.Rating != 1500 || idle.Volatility != 0.06 {
		t.Fatalf("idle period changed rating/volatility: %+v", idle)
	}
	if idle.Deviation <= 350 {
		t.Fatalf("idle period did not grow deviation: %+v", idle)
	}
	// A long-established player (small RD) also drifts back up while idle.
	est := Rating{Rating: 2100, Deviation: 30, Volatility: 0.06}
	if got := Update(est, nil); got.Deviation <= 30 || got.Rating != 2100 {
		t.Fatalf("established idle malformed: %+v", got)
	}
}
