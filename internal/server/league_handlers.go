package server

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

func leagueUser(w http.ResponseWriter, r *http.Request, mgr *Manager) (string, bool) {
	uid := AuthenticatedUserID(mgr, r, "")
	if uid == "" {
		writeJSON(w, http.StatusUnauthorized, APIError{Error: "account required"})
		return "", false
	}
	return uid, true
}

// HandleLeagueMe returns membership, rank and current-week metadata.
func HandleLeagueMe(mgr *Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, APIError{Error: "method not allowed"})
			return
		}
		uid, ok := leagueUser(w, r, mgr)
		if !ok {
			return
		}
		svc := mgr.League()
		m, joined := svc.Membership(uid)
		now := time.Now().UTC()
		resp := map[string]any{"ok": true, "joined": joined, "tierNames": leagueTierNames,
			"weekKey": WeekKey(now), "resetAt": weekStart(now).AddDate(0, 0, 7)}
		if joined {
			rank := 0
			for _, st := range svc.Standings(m.Tier, 100, mgr) {
				if st.UserID == uid {
					rank = st.Rank
					break
				}
			}
			resp["membership"] = m
			resp["rank"] = rank
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// HandleLeagueJoin opts an authenticated account into the league idempotently.
func HandleLeagueJoin(mgr *Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, APIError{Error: "method not allowed"})
			return
		}
		uid, ok := leagueUser(w, r, mgr)
		if !ok {
			return
		}
		m, err := mgr.League().Join(uid)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, APIError{Error: "join failed"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "membership": m})
	}
}

// HandleLeagueStandings lists one tier with deterministic ranks and zones.
func HandleLeagueStandings(mgr *Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, APIError{Error: "method not allowed"})
			return
		}
		tier := 0
		if v := r.URL.Query().Get("tier"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || n > 5 {
				writeJSON(w, http.StatusBadRequest, APIError{Error: "tier must be 0..5"})
				return
			}
			tier = n
		}
		limit := 50
		if v := r.URL.Query().Get("limit"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 100 {
				writeJSON(w, http.StatusBadRequest, APIError{Error: "limit must be 1..100"})
				return
			}
			limit = n
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "tier": tier,
			"tierName": leagueTierNames[tier], "standings": mgr.League().Standings(tier, limit, mgr)})
	}
}

// HandleLeagueHistory returns the last 12 settled weeks for the caller.
func HandleLeagueHistory(mgr *Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, APIError{Error: "method not allowed"})
			return
		}
		uid, ok := leagueUser(w, r, mgr)
		if !ok {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "history": mgr.League().History(uid)})
	}
}

// HandleLeagueConfig returns the public rules and tier list.
func HandleLeagueConfig(mgr *Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, APIError{Error: "method not allowed"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "tiers": leagueTierNames,
			"weekKey": WeekKey(time.Now()), "timezone": "UTC", "points": map[string]int{"win": 3, "draw": 1, "loss": 0},
			"caps": map[string]int{"ratedGamesPerDay": 20, "puzzlePointsPerWeek": 50, "repeatOpponent": 3}})
	}
}

// HandleQuestsToday returns the caller's three deterministic daily quests.
func HandleQuestsToday(mgr *Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, APIError{Error: "method not allowed"})
			return
		}
		uid, ok := leagueUser(w, r, mgr)
		if !ok {
			return
		}
		now := time.Now().UTC()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "dayKey": dayKey(now),
			"resetAt": now.AddDate(0, 0, 1).Truncate(24 * time.Hour), "quests": mgr.Quests().Today(uid)})
	}
}

// HandleQuestsClaim awards a completed quest exactly once.
func HandleQuestsClaim(mgr *Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, APIError{Error: "method not allowed"})
			return
		}
		uid, ok := leagueUser(w, r, mgr)
		if !ok {
			return
		}
		var req struct {
			QuestID string `json:"questId"`
		}
		if err := decode(r, &req); err != nil || strings.TrimSpace(req.QuestID) == "" {
			writeJSON(w, http.StatusBadRequest, APIError{Error: "questId required"})
			return
		}
		reward, err := mgr.Quests().Claim(uid, req.QuestID)
		if err != nil {
			status := http.StatusBadRequest
			if err == errQuestClaimed {
				status = http.StatusConflict
			}
			writeJSON(w, status, APIError{Error: err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "reward": reward})
	}
}
