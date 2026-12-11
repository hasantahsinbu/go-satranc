package server

import (
	"net/http"
	"strconv"
	"strings"

	"go-satranc/internal/ai"
)

// resolveDifficulty validates a client-supplied difficulty token and maps it
// to an engine profile. Numeric levels ("1".."10") and "levelN" aliases are
// primary; legacy named profiles and personalities remain accepted so existing
// clients keep working. Invalid values are rejected, never defaulted.
func resolveDifficulty(name string) (string, ai.Profile, bool) {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" {
		return "", ai.Profile{}, false
	}
	if profile, ok := ai.GetLevelProfile(key); ok {
		return key, profile, true
	}
	compact := strings.ReplaceAll(strings.ReplaceAll(key, " ", ""), "-", "")
	if profile, ok := ai.GetLevelProfile(compact); ok {
		return compact, profile, true
	}
	if profile, ok := ai.Profiles[key]; ok {
		return key, profile, true
	}
	alias := strings.ReplaceAll(strings.ReplaceAll(key, " ", "_"), "-", "_")
	if profile, ok := ai.Profiles[alias]; ok {
		return alias, profile, true
	}
	return "", ai.Profile{}, false
}

// SetDifficultyLocked changes the engine configuration without touching the
// board, move history or clocks. Any search already in progress is cancelled
// and its generation invalidated, so a late callback can never apply a move
// chosen under the old settings. The caller must NOT hold g.mu.
func (g *Game) SetDifficulty(name string) (ai.Profile, bool) {
	key, profile, ok := resolveDifficulty(name)
	if !ok {
		return ai.Profile{}, false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.Settings.Difficulty = key
	g.level = ai.WithPersona(profile, g.Settings.Persona, personaSeed(g.ID))
	profile = g.level
	g.gen++
	if g.aiCancel != nil {
		g.aiCancel()
		g.aiCancel = nil
	}
	if !g.result.Over && g.pos.STM != g.playerColor {
		// Re-plan with the new profile immediately; no page reload is required.
		g.maybeStartAI()
	}
	g.persistTransitionLocked()
	return profile, true
}

func handleSetDifficulty(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/game/"), "/difficulty")
	var req DifficultyRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid JSON"})
		return
	}
	name := req.Difficulty
	if name == "" && req.Level > 0 {
		name = strconv.Itoa(req.Level)
	}
	key, _, ok := resolveDifficulty(name)
	if !ok {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid difficulty: use 1..10 or a named profile"})
		return
	}
	g, found := mgr.Get(id)
	if !found {
		writeJSON(w, http.StatusNotFound, APIError{Error: "game not found"})
		return
	}
	if !authorizeGame(mgr, r, g, req.SessionToken) {
		writeJSON(w, http.StatusForbidden, APIError{Error: "game owner credential required"})
		return
	}
	profile, ok := g.SetDifficulty(key)
	if !ok {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid difficulty"})
		return
	}
	g.mu.Lock()
	st := g.stateLocked()
	persona := g.Settings.Persona // capture under g.mu; Settings is reset under it
	g.mu.Unlock()
	writeJSON(w, http.StatusOK, DifficultyResponse{
		OK: true, GameID: id, Difficulty: key, Persona: persona, PersonaName: personaName(persona), Name: profile.Name,
		Depth: profile.MaxDepth, TimeBudgetMS: profile.TimeBudget.Milliseconds(),
		TargetElo: profile.TargetElo, State: &st,
	})
}
