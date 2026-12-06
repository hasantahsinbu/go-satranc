package server

import (
	"crypto/sha256"
	"encoding/binary"
	"strings"

	"go-satranc/internal/ai"
)

type BotPersona struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

var botPersonas = []BotPersona{
	{ID: ai.PersonaBalanced, Name: "Balanced Engine", Description: "Existing engine behavior and evaluation balance."},
	{ID: ai.PersonaAggressive, Name: "Aggressive Tactician", Description: "More activity, initiative and king-pressure weighting."},
	{ID: ai.PersonaPositional, Name: "Positional Master", Description: "More structure, space and long-term piece-placement weighting."},
	{ID: ai.PersonaHumanClub, Name: "Human Club Player", Description: "Bounded score-based imperfection and variable thinking delays."},
}

func normalizePersonaID(value string) (string, bool) {
	key := strings.ToLower(strings.TrimSpace(value))
	key = strings.ReplaceAll(strings.ReplaceAll(key, "-", "_"), " ", "_")
	switch key {
	case "", "balanced", "balanced_engine":
		return ai.PersonaBalanced, true
	case "aggressive", "aggressive_tactician":
		return ai.PersonaAggressive, true
	case "positional", "positional_master":
		return ai.PersonaPositional, true
	case "human", "human_club", "human_club_player":
		return ai.PersonaHumanClub, true
	default:
		return "", false
	}
}

func personaName(id string) string {
	canonical, _ := normalizePersonaID(id)
	for _, persona := range botPersonas {
		if persona.ID == canonical {
			return persona.Name
		}
	}
	return "Balanced Engine"
}

func personaSeed(gameID string) int64 {
	digest := sha256.Sum256([]byte("persona-v1:" + gameID))
	value := binary.BigEndian.Uint64(digest[:8]) & uint64(1<<63-1)
	if value == 0 {
		return 1
	}
	return int64(value)
}

func engineProfile(difficulty, persona, gameID string) ai.Profile {
	canonical, ok := normalizePersonaID(persona)
	if !ok {
		canonical = ai.PersonaBalanced
	}
	return ai.WithPersona(ai.GetLevel(difficulty), canonical, personaSeed(gameID))
}
