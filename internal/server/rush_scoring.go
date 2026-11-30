package server

import (
	"sort"

	"go-satranc/internal/storage"
)

// rushStreakCap is the documented maximum combo multiplier step.
const rushStreakCap = 10

// ScoreRushEvents is the single authoritative scoring function for Rush and
// Survival. It is pure: it depends only on server-verified events, never on
// client-supplied score, strikes, timestamps or clock readings.
//
// Formula: a solved puzzle awards 10 + min(streak, rushStreakCap)*2 points,
// where streak is the number of consecutive verified solves (the first solve
// has streak 1). A failed puzzle resets the streak and adds one strike.
// Duplicate event IDs are ignored, so an offline queue replay cannot inflate
// a score. Events are processed in (At, EventID) order for determinism.
func ScoreRushEvents(events []storage.RushEvent) (score, strikes int) {
	ordered := append([]storage.RushEvent(nil), events...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].At.Equal(ordered[j].At) {
			return ordered[i].EventID < ordered[j].EventID
		}
		return ordered[i].At.Before(ordered[j].At)
	})
	seen := make(map[string]bool, len(ordered))
	streak := 0
	for _, ev := range ordered {
		if ev.EventID == "" || seen[ev.EventID] {
			continue
		}
		seen[ev.EventID] = true
		switch ev.Outcome {
		case "solved":
			streak++
			bonus := streak
			if bonus > rushStreakCap {
				bonus = rushStreakCap
			}
			score += 10 + bonus*2
		case "failed":
			streak = 0
			strikes++
		}
	}
	return score, strikes
}
