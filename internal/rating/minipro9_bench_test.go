package rating

import "testing"

// BenchmarkRatingUpdate measures one Glicko-2 period update with several
// outcomes (the hot path behind a finished rated game).
func BenchmarkRatingUpdate(b *testing.B) {
	r := Rating{Rating: 1500, Deviation: 120, Volatility: 0.06}
	outcomes := []Outcome{
		{Opponent: Rating{Rating: 1600, Deviation: 100, Volatility: 0.05}, Score: 1},
		{Opponent: Rating{Rating: 1400, Deviation: 150, Volatility: 0.06}, Score: 0.5},
		{Opponent: Rating{Rating: 1500, Deviation: 80, Volatility: 0.05}, Score: 0},
		{Opponent: Rating{Rating: 1700, Deviation: 200, Volatility: 0.07}, Score: 1},
		{Opponent: Rating{Rating: 1300, Deviation: 60, Volatility: 0.04}, Score: 0.5},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := Update(r, outcomes)
		if out.Deviation <= 0 {
			b.Fatal("non-positive deviation")
		}
	}
}
