package server

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

var (
	ErrCustomPuzzleInvalid   = errors.New("invalid custom puzzle")
	ErrCustomPuzzleDuplicate = errors.New("duplicate puzzle")
	ErrCustomPuzzleReadOnly  = errors.New("puzzle is read-only")
)

// canonicalPuzzleKey deduplicates by canonical position plus solution: the
// board part of the FEN is normalized by re-serialising the parsed position,
// so move counters and en-passant staleness cannot create near-duplicates.
func canonicalPuzzleKey(fen string, solution []string) string {
	pos, err := chess.FromFEN(fen)
	if err != nil {
		return ""
	}
	side := "w"
	if pos.STM == chess.Black {
		side = "b"
	}
	variant := chess.NormalizeVariant(pos.Variant)
	board := strings.Fields(pos.FEN())[0] + "|" + side + "|" + variant
	h := sha256.Sum256([]byte(board + "|" + strings.Join(solution, ",")))
	return hex.EncodeToString(h[:])
}

func puzzleCodeID(canonical string) string {
	if len(canonical) > 16 {
		return canonical[:16]
	}
	return canonical
}

// validateCustomSolution replays the solution with the same move parser the
// engine uses, so a bogus solution never reaches storage or the DOM.
func validateCustomSolution(fen string, solution []string) error {
	pos, err := chess.FromFEN(fen)
	if err != nil {
		return err
	}
	if len(solution) == 0 || len(solution) > 32 {
		return ErrCustomPuzzleInvalid
	}
	for _, uci := range solution {
		if len(uci) < 4 || len(uci) > 5 {
			return ErrCustomPuzzleInvalid
		}
		from, to := chess.ParseSquare(uci[:2]), chess.ParseSquare(uci[2:4])
		if !from.Valid() || !to.Valid() {
			return ErrCustomPuzzleInvalid
		}
		var promo chess.Piece = chess.Empty
		if len(uci) == 5 {
			switch strings.ToLower(uci[4:5]) {
			case "q":
				promo = chess.Queen
			case "r":
				promo = chess.Rook
			case "b":
				promo = chess.Bishop
			case "n":
				promo = chess.Knight
			default:
				return ErrCustomPuzzleInvalid
			}
		}
		var chosen *chess.Move
		for _, m := range chess.GenerateLegalMoves(&pos) {
			if m.From == from && m.To == to && m.Promo == promo {
				copy := m
				chosen = &copy
				break
			}
		}
		if chosen == nil {
			return ErrCustomPuzzleInvalid
		}
		chess.MakeMove(&pos, *chosen)
	}
	return nil
}

type customPuzzleRequest struct {
	FEN          string   `json:"fen"`
	Solution     []string `json:"solution"`
	Public       bool     `json:"public"`
	Code         string   `json:"code,omitempty"`
	ID           string   `json:"id,omitempty"`
	SessionToken string   `json:"sessionToken,omitempty"`
}

type customPuzzleResponse struct {
	OK      bool                   `json:"ok"`
	Error   string                 `json:"error,omitempty"`
	Puzzle  *storage.CustomPuzzle  `json:"puzzle,omitempty"`
	Puzzles []storage.CustomPuzzle `json:"puzzles,omitempty"`
	Code    string                 `json:"code,omitempty"`
}

func handleCustomPuzzleCreate(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req customPuzzleRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, customPuzzleResponse{Error: "invalid JSON"})
		return
	}
	owner := arenaHostIdentity(r, mgr, req.token(r))
	if owner == "" {
		writeJSON(w, http.StatusForbidden, customPuzzleResponse{Error: "Bu işlem için giriş yapılmalı"})
		return
	}
	fen, solution := req.FEN, req.Solution
	if req.Code != "" {
		decoded, moves, err := PuzzleCodeDecode(req.Code)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, customPuzzleResponse{Error: err.Error()})
			return
		}
		fen, solution = decoded, moves
	}
	if err := chess.ValidateFEN(fen); err != nil {
		writeJSON(w, http.StatusBadRequest, customPuzzleResponse{Error: err.Error()})
		return
	}
	if err := validateCustomSolution(fen, solution); err != nil {
		writeJSON(w, http.StatusBadRequest, customPuzzleResponse{Error: err.Error()})
		return
	}
	canonical := canonicalPuzzleKey(fen, solution)
	if mgr.Store() == nil {
		writeJSON(w, http.StatusServiceUnavailable, customPuzzleResponse{Error: "storage unavailable"})
		return
	}
	all, _ := mgr.Store().ListCustomPuzzles(owner)
	for _, existing := range all {
		if existing.Canonical == canonical {
			writeJSON(w, http.StatusConflict, customPuzzleResponse{Error: ErrCustomPuzzleDuplicate.Error()})
			return
		}
	}
	variant := string(chess.VariantStandard)
	if pos, err := chess.FromFEN(fen); err == nil {
		variant = chess.NormalizeVariant(pos.Variant)
	}
	record := storage.CustomPuzzle{
		ID: "cp-" + puzzleCodeID(canonical), OwnerID: owner, FEN: fen,
		Solution: strings.Join(solution, ","), Canonical: canonical, Variant: variant,
		Public: req.Public, CreatedAt: time.Now().UTC(), Source: "manual",
	}
	if err := mgr.Store().PutCustomPuzzle(record); err != nil {
		writeJSON(w, http.StatusInternalServerError, customPuzzleResponse{Error: err.Error()})
		return
	}
	code, _ := PuzzleCodeEncode(fen, solution)
	Audit(owner, "puzzle.custom.create", map[string]any{"puzzleId": record.ID, "public": req.Public})
	writeJSON(w, http.StatusOK, customPuzzleResponse{OK: true, Puzzle: &record, Code: code})
}

func (c customPuzzleRequest) token(r *http.Request) string {
	if c.SessionToken != "" {
		return c.SessionToken
	}
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		return cookie.Value
	}
	return ""
}

func handleCustomPuzzleList(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	owner := arenaHostIdentity(r, mgr, "")
	if owner == "" {
		writeJSON(w, http.StatusForbidden, customPuzzleResponse{Error: "Bu işlem için giriş yapılmalı"})
		return
	}
	if mgr.Store() == nil {
		writeJSON(w, http.StatusOK, customPuzzleResponse{OK: true, Puzzles: []storage.CustomPuzzle{}})
		return
	}
	all, err := mgr.Store().ListCustomPuzzles(owner)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, customPuzzleResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, customPuzzleResponse{OK: true, Puzzles: all})
}

func handleCustomPuzzleDelete(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req customPuzzleRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, customPuzzleResponse{Error: "invalid JSON"})
		return
	}
	owner := arenaHostIdentity(r, mgr, req.token(r))
	if owner == "" {
		writeJSON(w, http.StatusForbidden, customPuzzleResponse{Error: "Bu işlem için giriş yapılmalı"})
		return
	}
	if mgr.Store() == nil {
		writeJSON(w, http.StatusServiceUnavailable, customPuzzleResponse{Error: "storage unavailable"})
		return
	}
	record, found, _ := mgr.Store().GetCustomPuzzle(req.ID)
	if !found {
		writeJSON(w, http.StatusNotFound, customPuzzleResponse{Error: "unknown puzzle"})
		return
	}
	if record.OwnerID != owner {
		writeJSON(w, http.StatusForbidden, customPuzzleResponse{Error: ErrCustomPuzzleReadOnly.Error()})
		return
	}
	if err := mgr.Store().DeleteCustomPuzzle(req.ID); err != nil {
		writeJSON(w, http.StatusInternalServerError, customPuzzleResponse{Error: err.Error()})
		return
	}
	Audit(owner, "puzzle.custom.delete", map[string]any{"puzzleId": req.ID})
	writeJSON(w, http.StatusOK, customPuzzleResponse{OK: true})
}
