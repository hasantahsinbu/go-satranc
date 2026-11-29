package server

import (
	"net/http"
	"sort"

	"go-satranc/internal/ai"
)

// TurkishMotifs is the canonical terminology for verified tactical motifs.
// Keys are stable English identifiers; labels are the exact Turkish names
// required by the Turkish-first UI.
var TurkishMotifs = map[string]string{
	ai.MotifFork:            "Çatal",
	ai.MotifPin:             "Açmaz",
	ai.MotifSkewer:          "Şiş",
	ai.MotifDiscoveredCheck: "Ara şah",
	ai.MotifSmotheredMate:   "Boğmaca matı",
	ai.MotifCorridorMate:    "Koridor matı",
	ai.MotifSacrificialMate: "Fedalı mat",
}

type MotifDTO struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

type TacticsResponse struct {
	OK     bool        `json:"ok"`
	Error  string      `json:"error,omitempty"`
	Motifs []MotifDTO  `json:"motifs,omitempty"`
	Puzzles []ai.Puzzle `json:"puzzles,omitempty"`
}

// verifiedPuzzles returns only puzzle-bank entries that passed engine
// verification, so theme filters never expose a fabricated solution.
func verifiedPuzzles() []ai.Puzzle {
	out := make([]ai.Puzzle, 0, len(ai.Puzzles))
	for _, p := range ai.Puzzles {
		if verified, ok := ai.PuzzleByID(p.ID); ok && verified.ID == p.ID {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func handleTacticsMotifs(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	counts := map[string]int{}
	for _, p := range verifiedPuzzles() {
		if p.Motif != "" {
			counts[p.Motif]++
		}
	}
	out := make([]MotifDTO, 0, len(TurkishMotifs))
	for key, label := range TurkishMotifs {
		out = append(out, MotifDTO{Key: key, Label: label, Count: counts[key]})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	writeJSON(w, http.StatusOK, TacticsResponse{OK: true, Motifs: out})
}

func handleTacticsPuzzles(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	motif := r.URL.Query().Get("motif")
	if motif != "" {
		if _, ok := TurkishMotifs[motif]; !ok {
			writeJSON(w, http.StatusBadRequest, TacticsResponse{Error: "unknown motif"})
			return
		}
	}
	out := []ai.Puzzle{}
	for _, p := range verifiedPuzzles() {
		if motif == "" || p.Motif == motif {
			out = append(out, p)
		}
	}
	writeJSON(w, http.StatusOK, TacticsResponse{OK: true, Puzzles: out})
}
