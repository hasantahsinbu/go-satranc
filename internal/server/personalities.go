package server

import (
	"sort"
	"strings"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
)

// PersonalityDTO exposes the knobs that make each bot distinct. No internal
// evaluation table is exposed; only configuration values are shown.
type PersonalityDTO struct {
	Key          string  `json:"key"`
	Name         string  `json:"name"`
	MaxDepth     int     `json:"maxDepth"`
	TimeBudgetMS int64   `json:"timeBudgetMs"`
	Randomness   float64 `json:"randomness"`
	BookBias     float64 `json:"bookBias"`
	Risk         float64 `json:"risk"`
	TempoBonus   int     `json:"tempoBonus"`
}

type PersonalitiesResponse struct {
	OK            bool             `json:"ok"`
	Personalities []PersonalityDTO `json:"personalities"`
}

var personalityKeys = []string{
	"aggressive_gambiteer", "solid_positional", "tactical_hunter",
	"endgame_specialist", "fast_blitz", "adaptive_rating_based",
}

// ResolvePersonality maps a difficulty string to its independent profile.
// Unknown names keep the existing medium default, so legacy clients still work.
func ResolvePersonality(name string) ai.Profile {
	key := strings.ToLower(strings.TrimSpace(name))
	key = strings.ReplaceAll(key, " ", "_")
	key = strings.ReplaceAll(key, "-", "_")
	if key == "" {
		return ai.Medium
	}
	if profile, ok := ai.Profiles[key]; ok {
		return profile
	}
	return ai.GetProfile(key)
}

func personalityDTO(key string) PersonalityDTO {
	p := ai.Profiles[key]
	return PersonalityDTO{
		Key: key, Name: p.Name, MaxDepth: p.MaxDepth,
		TimeBudgetMS: p.TimeBudget.Milliseconds(), Randomness: p.Randomness,
		BookBias: p.BookBias, Risk: p.Risk, TempoBonus: p.Weights.TempoBonus,
	}
}

func Personalities() []PersonalityDTO {
	out := make([]PersonalityDTO, 0, len(personalityKeys))
	for _, key := range personalityKeys {
		out = append(out, personalityDTO(key))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// personalityBookMove lets book preference differ per bot. A bias of zero
// disables book moves entirely; positive values use the shared tested book
// with the game's repetition history.
func personalityBookMove(level ai.Level, pos *chess.Position, history map[uint64]int) (chess.Move, bool) {
	if level.BookBias <= 0 {
		return chess.Move{}, false
	}
	return ai.BookMoveWithHistory(*pos, history)
}

// personalityBudget scales the clock-aware allocation by the bot's time usage.
// Riskier, quick profiles spend less; deeper profiles may use the full budget.
func personalityBudget(budget time.Duration, level ai.Level) time.Duration {
	if budget <= 0 {
		return 0
	}
	scale := 0.75 + level.Risk*0.25
	scaled := time.Duration(float64(budget) * scale)
	if scaled < 10*time.Millisecond {
		scaled = 10 * time.Millisecond
	}
	if scaled > budget {
		scaled = budget
	}
	return scaled
}
