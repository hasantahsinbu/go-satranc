package server

import (
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

var (
	errPuzzleNotFound  = errors.New("puzzle not found")
	errPuzzleForbidden = errors.New("puzzle is private")
)

// PuzzleMeta carries the additive generated-puzzle metadata parallel to the
// stable ai.Puzzle JSON shape.
type PuzzleMeta struct {
	ID        string `json:"id"`
	Generated bool   `json:"generated"`
	Source    string `json:"source,omitempty"`
	Badge     string `json:"badge,omitempty"`
	GameID    string `json:"gameId,omitempty"`
	Title     string `json:"title,omitempty"`
	Motif     string `json:"motif,omitempty"`
	Rating    int    `json:"rating,omitempty"`
	Variant   string `json:"variant,omitempty"`
}

// GeneratedPuzzleDTO is one owner-scoped generated puzzle with its AI puzzle
// projection embedded for the existing play loop.
type GeneratedPuzzleDTO struct {
	ai.Puzzle
	GameID    string    `json:"gameId,omitempty"`
	Title     string    `json:"title,omitempty"`
	Motif     string    `json:"motif,omitempty"`
	Rating    int       `json:"rating,omitempty"`
	Variant   string    `json:"variant,omitempty"`
	Generated bool      `json:"generated"`
	Badge     string    `json:"badge"`
	CreatedAt time.Time `json:"createdAt,omitempty"`
}

type GeneratedPuzzlesResponse struct {
	OK             bool                 `json:"ok"`
	Error          string               `json:"error,omitempty"`
	Puzzles        []GeneratedPuzzleDTO `json:"puzzles"`
	GeneratedCount int                  `json:"generatedCount"`
	Badge          string               `json:"badge,omitempty"`
}

// puzzleRecordToAI converts a stored custom/generated record into the shared
// ai.Puzzle contract, deriving missing states from the legal solution.
func puzzleRecordToAI(rec storage.CustomPuzzle) (ai.Puzzle, bool) {
	solution := make([]string, 0)
	for _, part := range strings.Split(rec.Solution, ",") {
		if token := strings.TrimSpace(part); token != "" {
			solution = append(solution, token)
		}
	}
	if rec.FEN == "" || len(solution) == 0 {
		return ai.Puzzle{}, false
	}
	variant := chess.NormalizeVariant(rec.Variant)
	if variant == "" {
		variant = string(chess.VariantStandard)
	}
	states := append([]string(nil), rec.States...)
	if len(states) == 0 {
		pos, err := chess.FromFEN(rec.FEN)
		if err != nil {
			return ai.Puzzle{}, false
		}
		if variant != string(chess.VariantStandard) && chess.NormalizeVariant(pos.Variant) == string(chess.VariantStandard) {
			pos.Variant = variant
			pos.Hash = pos.ComputeHash()
		}
		states = []string{pos.FEN()}
		for _, uci := range solution {
			mv, ok := findMoveByUCI(&pos, uci)
			if !ok {
				return ai.Puzzle{}, false
			}
			chess.MakeMove(&pos, mv)
			states = append(states, pos.FEN())
		}
	}
	theme := rec.Theme
	if theme == "" {
		theme = rec.Motif
	}
	if theme == "" {
		theme = ai.MotifTactic
	}
	rating := rec.Rating
	if rating <= 0 {
		rating = 1200
	}
	p := ai.Puzzle{
		ID: rec.ID, FEN: rec.FEN, Theme: theme, Motif: rec.Motif,
		Rating: rating, Solution: solution, States: states,
	}
	p.Variant = variant
	return p, true
}

// generatedPuzzleOwner accepts the same credentials as game creation: an
// explicit token, the session cookie or the HTTP-only game guest cookie. This
// keeps generated puzzles playable for the guest identity that requested the
// review.
func generatedPuzzleOwner(r *http.Request, mgr *Manager, explicit string) string {
	return IdentityFromToken(mgr.Sessions(), gameRequestToken(r, explicit))
}

// resolvePuzzleRecord is the single gate used by every playable-puzzle
// endpoint. Bank puzzles are public; stored records require the caller to own
// them (or be explicitly public manual puzzles).
func resolvePuzzleRecord(mgr *Manager, r *http.Request, id string) (ai.Puzzle, *storage.CustomPuzzle, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return ai.Puzzle{}, nil, errPuzzleNotFound
	}
	if p, ok := ai.PuzzleByID(id); ok {
		return p, nil, nil
	}
	if mgr == nil || mgr.Store() == nil {
		return ai.Puzzle{}, nil, errPuzzleNotFound
	}
	rec, found, err := mgr.Store().GetCustomPuzzle(id)
	if err != nil || !found {
		return ai.Puzzle{}, nil, errPuzzleNotFound
	}
	owner := generatedPuzzleOwner(r, mgr, "")
	if rec.Source == generatedPuzzleSource {
		if owner == "" || rec.OwnerID != owner {
			return ai.Puzzle{}, nil, errPuzzleForbidden
		}
	} else if !rec.Public && (owner == "" || rec.OwnerID != owner) {
		return ai.Puzzle{}, nil, errPuzzleForbidden
	}
	puzzle, ok := puzzleRecordToAI(rec)
	if !ok {
		return ai.Puzzle{}, nil, errPuzzleNotFound
	}
	return puzzle, &rec, nil
}

func generatedPuzzleDTO(rec storage.CustomPuzzle) (GeneratedPuzzleDTO, bool) {
	p, ok := puzzleRecordToAI(rec)
	if !ok {
		return GeneratedPuzzleDTO{}, false
	}
	return GeneratedPuzzleDTO{
		Puzzle: p, GameID: rec.GameID, Title: rec.Title, Motif: rec.Motif,
		Rating: rec.Rating, Variant: rec.Variant, Generated: true,
		Badge: "generated", CreatedAt: rec.CreatedAt,
	}, true
}

func handleGeneratedPuzzles(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	owner := generatedPuzzleOwner(r, mgr, r.URL.Query().Get("sessionToken"))
	if owner == "" {
		writeJSON(w, http.StatusForbidden, GeneratedPuzzlesResponse{Error: "Bu işlem için giriş yapılmalı", Puzzles: []GeneratedPuzzleDTO{}})
		return
	}
	puzzles := []GeneratedPuzzleDTO{}
	if mgr.Store() != nil {
		records, err := mgr.Store().ListCustomPuzzles(owner)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, GeneratedPuzzlesResponse{Error: "storage error", Puzzles: puzzles})
			return
		}
		motif := strings.TrimSpace(r.URL.Query().Get("motif"))
		gameID := strings.TrimSpace(r.URL.Query().Get("gameId"))
		for _, rec := range records {
			if rec.Source != generatedPuzzleSource || rec.OwnerID != owner {
				continue
			}
			if motif != "" && rec.Motif != motif {
				continue
			}
			if gameID != "" && rec.GameID != gameID {
				continue
			}
			if dto, ok := generatedPuzzleDTO(rec); ok {
				puzzles = append(puzzles, dto)
			}
		}
	}
	sort.SliceStable(puzzles, func(i, j int) bool {
		if !puzzles[i].CreatedAt.Equal(puzzles[j].CreatedAt) {
			return puzzles[i].CreatedAt.After(puzzles[j].CreatedAt)
		}
		return puzzles[i].ID < puzzles[j].ID
	})
	writeJSON(w, http.StatusOK, GeneratedPuzzlesResponse{
		OK: true, Puzzles: puzzles, GeneratedCount: len(puzzles), Badge: "generated",
	})
}

func handleGeneratedPuzzleDelete(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	token := ""
	if id == "" || token == "" {
		var req struct {
			ID           string `json:"id"`
			SessionToken string `json:"sessionToken,omitempty"`
		}
		if err := decode(r, &req); err == nil {
			if id == "" {
				id = strings.TrimSpace(req.ID)
			}
			token = req.SessionToken
		}
	}
	owner := generatedPuzzleOwner(r, mgr, token)
	if owner == "" {
		writeJSON(w, http.StatusForbidden, GeneratedPuzzlesResponse{Error: "Bu işlem için giriş yapılmalı", Puzzles: []GeneratedPuzzleDTO{}})
		return
	}
	if id == "" {
		writeJSON(w, http.StatusBadRequest, GeneratedPuzzlesResponse{Error: "id required", Puzzles: []GeneratedPuzzleDTO{}})
		return
	}
	if mgr.Store() == nil {
		writeJSON(w, http.StatusServiceUnavailable, GeneratedPuzzlesResponse{Error: "storage unavailable", Puzzles: []GeneratedPuzzleDTO{}})
		return
	}
	rec, found, err := mgr.Store().GetCustomPuzzle(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, GeneratedPuzzlesResponse{Error: "storage error", Puzzles: []GeneratedPuzzleDTO{}})
		return
	}
	if !found || rec.Source != generatedPuzzleSource {
		writeJSON(w, http.StatusNotFound, GeneratedPuzzlesResponse{Error: "puzzle not found", Puzzles: []GeneratedPuzzleDTO{}})
		return
	}
	if rec.OwnerID != owner {
		writeJSON(w, http.StatusForbidden, GeneratedPuzzlesResponse{Error: "not your puzzle", Puzzles: []GeneratedPuzzleDTO{}})
		return
	}
	if err := mgr.Store().DeleteCustomPuzzle(id); err != nil {
		writeJSON(w, http.StatusInternalServerError, GeneratedPuzzlesResponse{Error: "storage error", Puzzles: []GeneratedPuzzleDTO{}})
		return
	}
	Audit(owner, "puzzle.generated.delete", map[string]any{"puzzleId": id})
	writeJSON(w, http.StatusOK, GeneratedPuzzlesResponse{OK: true, Puzzles: []GeneratedPuzzleDTO{}})
}

// generatedPuzzleRecords returns only the caller's generated records.
func generatedPuzzleRecords(r *http.Request, mgr *Manager) (string, []storage.CustomPuzzle) {
	owner := generatedPuzzleOwner(r, mgr, r.URL.Query().Get("sessionToken"))
	if owner == "" || mgr.Store() == nil {
		return owner, nil
	}
	records, err := mgr.Store().ListCustomPuzzles(owner)
	if err != nil {
		return owner, nil
	}
	out := make([]storage.CustomPuzzle, 0)
	for _, rec := range records {
		if rec.Source == generatedPuzzleSource && rec.OwnerID == owner {
			out = append(out, rec)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return owner, out
}
