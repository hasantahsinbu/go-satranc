package server

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/realtime"
	"go-satranc/internal/storage"
)

// RepertoireDTO is the client view of a persisted opening repertoire.
type RepertoireDTO struct {
	ID        string `json:"id"`
	OwnerID   string `json:"ownerId"`
	Color     string `json:"color"`
	Name      string `json:"name"`
	PGN       string `json:"pgn"`
	Version   uint64 `json:"version"`
	CreatedAt string `json:"createdAt,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

type RepertoireRequest struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Color        string `json:"color"`
	PGN          string `json:"pgn"`
	Version      uint64 `json:"version"`
	SessionToken string `json:"sessionToken,omitempty"`
}

type RepertoireResponse struct {
	OK          bool            `json:"ok"`
	Error       string          `json:"error,omitempty"`
	Repertoire  *RepertoireDTO  `json:"repertoire,omitempty"`
	Repertoires []RepertoireDTO `json:"repertoires,omitempty"`
	PGN         string          `json:"pgn,omitempty"`
	Version     uint64          `json:"version,omitempty"`
}

func repertoireDTO(r storage.RepertoireRecord) RepertoireDTO {
	return RepertoireDTO{
		ID: r.ID, OwnerID: r.OwnerID, Color: r.Color, Name: r.Name, PGN: r.PGN,
		Version:   r.Version,
		CreatedAt: r.CreatedAt.Format(time.RFC3339), UpdatedAt: r.UpdatedAt.Format(time.RFC3339),
	}
}

// repertoireOwner resolves the caller's server-issued identity. A caller with
// no session uses the shared "guest" owner; guest repertoires deliberately
// collide so they can be replaced, while signed-in users are isolated.
func repertoireOwner(r *http.Request, mgr *Manager, token string) string {
	if token == "" {
		if cookie, err := r.Cookie(sessionCookieName); err == nil {
			token = cookie.Value
		}
	}
	if identity := IdentityFromToken(mgr.Sessions(), token); identity != "" {
		return identity
	}
	return "guest"
}

func validateRepertoireColor(color string) bool {
	return color == "white" || color == "black"
}

func handleRepertoireSave(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req RepertoireRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, RepertoireResponse{Error: "invalid JSON"})
		return
	}
	saveRepertoire(w, r, mgr, req)
}

func saveRepertoire(w http.ResponseWriter, r *http.Request, mgr *Manager, req RepertoireRequest) {
	store := mgr.Store()
	if store == nil {
		writeJSON(w, http.StatusServiceUnavailable, RepertoireResponse{Error: "storage unavailable"})
		return
	}
	if !validateRepertoireColor(req.Color) {
		writeJSON(w, http.StatusBadRequest, RepertoireResponse{Error: "color must be white or black"})
		return
	}
	if strings.TrimSpace(req.PGN) != "" {
		if _, err := chess.ParsePGN(req.PGN); err != nil {
			writeJSON(w, http.StatusBadRequest, RepertoireResponse{Error: "invalid PGN: " + err.Error()})
			return
		}
	}
	owner := repertoireOwner(r, mgr, req.SessionToken)
	// Serialise the version check + write (MINIPRO-7): the optimistic
	// version guard is a TOCTOU unless check-and-put are atomic together.
	mgr.writeMu.Lock()
	defer mgr.writeMu.Unlock()
	now := time.Now().UTC()
	record := storage.RepertoireRecord{
		ID: req.ID, OwnerID: owner, Color: req.Color, Name: strings.TrimSpace(req.Name),
		PGN: req.PGN, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if record.ID == "" {
		record.ID = realtime.RoomID()
	} else {
		existing, found, err := store.GetRepertoire(record.ID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, RepertoireResponse{Error: "storage error"})
			return
		}
		if found {
			if existing.OwnerID != owner {
				writeJSON(w, http.StatusForbidden, RepertoireResponse{Error: "not your repertoire"})
				return
			}
			// Optimistic concurrency: a stale version is a conflict, not a
			// silent overwrite of a newer line.
			if req.Version != existing.Version {
				writeJSON(w, http.StatusConflict, RepertoireResponse{Error: "version conflict", Version: existing.Version})
				return
			}
			record.Version = existing.Version + 1
			record.CreatedAt = existing.CreatedAt
		}
	}
	if err := store.PutRepertoire(record); err != nil {
		writeJSON(w, http.StatusInternalServerError, RepertoireResponse{Error: "storage error"})
		return
	}
	dto := repertoireDTO(record)
	writeJSON(w, http.StatusOK, RepertoireResponse{OK: true, Repertoire: &dto, Version: record.Version})
}

func handleRepertoireList(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	store := mgr.Store()
	if store == nil {
		writeJSON(w, http.StatusServiceUnavailable, RepertoireResponse{Error: "storage unavailable"})
		return
	}
	owner := repertoireOwner(r, mgr, "")
	records, err := store.ListRepertoires(owner)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, RepertoireResponse{Error: "storage error"})
		return
	}
	out := make([]RepertoireDTO, 0, len(records))
	for _, record := range records {
		out = append(out, repertoireDTO(record))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	writeJSON(w, http.StatusOK, RepertoireResponse{OK: true, Repertoires: out})
}

// handleRepertoireImport validates the PGN through the tested import path and
// stores the original text verbatim, so variations and comments round trip.
func handleRepertoireImport(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req RepertoireRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, RepertoireResponse{Error: "invalid JSON"})
		return
	}
	if strings.TrimSpace(req.PGN) == "" {
		writeJSON(w, http.StatusBadRequest, RepertoireResponse{Error: "pgn required"})
		return
	}
	game, err := chess.ParsePGN(req.PGN)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, RepertoireResponse{Error: "invalid PGN: " + err.Error()})
		return
	}
	if len(game.Moves) == 0 {
		writeJSON(w, http.StatusBadRequest, RepertoireResponse{Error: "pgn has no moves"})
		return
	}
	saveRepertoire(w, r, mgr, req)
}

func handleRepertoireExport(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	store := mgr.Store()
	if store == nil {
		writeJSON(w, http.StatusServiceUnavailable, RepertoireResponse{Error: "storage unavailable"})
		return
	}
	id := r.URL.Query().Get("id")
	record, found, err := store.GetRepertoire(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, RepertoireResponse{Error: "storage error"})
		return
	}
	if !found || record.OwnerID != repertoireOwner(r, mgr, "") {
		writeJSON(w, http.StatusNotFound, RepertoireResponse{Error: "repertoire not found"})
		return
	}
	writeJSON(w, http.StatusOK, RepertoireResponse{OK: true, PGN: record.PGN, Version: record.Version})
}

func handleRepertoireDelete(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	store := mgr.Store()
	if store == nil {
		writeJSON(w, http.StatusServiceUnavailable, RepertoireResponse{Error: "storage unavailable"})
		return
	}
	var req RepertoireRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, RepertoireResponse{Error: "invalid JSON"})
		return
	}
	record, found, err := store.GetRepertoire(req.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, RepertoireResponse{Error: "storage error"})
		return
	}
	if !found || record.OwnerID != repertoireOwner(r, mgr, req.SessionToken) {
		writeJSON(w, http.StatusNotFound, RepertoireResponse{Error: "repertoire not found"})
		return
	}
	if req.Version != 0 && req.Version != record.Version {
		writeJSON(w, http.StatusConflict, RepertoireResponse{Error: "version conflict", Version: record.Version})
		return
	}
	if err := store.DeleteRepertoire(req.ID); err != nil {
		writeJSON(w, http.StatusInternalServerError, RepertoireResponse{Error: "storage error"})
		return
	}
	writeJSON(w, http.StatusOK, RepertoireResponse{OK: true})
}
