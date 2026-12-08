package server

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

type puzzleStudioRequest struct {
	FEN      string   `json:"fen"`
	Solution []string `json:"solution"`
	Title    string   `json:"title"`
	Theme    string   `json:"theme"`
	Tags     []string `json:"tags"`
	Variant  string   `json:"variant"`
	Public   bool     `json:"public"`
}

type puzzleStudioDraft struct {
	FEN      string   `json:"fen"`
	Solution []string `json:"solution"`
	Title    string   `json:"title"`
	Theme    string   `json:"theme"`
	Tags     []string `json:"tags"`
	Variant  string   `json:"variant"`
	Public   bool     `json:"public"`
}

var studioLimits = struct {
	sync.Mutex
	byOwner map[string]string
	count   map[string]int
}{byOwner: make(map[string]string), count: make(map[string]int)}

func studioValidate(mgr *Manager, owner string, req puzzleStudioRequest) (storage.VariantRecord, []string, error) {
	if strings.TrimSpace(req.FEN) == "" || len(req.FEN) > 200 {
		return storage.VariantRecord{}, nil, errors.New("FEN is required and must be at most 200 bytes")
	}
	if err := chess.ValidateFEN(req.FEN); err != nil {
		return storage.VariantRecord{}, nil, fmt.Errorf("invalid FEN: %w", err)
	}
	pos, err := chess.FromFEN(req.FEN)
	if err != nil {
		return storage.VariantRecord{}, nil, err
	}
	if len(chess.GenerateLegalMoves(&pos)) == 0 {
		return storage.VariantRecord{}, nil, errors.New("start position has no legal move")
	}
	if len(req.Solution) == 0 || len(req.Solution) > 32 {
		return storage.VariantRecord{}, nil, errors.New("solution must contain 1..32 UCI moves")
	}
	for _, uci := range req.Solution {
		if len(uci) < 4 || len(uci) > 5 {
			return storage.VariantRecord{}, nil, errors.New("invalid solution move")
		}
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || len([]rune(title)) > 80 {
		return storage.VariantRecord{}, nil, errors.New("title must be 1..80 characters")
	}
	theme := strings.TrimSpace(req.Theme)
	if len([]rune(theme)) > 40 || strings.ContainsAny(title+theme, "<>") {
		return storage.VariantRecord{}, nil, errors.New("title/theme contains unsupported markup")
	}
	variant := chess.NormalizeVariant(req.Variant)
	if variant == "" {
		variant = string(chess.VariantStandard)
	}
	puzzle := ai.Puzzle{ID: "studio", FEN: req.FEN, Solution: req.Solution, Variant: variant, Theme: theme}
	if err := ai.VerifyPuzzleSolution(puzzle); err != nil {
		return storage.VariantRecord{}, nil, err
	}
	if err := ai.VerifyPuzzleUnique(puzzle); err != nil {
		return storage.VariantRecord{}, nil, err
	}
	proof, err := ai.VerifyPuzzleSoundnessVariant(puzzle, 2*time.Second)
	if err != nil {
		return storage.VariantRecord{}, nil, fmt.Errorf("soundness proof: %w", err)
	}
	now := time.Now().UTC()
	rec := storage.VariantRecord{OwnerID: owner, FEN: req.FEN, Solution: append([]string(nil), req.Solution...),
		Title: title, Theme: theme, Tags: append([]string(nil), req.Tags...), Variant: variant,
		Public: req.Public, Verified: true, Proof: proof.BestMove, Version: 1, CreatedAt: now, UpdatedAt: now}
	draft, _ := json.Marshal(puzzleStudioDraft{FEN: req.FEN, Solution: req.Solution, Title: title,
		Theme: theme, Tags: req.Tags, Variant: variant, Public: req.Public})
	rec.Canonical = string(draft)
	return rec, nil, nil
}

func studioCode(rec storage.VariantRecord) string {
	data, _ := json.Marshal(puzzleStudioDraft{FEN: rec.FEN, Solution: rec.Solution, Title: rec.Title,
		Theme: rec.Theme, Tags: rec.Tags, Variant: rec.Variant, Public: rec.Public})
	sum := sha256.Sum256(append([]byte("ps1|"), data...))
	return "ps1." + base64.RawURLEncoding.EncodeToString(data) + "." + hex.EncodeToString(sum[:])[:12]
}

func decodeStudioCode(code string) (puzzleStudioDraft, error) {
	parts := strings.Split(strings.TrimSpace(code), ".")
	if len(parts) != 3 || parts[0] != "ps1" || len(code) > 16*1024 {
		return puzzleStudioDraft{}, errors.New("invalid studio share code")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || len(raw) == 0 || len(raw) > 16*1024 {
		return puzzleStudioDraft{}, errors.New("invalid studio share payload")
	}
	sum := sha256.Sum256(append([]byte("ps1|"), raw...))
	if hex.EncodeToString(sum[:])[:12] != parts[2] {
		return puzzleStudioDraft{}, errors.New("studio share checksum mismatch")
	}
	var d puzzleStudioDraft
	if err := json.Unmarshal(raw, &d); err != nil {
		return puzzleStudioDraft{}, err
	}
	return d, nil
}

func studioRateAllow(owner string) bool {
	day := time.Now().UTC().Format("2006-01-02")
	studioLimits.Lock()
	defer studioLimits.Unlock()
	if studioLimits.byOwner[owner] != day {
		studioLimits.byOwner[owner] = day
		studioLimits.count[owner] = 0
	}
	if studioLimits.count[owner] >= 10 {
		return false
	}
	studioLimits.count[owner]++
	return true
}

// HandleStudioValidate validates a draft without publishing it.
func HandleStudioValidate(mgr *Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, APIError{Error: "method not allowed"})
			return
		}
		var req puzzleStudioRequest
		if err := decode(r, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid JSON"})
			return
		}
		owner, ok := ensureGameOwner(w, r, mgr)
		if !ok {
			return
		}
		rec, warnings, err := studioValidate(mgr, owner, req)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "proof": rec.Proof,
			"code": studioCode(rec), "warnings": warnings})
	}
}

// HandleStudioPublish stores a validated public/private puzzle.
func HandleStudioPublish(mgr *Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, APIError{Error: "method not allowed"})
			return
		}
		var req puzzleStudioRequest
		if err := decode(r, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid JSON"})
			return
		}
		owner, ok := ensureGameOwner(w, r, mgr)
		if !ok {
			return
		}
		if !studioRateAllow(owner) {
			writeJSON(w, http.StatusTooManyRequests, APIError{Error: "daily publish limit reached"})
			return
		}
		rec, warnings, err := studioValidate(mgr, owner, req)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		token, _ := newSessionToken()
		rec.ID = "ps" + token
		rec.ShareCode = studioCode(rec)
		repo := variantRepo(mgr)
		if err := repo.PutVariant(rec); err != nil {
			writeJSON(w, http.StatusInternalServerError, APIError{Error: "publish failed"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": rec.ID, "shareCode": rec.ShareCode, "warnings": warnings})
	}
}

// HandleStudioMine lists the caller's studio drafts.
func HandleStudioMine(mgr *Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, APIError{Error: "method not allowed"})
			return
		}
		owner, ok := ensureGameOwner(w, r, mgr)
		if !ok {
			return
		}
		items, _ := variantRepo(mgr).ListVariants(owner, false, 100)
		out := []map[string]any{}
		for _, rec := range items {
			if rec.Variant == "" || rec.Solution == nil {
				continue
			}
			out = append(out, map[string]any{"id": rec.ID, "title": rec.Title, "theme": rec.Theme,
				"public": rec.Public, "verified": rec.Verified, "shareCode": rec.ShareCode, "createdAt": rec.CreatedAt})
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "puzzles": out})
	}
}

// HandleStudioGet returns a public puzzle or the owner's private draft.
func HandleStudioGet(mgr *Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, APIError{Error: "method not allowed"})
			return
		}
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			writeJSON(w, http.StatusBadRequest, APIError{Error: "id required"})
			return
		}
		rec, found, err := variantRepo(mgr).GetVariant(id)
		if err != nil || !found {
			writeJSON(w, http.StatusNotFound, APIError{Error: "puzzle not found"})
			return
		}
		if !rec.Public && !ownerMatches(mgr, r, rec.OwnerID) {
			writeJSON(w, http.StatusForbidden, APIError{Error: "puzzle is private"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "puzzle": rec})
	}
}

// HandleStudioDelete deletes the owner's draft.
func HandleStudioDelete(mgr *Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, APIError{Error: "method not allowed"})
			return
		}
		var req struct {
			ID string `json:"id"`
		}
		if err := decode(r, &req); err != nil || req.ID == "" {
			writeJSON(w, http.StatusBadRequest, APIError{Error: "id required"})
			return
		}
		rec, found, _ := variantRepo(mgr).GetVariant(req.ID)
		if !found {
			writeJSON(w, http.StatusNotFound, APIError{Error: "puzzle not found"})
			return
		}
		if !ownerMatches(mgr, r, rec.OwnerID) {
			writeJSON(w, http.StatusForbidden, APIError{Error: "owner required"})
			return
		}
		if err := variantRepo(mgr).DeleteVariant(req.ID); err != nil {
			writeJSON(w, http.StatusInternalServerError, APIError{Error: "delete failed"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

func ownerMatches(mgr *Manager, r *http.Request, owner string) bool {
	if mgr == nil || mgr.Sessions() == nil {
		return true
	}
	return IdentityFromToken(mgr.Sessions(), gameRequestToken(r, "")) == owner
}
