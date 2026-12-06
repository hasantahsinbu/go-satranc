package ai

import "time"

const (
	PersonaBalanced   = "balanced"
	PersonaAggressive = "aggressive"
	PersonaPositional = "positional"
	PersonaHumanClub  = "human_club"
)

// WithPersona returns an independent per-game profile. Seed 0 preserves the
// legacy synchronized RNG; a nonzero seed creates a search-local RNG.
func WithPersona(base Profile, persona string, seed int64) Profile {
	profile := base
	profile.Seed = seed
	switch persona {
	case PersonaAggressive:
		profile.Name += " · Aggressive Tactician"
		profile.Weights.ActivityBonus += 25
		profile.Weights.KingPressureBonus += 45
		profile.Weights.SpaceBonus += 15
		profile.CaptureScale += 2
	case PersonaPositional:
		profile.Name += " · Positional Master"
		profile.Weights.StructureBonus += 40
		profile.Weights.ActivityBonus += 15
		profile.Weights.SpaceBonus += 30
	case PersonaHumanClub:
		profile.Name += " · Human Club Player"
		level := 5
		for i, candidate := range Levels {
			if candidate.Name == base.Name {
				level = i + 1
				break
			}
		}
		profile.NoiseCP = max(profile.NoiseCP, 150-level*10)
		profile.SampleRate = max(profile.SampleRate, .30)
		profile.RandomLegalRate = 0 // imperfection is score-bounded, never arbitrary
		profile.ExactRootScores = true
		if profile.SelectionMode == "" || profile.SelectionMode == SelectBest {
			profile.SelectionMode = SelectSoftmax3
		}
		profile.Randomness = 0
	default:
		// Balanced Engine is exactly the existing difficulty behavior.
	}
	return profile
}

// HumanClubDelay bounds thinking delay independently of the search budget.
// The server derives the deterministic seed and further clamps it to the clock.
func HumanClubDelay(seed uint64, remaining time.Duration) time.Duration {
	if remaining <= 0 {
		return 0
	}
	delay := 120*time.Millisecond + time.Duration(seed%381)*time.Millisecond
	if cap := remaining / 4; delay > cap {
		delay = cap
	}
	if delay > 500*time.Millisecond {
		delay = 500 * time.Millisecond
	}
	if delay < 0 {
		return 0
	}
	return delay
}
