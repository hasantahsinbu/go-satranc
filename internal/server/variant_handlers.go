package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go-satranc/internal/chess/custom"
	"go-satranc/internal/storage"
)

func readVariantBody(r *http.Request, limit int64) ([]byte, error) {
	if limit <= 0 {
		limit = MaxRequestBodySize
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errVariantNotFound
	}
	return bytes.TrimSpace(data), nil
}

func variantSpecFromBody(data []byte) (*custom.VariantSpec, string, error) {
	if len(data) == 0 {
		return nil, "", errVariantNotFound
	}
	if data[0] == '{' {
		// Accept both a bare spec and the documented {"spec": {...}} wrapper.
		var probe struct {
			Spec json.RawMessage `json:"spec"`
		}
		if err := json.Unmarshal(data, &probe); err != nil {
			return nil, "", err
		}
		if len(probe.Spec) > 0 {
			return custom.ParseSpec(probe.Spec)
		}
	}
	return custom.ParseSpec(data)
}

// HandleVariantValidate validates and canonicalizes a variant spec.
func HandleVariantValidate(w http.ResponseWriter, r *http.Request) {
	data, err := readVariantBody(r, 16*1024)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "errors": []string{"request body too large"}})
		return
	}
	_, canonical, err := variantSpecFromBody(data)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "errors": []string{err.Error()}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "normalized": canonical, "errors": []string{}, "warnings": []string{}})
}

// HandleVariantCreate stores a validated, owner-bound variant.
func HandleVariantCreate(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	data, err := readVariantBody(r, 16*1024)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "request body too large"})
		return
	}
	spec, canonical, err := variantSpecFromBody(data)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: err.Error()})
		return
	}
	public := false
	var createBody variantCreateBody
	if json.Unmarshal(data, &createBody) == nil {
		public = createBody.Public
	}
	owner, ok := ensureGameOwner(w, r, mgr)
	if !ok {
		return
	}
	repo := variantRepo(mgr)
	id := newVariantID()
	now := time.Now().UTC()
	rec := storage.VariantRecord{ID: id, OwnerID: owner, Title: spec.Name, FEN: spec.StartFEN,
		Side: "w", Variant: "custom", Canonical: canonical, Public: public,
		ShareCode: custom.ShareCode(canonical), Width: uint8(spec.Board.Width), Height: uint8(spec.Board.Height), // #nosec G115 -- custom board parser bounds dimensions to 1..10
		Version: 1, Verified: true, CreatedAt: now, UpdatedAt: now}
	if err := repo.PutVariant(rec); err != nil {
		writeJSON(w, http.StatusInternalServerError, APIError{Error: "could not save variant"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id, "variantId": id, "shareCode": rec.ShareCode})
}

// HandleVariantGet returns an owner or public variant.
func HandleVariantGet(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" || len(id) > 64 {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid variant id"})
		return
	}
	repo := variantRepo(mgr)
	rec, found, err := repo.GetVariant(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, APIError{Error: "variant lookup failed"})
		return
	}
	if !found {
		writeJSON(w, http.StatusNotFound, APIError{Error: "variant not found"})
		return
	}
	if !rec.Public {
		owner, ok := variantOwnerID(mgr, r)
		if !ok || owner != rec.OwnerID {
			writeJSON(w, http.StatusForbidden, APIError{Error: "variant is private"})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "variant": variantPublicJSON(rec, true)})
}

func variantPublicJSON(rec storage.VariantRecord, includeCanonical bool) map[string]any {
	out := map[string]any{"id": rec.ID, "name": rec.Title, "width": rec.Width, "height": rec.Height,
		"public": rec.Public, "shareCode": rec.ShareCode, "createdAt": rec.CreatedAt}
	if includeCanonical {
		out["canonicalJson"] = rec.Canonical
		out["fen"] = rec.FEN
	}
	return out
}

// HandleVariantsList lists public variants, capped and deterministic.
func HandleVariantsList(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid limit"})
			return
		}
		if n < limit {
			limit = n
		}
	}
	items, err := variantRepo(mgr).ListVariants("", true, limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, APIError{Error: "variant list failed"})
		return
	}
	out := make([]map[string]any, 0, len(items))
	for _, rec := range items {
		out = append(out, variantPublicJSON(rec, false))
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "variants": out})
}

// HandleVariantDelete deletes an owner's variant.
func HandleVariantDelete(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req struct {
		ID string `json:"id"`
	}
	if err := decode(r, &req); err != nil || req.ID == "" || len(req.ID) > 64 {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid variant id"})
		return
	}
	repo := variantRepo(mgr)
	rec, found, err := repo.GetVariant(req.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, APIError{Error: "variant lookup failed"})
		return
	}
	if !found {
		writeJSON(w, http.StatusNotFound, APIError{Error: "variant not found"})
		return
	}
	owner, ok := variantOwnerID(mgr, r)
	if !ok || owner != rec.OwnerID {
		writeJSON(w, http.StatusForbidden, APIError{Error: "variant owner required"})
		return
	}
	if err := repo.DeleteVariant(req.ID); err != nil {
		writeJSON(w, http.StatusInternalServerError, APIError{Error: "delete failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// HandleVariantEncode returns a checksummed share code.
func HandleVariantEncode(w http.ResponseWriter, r *http.Request) {
	data, err := readVariantBody(r, 16*1024)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "request body too large"})
		return
	}
	_, canonical, err := variantSpecFromBody(data)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "shareCode": custom.ShareCode(canonical)})
}

// HandleVariantDecode validates a share code and returns canonical JSON.
func HandleVariantDecode(w http.ResponseWriter, r *http.Request) {
	var req variantDecodeBody
	if err := decode(r, &req); err != nil || strings.TrimSpace(req.Code) == "" {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid share code"})
		return
	}
	_, canonical, err := custom.DecodeShareCode(req.Code)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "normalized": canonical, "shareCode": req.Code})
}

func loadVariantRecord(repo VariantRepository, id, shareCode string) (storage.VariantRecord, bool) {
	if strings.TrimSpace(id) != "" {
		rec, found, err := repo.GetVariant(strings.TrimSpace(id))
		if err == nil && found {
			return rec, true
		}
	}
	if strings.TrimSpace(shareCode) != "" {
		rec, found, err := repo.FindVariantByShareCode(strings.TrimSpace(shareCode))
		if err == nil && found {
			return rec, true
		}
	}
	return storage.VariantRecord{}, false
}

// HandleVariantGameNew starts a custom game against the built-in AI.
func HandleVariantGameNew(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req variantGameNewBody
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid JSON"})
		return
	}
	if req.VariantID == "" && req.ShareCode == "" {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "variantId or shareCode required"})
		return
	}
	owner, ok := ensureGameOwner(w, r, mgr)
	if !ok {
		return
	}
	rec, found := loadVariantRecord(variantRepo(mgr), req.VariantID, req.ShareCode)
	if !found {
		writeJSON(w, http.StatusNotFound, APIError{Error: "variant not found"})
		return
	}
	// Public records and a matching share code are shareable capabilities.
	// A private record loaded only by its opaque ID still requires ownership.
	shareCapability := strings.TrimSpace(req.ShareCode) != "" && strings.TrimSpace(req.ShareCode) == rec.ShareCode
	if !rec.Public && !shareCapability && rec.OwnerID != owner {
		writeJSON(w, http.StatusForbidden, APIError{Error: "variant owner required"})
		return
	}
	spec, _, err := custom.DecodeShareCode(rec.ShareCode)
	if err != nil {
		// A stored canonical record is authoritative even if the share code was
		// produced by an older encoder.
		spec, _, err = custom.ParseSpec([]byte(rec.Canonical))
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "stored variant is invalid"})
		return
	}
	rules, err := custom.ValidateSpec(spec)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: err.Error()})
		return
	}
	pos, err := custom.FromFEN(spec.StartFEN, spec.Board.Width, spec.Board.Height)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: err.Error()})
		return
	}
	player := custom.White
	switch strings.ToLower(req.Side) {
	case "black":
		player = custom.Black
	case "random":
		if time.Now().UnixNano()&1 == 0 {
			player = custom.Black
		}
	}
	g := &variantGame{id: "cg" + strings.TrimPrefix(newVariantID(), "v"), owner: owner,
		variantID: rec.ID, title: spec.Name, spec: spec, rules: rules, pos: pos,
		player: player, difficulty: req.Difficulty, status: "playing", updatedAt: time.Now().UTC()}
	g.mu.Lock()
	customApplyStatusLocked(g)
	customAIMoveLocked(g)
	g.updatedAt = time.Now().UTC()
	st := customStateLocked(g)
	g.mu.Unlock()
	storeVariantGame(g)
	writeJSON(w, http.StatusOK, st)
}

// HandleVariantGameMove applies one legal custom move and the AI reply.
func HandleVariantGameMove(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req variantGameMoveBody
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid JSON"})
		return
	}
	g, found := loadVariantGame(strings.TrimSpace(req.GameID))
	if !found {
		writeJSON(w, http.StatusNotFound, APIError{Error: "game not found"})
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if mgr != nil && mgr.Sessions() != nil && g.owner != "" {
		if IdentityFromToken(mgr.Sessions(), gameRequestToken(r, "")) != g.owner {
			writeJSON(w, http.StatusForbidden, APIError{Error: "game owner required"})
			return
		}
	}
	if g.status != "playing" {
		writeJSON(w, http.StatusConflict, APIError{Error: "game is finished"})
		return
	}
	if g.pos.STM != g.player {
		writeJSON(w, http.StatusConflict, APIError{Error: "not your turn"})
		return
	}
	from, ok1 := custom.ParseSquare(strings.ToLower(strings.TrimSpace(req.From)), g.pos.Board.Width, g.pos.Board.Height)
	to, ok2 := custom.ParseSquare(strings.ToLower(strings.TrimSpace(req.To)), g.pos.Board.Width, g.pos.Board.Height)
	if !ok1 || !ok2 {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid square"})
		return
	}
	promo := custom.Empty
	if req.Promo != "" {
		k, ok := custom.KindForCode(strings.ToUpper(strings.TrimSpace(req.Promo)))
		if !ok || k == custom.Pawn || k == custom.King {
			writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid promotion"})
			return
		}
		promo = k
	}
	var chosen custom.Move
	foundMove := false
	for _, m := range custom.GenerateLegalMoves(&g.pos, g.rules) {
		if m.From == from && m.To == to && m.Promo == promo {
			chosen, foundMove = m, true
			break
		}
	}
	if !foundMove && promo != custom.Empty {
		for _, m := range custom.GenerateLegalMoves(&g.pos, g.rules) {
			if m.From == from && m.To == to && m.Promo == custom.Empty {
				chosen, foundMove = m, true
				break
			}
		}
	}
	if !foundMove {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "illegal move"})
		return
	}
	san := custom.SAN(&g.pos, g.rules, chosen)
	custom.MakeMove(&g.pos, chosen, g.rules)
	g.sans = append(g.sans, san)
	g.lastMove = customMoveUCI(chosen, g.pos.Board.Width)
	g.history = append(g.history, g.pos.FEN())
	customApplyStatusLocked(g)
	customAIMoveLocked(g)
	g.updatedAt = time.Now().UTC()
	writeJSON(w, http.StatusOK, customStateLocked(g))
}

// HandleVariantGameState returns the owner-bound custom game state.
func HandleVariantGameState(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	id := strings.TrimSpace(r.URL.Query().Get("gameId"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "gameId required"})
		return
	}
	g, found := loadVariantGame(id)
	if !found {
		writeJSON(w, http.StatusNotFound, APIError{Error: "game not found"})
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if mgr != nil && mgr.Sessions() != nil && g.owner != "" {
		if IdentityFromToken(mgr.Sessions(), gameRequestToken(r, "")) != g.owner {
			writeJSON(w, http.StatusForbidden, APIError{Error: "game owner required"})
			return
		}
	}
	writeJSON(w, http.StatusOK, customStateLocked(g))
}
