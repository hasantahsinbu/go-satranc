package server

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"go-satranc/internal/storage"
)

// ExportResponse carries only explicitly whitelisted user data. Tokens,
// password hashes, host keys and seat credentials are never copied from the
// store records, so an export cannot leak a session.
type ExportResponse struct {
	OK          bool                 `json:"ok"`
	Error       string               `json:"error,omitempty"`
	OwnerID     string               `json:"ownerId"`
	Format      string               `json:"format,omitempty"`
	PGN         string               `json:"pgn,omitempty"`
	Games       []exportedGame       `json:"games,omitempty"`
	Repertoires []exportedRepertoire `json:"repertoires,omitempty"`
	Analyses    []exportedAnalysis   `json:"analyses,omitempty"`
	Redacted    []string             `json:"redactedFields"`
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
		writeJSON(w, http.StatusUnauthorized, ExportResponse{Error: "Bu işlem için giriş yapılmalı"})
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

// V30-47: authenticated, redacted personal backup. Only records owned by the
// caller leave the process; session credentials never appear in the archive.
type backupResponse struct {
	OK       bool                   `json:"ok"`
	Error    string                 `json:"error,omitempty"`
	OwnerID  string                 `json:"ownerId,omitempty"`
	Archive  *storage.BackupArchive `json:"archive,omitempty"`
	Redacted []string               `json:"redacted,omitempty"`
}

func backupOwner(r *http.Request, mgr *Manager, explicit string) string {
	token := strings.TrimSpace(explicit)
	if token == "" {
		if cookie, err := r.Cookie(sessionCookieName); err == nil {
			token = cookie.Value
		}
	}
	identity := IdentityFromToken(mgr.Sessions(), token)
	return identity
}

func filterBackupForOwner(in storage.BackupArchive, owner string) storage.BackupArchive {
	out := storage.BackupArchive{Version: in.Version, CreatedAt: in.CreatedAt}
	for _, u := range in.Users {
		if u.ID == owner {
			out.Users = append(out.Users, u)
		}
	}
	for _, g := range in.Games {
		if g.WhiteID == owner || g.BlackID == owner {
			out.Games = append(out.Games, g)
		}
	}
	gameIDs := map[string]bool{}
	for _, g := range out.Games {
		gameIDs[g.ID] = true
	}
	for _, ev := range in.Events {
		if gameIDs[ev.GameID] {
			out.Events = append(out.Events, ev)
		}
	}
	for _, rating := range in.Ratings {
		if rating.UserID == owner {
			out.Ratings = append(out.Ratings, rating)
		}
	}
	for _, tournament := range in.Tournaments {
		if tournament.HostID == owner {
			out.Tournaments = append(out.Tournaments, tournament)
		}
	}
	for _, analysis := range in.Analyses {
		if analysis.UserID == owner {
			out.Analyses = append(out.Analyses, analysis)
		}
	}
	for _, repertoire := range in.Repertoires {
		if repertoire.OwnerID == owner {
			out.Repertoires = append(out.Repertoires, repertoire)
		}
	}
	for _, review := range in.Reviews {
		if review.OwnerID == owner {
			out.Reviews = append(out.Reviews, review)
		}
	}
	for _, progress := range in.PuzzleProgress {
		if progress.UserID == owner {
			out.PuzzleProgress = append(out.PuzzleProgress, progress)
		}
	}
	for _, study := range in.Studies {
		if study.OwnerID == owner {
			out.Studies = append(out.Studies, study)
		}
	}
	for _, session := range in.RushSessions {
		if session.OwnerID == owner {
			out.RushSessions = append(out.RushSessions, session)
		}
	}
	for _, best := range in.RushBests {
		if best.OwnerID == owner {
			out.RushBests = append(out.RushBests, best)
		}
	}
	for _, puzzle := range in.CustomPuzzles {
		if puzzle.OwnerID == owner {
			out.CustomPuzzles = append(out.CustomPuzzles, puzzle)
		}
	}
	for _, article := range in.Articles {
		if article.OwnerID == owner {
			out.Articles = append(out.Articles, article)
		}
	}
	for _, reaction := range in.ArticleReactions {
		if reaction.UserID == owner {
			out.ArticleReactions = append(out.ArticleReactions, reaction)
		}
	}
	for _, comment := range in.ArticleComments {
		if comment.AuthorID == owner {
			out.ArticleComments = append(out.ArticleComments, comment)
		}
	}
	// The checksum covers the filtered payload, not the source archive.
	out.Checksum = ""
	if sum, err := storage.BackupChecksumFor(out); err == nil {
		out.Checksum = sum
	}
	return out
}

func handleBackupExport(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	owner := backupOwner(r, mgr, strings.TrimSpace(r.URL.Query().Get("sessionToken")))
	if owner == "" {
		writeJSON(w, http.StatusUnauthorized, backupResponse{Error: "Bu işlem için giriş yapılmalı"})
		return
	}
	if mgr.Store() == nil {
		writeJSON(w, http.StatusServiceUnavailable, backupResponse{Error: "storage unavailable"})
		return
	}
	archive, err := storage.CreateBackup(mgr.Store(), time.Now())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, backupResponse{Error: "backup failed"})
		return
	}
	filtered := filterBackupForOwner(archive, owner)
	Audit(owner, "backup.export", map[string]any{"games": len(filtered.Games), "ownerId": owner})
	writeJSON(w, http.StatusOK, backupResponse{
		OK: true, OwnerID: owner, Archive: &filtered,
		Redacted: []string{"sessionToken", "passwordHash", "seatToken"},
	})
}

func handleBackupImport(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req struct {
		Archive      storage.BackupArchive `json:"archive"`
		SessionToken string                `json:"sessionToken,omitempty"`
	}
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, backupResponse{Error: "invalid JSON"})
		return
	}
	owner := backupOwner(r, mgr, req.SessionToken)
	if owner == "" {
		writeJSON(w, http.StatusUnauthorized, backupResponse{Error: "Bu işlem için giriş yapılmalı"})
		return
	}
	if err := storage.VerifyBackup(req.Archive); err != nil {
		writeJSON(w, http.StatusBadRequest, backupResponse{Error: err.Error()})
		return
	}
	// Refuse any foreign record instead of partially importing someone else's
	// data; this is the cross-user authorization gate.
	if err := storage.RestoreRecordsForOwner(mgr.Store(), req.Archive, owner); err != nil {
		writeJSON(w, http.StatusForbidden, backupResponse{Error: err.Error()})
		return
	}
	Audit(owner, "backup.import", map[string]any{"ownerId": owner})
	writeJSON(w, http.StatusOK, backupResponse{OK: true, OwnerID: owner})
}
