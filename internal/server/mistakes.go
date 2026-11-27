package server

import (
	"net/http"
)

// isMistakeClassification reports whether a classification belongs in the
// review queue. Good and brilliant moves are intentionally excluded.
func isMistakeClassification(classification string) bool {
	switch classification {
	case "Inaccuracy", "Mistake", "Blunder", "?!", "?", "??":
		return true
	default:
		return false
	}
}

// handleAnalyzeMistakes converts a game analysis into a replayable queue of
// mistakes. Each entry carries the position before and after the mistake plus
// the engine's best move, so a client can jump to the mistake and replay both
// the played move and the stronger alternative.
func handleAnalyzeMistakes(w http.ResponseWriter, r *http.Request) {
	if requestCanceled(w, r) {
		return
	}
	var req AnalyzeRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, MistakesResponse{Error: "invalid JSON"})
		return
	}
	result, status := analyzeGame(r, req)
	if status != http.StatusOK {
		writeJSON(w, status, MistakesResponse{Error: result.Error})
		return
	}
	out := MistakesResponse{OK: true, Variant: result.Variant, Mistakes: []Mistake{}}
	for _, p := range result.Plies {
		if !isMistakeClassification(p.Classification) {
			continue
		}
		out.Mistakes = append(out.Mistakes, Mistake{
			Ply:            p.Ply,
			SAN:            p.SAN,
			Color:          p.Color,
			FEN:            p.PrevFEN,
			NextFEN:        p.FEN,
			PlayedUCI:      p.Move,
			BestMoveUCI:    p.BestAltUCI,
			BestMoveSAN:    p.BestAltSAN,
			Classification: p.Classification,
			Loss:           p.Loss,
		})
	}
	writeJSON(w, http.StatusOK, out)
}
