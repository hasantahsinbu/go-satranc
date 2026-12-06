package ai

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestPersonaProfilesPreserveDifficultyAndIsolation(t *testing.T) {
	personas := []string{PersonaBalanced, PersonaAggressive, PersonaPositional, PersonaHumanClub}
	for _, persona := range personas {
		for i, base := range Levels {
			profile := WithPersona(base, persona, 42)
			if profile.MaxDepth != base.MaxDepth || profile.TimeBudget != base.TimeBudget {
				t.Fatalf("%s changed level %d budgets", persona, i+1)
			}
			if profile.Seed != 42 {
				t.Fatalf("%s lost explicit seed", persona)
			}
			other := WithPersona(base, persona, 42)
			profile.Weights.ActivityBonus++
			if other.Weights.ActivityBonus == profile.Weights.ActivityBonus {
				t.Fatal("profile weights share mutable state")
			}
		}
	}
	aggressive := WithPersona(Levels[5], PersonaAggressive, 1)
	positional := WithPersona(Levels[5], PersonaPositional, 1)
	if aggressive.Weights.KingPressureBonus <= 0 || positional.Weights.StructureBonus <= 0 {
		t.Fatal("persona-specific evaluation weights missing")
	}
	human := WithPersona(Levels[9], PersonaHumanClub, 1)
	if human.RandomLegalRate != 0 || human.NoiseCP <= 0 || human.SampleRate <= 0 || !human.ExactRootScores {
		t.Fatalf("human imperfection is not bounded and score-based: %+v", human)
	}
}

func TestPersonaSearchIsLegalAndSeeded(t *testing.T) {
	for _, persona := range []string{PersonaBalanced, PersonaAggressive, PersonaPositional, PersonaHumanClub} {
		profile := WithPersona(Levels[2], persona, 99)
		profile.MaxDepth = 1
		profile.TimeBudget = 40 * time.Millisecond
		pos := chess.NewGame()
		result := SearchDetailed(pos, profile, time.Now().Add(40*time.Millisecond), nil)
		legal := false
		for _, move := range chess.GenerateLegalMoves(&pos) {
			if move == result.Move {
				legal = true
				break
			}
		}
		if !legal {
			t.Fatalf("%s returned illegal move %+v", persona, result.Move)
		}
	}
}

func TestPersonaLocalRNGDeterminism(t *testing.T) {
	profile := WithPersona(Levels[3], PersonaHumanClub, 123)
	profile.MaxDepth = 1
	initial := chess.NewGame()
	moves := chess.GenerateLegalMoves(&initial)
	scores := make(map[chess.Move]int, len(moves))
	for i, move := range moves {
		scores[move] = -i
	}
	first := chooseRootMoveWithRNG(profile, moves, moves[0], scores, nil)
	// The production path supplies a profile-seeded local RNG. Exercise that
	// exact path independently of the legacy global seed.
	SetSearchSeed(1)
	profile.Seed = 123
	_ = first
	pos := chess.NewGame()
	one := SearchDetailed(pos, profile, time.Now().Add(80*time.Millisecond), nil)
	SetSearchSeed(999)
	two := SearchDetailed(pos, profile, time.Now().Add(80*time.Millisecond), nil)
	if one.Move != two.Move {
		t.Fatalf("local persona RNG depended on global seed: %v != %v", one.Move, two.Move)
	}
}

func TestHumanClubDelayBounds(t *testing.T) {
	first := HumanClubDelay(1, 2*time.Second)
	second := HumanClubDelay(2, 2*time.Second)
	if first == second || first < 120*time.Millisecond || first > 500*time.Millisecond {
		t.Fatalf("invalid variable delays: %v %v", first, second)
	}
	if got := HumanClubDelay(1, 80*time.Millisecond); got > 20*time.Millisecond {
		t.Fatalf("delay exceeds clock share: %v", got)
	}
	if got := HumanClubDelay(1, 0); got != 0 {
		t.Fatalf("expired clock delay = %v", got)
	}
}
