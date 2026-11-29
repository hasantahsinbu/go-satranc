package server

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
)

// ExportResponse carries only explicitly whitelisted user data. Tokens,
// password hashes, host keys and seat credentials are never copied from the
// store records, so an export cannot leak a session.
type ExportResponse struct {
	OK          bool                     `json:"ok"`
	Error       string                   `json:"error,omitempty"`
	OwnerID     string                   `json:"ownerId"`
	Format      string                   `json:"format,omitempty"`
	PGN         string                   `json:"pgn,omitempty"`
	Games       []exportedGame           `json:"games,omitempty"`
	Repertoires []exportedRepertoire     `json:"repertoires,omitempty"`
	Analyses    []exportedAnalysis       `json:"analyses,omitempty"`
	Redacted    []string                 `json:"redactedFields"`
}

type exportedGame struct {
	ID      string `json:"id"`
	Variant string `json:"variant"`
	Result  string `json:"result"`
	PGN     string `json:"pgn"`
}

type exportedRepertoire struct {
	ID      string `json:"id"`
	Color   string `json:"color"`
	Name    string `json:"name"`
	PGN     string `json:"pgn"`
	Version uint64 `json:"version"`
}

type exportedAnalysis struct {
	ID      string `json:"id"`
	Variant string `json:"variant"`
	Tree    string `json:"tree"`
}

var exportRedactedFields = []string{
	"sessionToken", "seatToken", "hostKey", "passwordHash", "emailHash", "clientId", "playerToken",
}

// exportIdentity requires a server-issued identity: unlike training data,
// personal data export must never fall back to the shared guest owner.
func exportIdentity(r *http.Request, mgr *Manager) (string, bool) {
	token := ""
	if req := r.URL.Query().Get("token"); req != "" {
		token = req
	} else if cookie, err := r.Cookie(sessionCookieName); err == nil {
		token = cookie.Value
	}
	identity := IdentityFromToken(mgr.Sessions(), token)
	return identity, identity != ""
}

func handleExport(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	owner, ok := exportIdentity(r, mgr)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, ExportResponse{Error: "authentication required"})
		return
	}
	format := r.URL.Query().Get("format")
	if format == "" {
		format = "json"
	}
	if format != "json" && format != "pgn" {
		writeJSON(w, http.StatusBadRequest, ExportResponse{Error: "format must be json or pgn"})
		return
	}
	resp := ExportResponse{
		OK: true, OwnerID: owner, Format: format,
		Games: []exportedGame{}, Repertoires: []exportedRepertoire{},
		Analyses: []exportedAnalysis{}, Redacted: append([]string(nil), exportRedactedFields...),
	}
	store := mgr.Store()
	if store == nil {
		writeJSON(w, http.StatusServiceUnavailable, ExportResponse{Error: "storage unavailable"})
		return
	}
	games, err := store.ListGames()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, ExportResponse{Error: "storage error"})
		return
	}
	for _, game := range games {
		if game.WhiteID != owner && game.BlackID != owner {
			continue
		}
		resp.Games = append(resp.Games, exportedGame{
			ID: game.ID, Variant: game.Variant, Result: game.Result, PGN: game.PGN,
		})
	}
	sort.Slice(resp.Games, func(i, j int) bool { return resp.Games[i].ID < resp.Games[j].ID })

	repertoires, err := store.ListRepertoires(owner)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, ExportResponse{Error: "storage error"})
		return
	}
	for _, rep := range repertoires {
		resp.Repertoires = append(resp.Repertoires, exportedRepertoire{
			ID: rep.ID, Color: rep.Color, Name: rep.Name, PGN: rep.PGN, Version: rep.Version,
		})
	}
	sort.Slice(resp.Repertoires, func(i, j int) bool { return resp.Repertoires[i].ID < resp.Repertoires[j].ID })

	analyses, err := store.ListAnalyses(owner)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, ExportResponse{Error: "storage error"})
		return
	}
	for _, analysis := range analyses {
		resp.Analyses = append(resp.Analyses, exportedAnalysis{
			ID: analysis.ID, Variant: analysis.Variant, Tree: analysis.Tree,
		})
	}
	sort.Slice(resp.Analyses, func(i, j int) bool { return resp.Analyses[i].ID < resp.Analyses[j].ID })

	if format == "pgn" {
		var b strings.Builder
		for _, game := range resp.Games {
			b.WriteString(strings.TrimSpace(game.PGN))
			b.WriteString("\n\n")
		}
		for _, rep := range resp.Repertoires {
			fmt.Fprintf(&b, "[Event %q]\n[Color %q]\n\n%s\n\n", rep.Name, rep.Color, strings.TrimSpace(rep.PGN))
		}
		resp.PGN = b.String()
	}
	writeJSON(w, http.StatusOK, resp)
}
