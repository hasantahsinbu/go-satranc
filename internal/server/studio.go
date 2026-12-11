package server

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"sort"
	"strings"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

type studioRequest struct {
	FEN  string `json:"fen"`
	PGN  string `json:"pgn"`
	Tree string `json:"tree"`
}

type studioResponse struct {
	OK      bool              `json:"ok"`
	Error   string            `json:"error,omitempty"`
	Info    chess.PGNInfo     `json:"info,omitempty"`
	Tree    []*chess.TreeNode `json:"tree,omitempty"`
	FEN     string            `json:"fen,omitempty"`
	PGN     string            `json:"pgn,omitempty"`
	Variant string            `json:"variant,omitempty"`
}

func handleStudioParse(w http.ResponseWriter, r *http.Request) {
	var req studioRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, studioResponse{Error: "invalid JSON"})
		return
	}
	fen := strings.TrimSpace(req.FEN)
	pgn := strings.TrimSpace(req.PGN)
	if pgn != "" {
		info, tree := chess.ParsePGNTree(pgn)
		if fen == "" && info.FEN != "" {
			fen = info.FEN
		}
		if fen == "" {
			start := chess.NewGame()
			fen = start.FEN()
		}
		parsed, err := chess.FromFEN(fen)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, studioResponse{Error: "invalid FEN: " + err.Error()})
			return
		}
		variant := chess.NormalizeVariant(info.Variant)
		if chess.NormalizeVariant(parsed.Variant) != string(chess.VariantStandard) {
			variant = chess.NormalizeVariant(parsed.Variant)
		}
		writeJSON(w, http.StatusOK, studioResponse{OK: true, Info: info, Tree: tree, FEN: parsed.FEN(), PGN: chess.ExportPGNTree(info, tree), Variant: variant})
		return
	}
	if fen == "" {
		start := chess.NewGame()
		fen = start.FEN()
	}
	if err := chess.ValidateFEN(fen); err != nil {
		writeJSON(w, http.StatusBadRequest, studioResponse{Error: err.Error()})
		return
	}
	parsed, err := chess.FromFEN(fen)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, studioResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, studioResponse{OK: true, FEN: parsed.FEN(), Variant: chess.NormalizeVariant(parsed.Variant)})
}

type analysisSaveRequest struct {
	ID              string   `json:"id,omitempty"`
	Name            string   `json:"name"`
	Variant         string   `json:"variant,omitempty"`
	Tree            string   `json:"tree"`
	Tags            []string `json:"tags,omitempty"`
	ExpectedVersion uint64   `json:"expectedVersion,omitempty"`
	SessionToken    string   `json:"sessionToken,omitempty"`
}

type analysisSaveResponse struct {
	OK      bool                     `json:"ok"`
	Error   string                   `json:"error,omitempty"`
	Record  *storage.AnalysisRecord  `json:"record,omitempty"`
	Records []storage.AnalysisRecord `json:"records,omitempty"`
}

func analysisOwner(r *http.Request, mgr *Manager, explicit string) string {
	token := strings.TrimSpace(explicit)
	if token == "" {
		if cookie, err := r.Cookie(sessionCookieName); err == nil {
			token = cookie.Value
		}
	}
	return IdentityFromToken(mgr.Sessions(), token)
}

func handleAnalysisSave(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req analysisSaveRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, analysisSaveResponse{Error: "invalid JSON"})
		return
	}
	owner := analysisOwner(r, mgr, req.SessionToken)
	if owner == "" {
		writeJSON(w, http.StatusUnauthorized, analysisSaveResponse{Error: "Bu işlem için giriş yapılmalı"})
		return
	}
	if mgr.Store() == nil || strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.Tree) == "" {
		writeJSON(w, http.StatusBadRequest, analysisSaveResponse{Error: "name and tree required"})
		return
	}
	id := req.ID
	if id == "" {
		id = "an-" + analysisID(req.Name, owner)
	}
	// Serialise the version check + write (MINIPRO-7), same TOCTOU guard
	// as repertoire saves.
	mgr.writeMu.Lock()
	defer mgr.writeMu.Unlock()
	if existing, found, _ := mgr.Store().GetAnalysis(id); found {
		if existing.UserID != owner {
			writeJSON(w, http.StatusForbidden, analysisSaveResponse{Error: "not your analysis"})
			return
		}
		if req.ExpectedVersion != 0 && existing.Version != req.ExpectedVersion {
			writeJSON(w, http.StatusConflict, analysisSaveResponse{Error: "version conflict"})
			return
		}
	}
	record := storage.AnalysisRecord{
		ID: id, UserID: owner, Name: strings.TrimSpace(req.Name), Variant: req.Variant,
		Tree: req.Tree, Tags: normalizeTags(req.Tags), Version: 1, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if existing, found, _ := mgr.Store().GetAnalysis(id); found {
		record.CreatedAt = existing.CreatedAt
		record.Version = existing.Version + 1
	}
	if err := mgr.Store().PutAnalysis(record); err != nil {
		writeJSON(w, http.StatusInternalServerError, analysisSaveResponse{Error: err.Error()})
		return
	}
	Audit(owner, "analysis.save", map[string]any{"analysisId": id})
	writeJSON(w, http.StatusOK, analysisSaveResponse{OK: true, Record: &record})
}

func handleAnalysisList(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	owner := analysisOwner(r, mgr, "")
	if owner == "" {
		writeJSON(w, http.StatusUnauthorized, analysisSaveResponse{Error: "Bu işlem için giriş yapılmalı"})
		return
	}
	if mgr.Store() == nil {
		writeJSON(w, http.StatusOK, analysisSaveResponse{OK: true, Records: []storage.AnalysisRecord{}})
		return
	}
	records, _ := mgr.Store().ListAnalyses(owner)
	tag := strings.TrimSpace(r.URL.Query().Get("tag"))
	query := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	out := []storage.AnalysisRecord{}
	for _, rec := range records {
		if tag != "" && !containsTag(rec.Tags, tag) {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(rec.Name), query) {
			continue
		}
		out = append(out, rec)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	writeJSON(w, http.StatusOK, analysisSaveResponse{OK: true, Records: out})
}

func handleAnalysisDelete(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req struct {
		ID           string `json:"id"`
		SessionToken string `json:"sessionToken,omitempty"`
	}
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, analysisSaveResponse{Error: "invalid JSON"})
		return
	}
	owner := analysisOwner(r, mgr, req.SessionToken)
	if owner == "" {
		writeJSON(w, http.StatusUnauthorized, analysisSaveResponse{Error: "Bu işlem için giriş yapılmalı"})
		return
	}
	rec, found, _ := mgr.Store().GetAnalysis(req.ID)
	if !found || rec.UserID != owner {
		writeJSON(w, http.StatusForbidden, analysisSaveResponse{Error: "not your analysis"})
		return
	}
	if err := mgr.Store().DeleteAnalysis(req.ID); err != nil {
		writeJSON(w, http.StatusInternalServerError, analysisSaveResponse{Error: err.Error()})
		return
	}
	Audit(owner, "analysis.delete", map[string]any{"analysisId": req.ID})
	writeJSON(w, http.StatusOK, analysisSaveResponse{OK: true})
}

func containsTag(tags []string, want string) bool {
	for _, tag := range tags {
		if tag == want {
			return true
		}
	}
	return false
}

func normalizeTags(tags []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, tag := range tags {
		tag = strings.ToLower(strings.TrimSpace(tag))
		if tag == "" || seen[tag] {
			continue
		}
		seen[tag] = true
		out = append(out, tag)
	}
	sort.Strings(out)
	return out
}

// analysisID is a short deterministic id from the name and owner; the store
// still owns the final version counter.
func analysisID(name, owner string) string {
	h := sha256.Sum256([]byte(owner + "\x00" + name))
	return hex.EncodeToString(h[:])[:16]
}
