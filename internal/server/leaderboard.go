package server

import (
	"net/http"
	"sort"
	"strings"
)

// V30-30: per-variant leaderboards built from the same rating store the game
// engine uses. Small samples are flagged explicitly with the Glicko deviation
// from the stored record; no rating is invented or recomputed here.
const leaderboardProvisionalDeviation = 80.0

type LeaderboardEntry struct {
	Rank        int     `json:"rank"`
	UserID      string  `json:"userId"`
	Username    string  `json:"username"`
	Variant     string  `json:"variant"`
	Rating      float64 `json:"rating"`
	Deviation   float64 `json:"deviation"`
	Provisional bool    `json:"provisional"`
}

type leaderboardResponse struct {
	OK         bool               `json:"ok"`
	Error      string             `json:"error,omitempty"`
	Variant    string             `json:"variant,omitempty"`
	Entries    []LeaderboardEntry `json:"entries"`
	IsEstimate bool               `json:"isEstimate"`
	NoteTR     string             `json:"noteTr,omitempty"`
}

func buildLeaderboard(mgr *Manager, variant string) []LeaderboardEntry {
	entries := []LeaderboardEntry{}
	if mgr == nil || mgr.Store() == nil {
		return entries
	}
	users, _ := mgr.Store().ListUsers()
	names := map[string]string{}
	for _, user := range users {
		names[user.ID] = user.Username
	}
	seen := map[string]bool{}
	for _, user := range users {
		ratings, _ := mgr.Store().ListRatings(user.ID)
		for _, rating := range ratings {
			if variant != "" && rating.Variant != variant {
				continue
			}
			key := rating.UserID + "\x00" + rating.Variant
			if seen[key] {
				continue
			}
			seen[key] = true
			entries = append(entries, LeaderboardEntry{
				UserID: rating.UserID, Username: names[rating.UserID],
				Variant: rating.Variant, Rating: rating.Rating, Deviation: rating.Deviation,
				Provisional: rating.Deviation >= leaderboardProvisionalDeviation,
			})
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Rating != entries[j].Rating {
			return entries[i].Rating > entries[j].Rating
		}
		return entries[i].UserID < entries[j].UserID
	})
	for i := range entries {
		entries[i].Rank = i + 1
	}
	return entries
}

func handleLeaderboard(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	variant := strings.TrimSpace(r.URL.Query().Get("variant"))
	entries := buildLeaderboard(mgr, variant)
	writeJSON(w, http.StatusOK, leaderboardResponse{
		OK: true, Variant: variant, Entries: entries, IsEstimate: true,
		NoteTR: "Dereceler Glicko-2 tahminleridir; az örneklemli oyuncular işaretlenir.",
	})
}
