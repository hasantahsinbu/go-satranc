package server

import (
	"net/http"
	"strings"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
)

// handleEndgameDrills lists endgame drills for one variant. Solutions stay on
// the server and are only revealed by a failed verification attempt.
func handleEndgameDrills(w http.ResponseWriter, r *http.Request) {
	if requestCanceled(w, r) {
		return
	}
	variant := strings.TrimSpace(r.URL.Query().Get("variant"))
	if variant != "" && !chess.IsVariantValid(variant) {
		writeJSON(w, http.StatusBadRequest, EndgameDrillsResponse{Error: "unknown variant", Drills: []EndgameDrillDTO{}})
		return
	}
	out := EndgameDrillsResponse{OK: true, Drills: []EndgameDrillDTO{}}
	for _, d := range ai.EndgameDrills {
		if variant != "" && chess.NormalizeVariant(d.Variant) != chess.NormalizeVariant(variant) {
			continue
		}
		item := EndgameDrillDTO{
			ID: d.ID, Variant: d.Variant, Theme: d.Theme, FEN: d.FEN,
			Goal: d.Goal, Hint: d.Hint, Rating: d.Rating,
		}
		if pos, err := chess.FromFEN(d.FEN); err == nil {
			if tb, ok := ai.TablebaseCached(&pos); ok {
				item.Tablebase = &tb
			}
		}
		out.Drills = append(out.Drills, item)
	}
	writeJSON(w, http.StatusOK, out)
}

// handleEndgameVerify replays the submitted moves and checks them against the
// drill's verified solution. Variant goals are validated by VerifyEndgameDrill
// before any client move is considered.
func handleEndgameVerify(w http.ResponseWriter, r *http.Request) {
	if requestCanceled(w, r) {
		return
	}
	var req EndgameVerifyRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, EndgameVerifyResponse{Error: "geçersiz JSON"})
		return
	}
	drill, ok := ai.EndgameDrillByID(req.ID)
	if !ok {
		writeJSON(w, http.StatusNotFound, EndgameVerifyResponse{Error: "unknown drill"})
		return
	}
	if err := ai.VerifyEndgameDrill(drill); err != nil {
		writeJSON(w, http.StatusInternalServerError, EndgameVerifyResponse{Error: "drill verification failed"})
		return
	}
	pos, err := chess.FromFEN(drill.FEN)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, EndgameVerifyResponse{Error: "geçersiz ders konumu"})
		return
	}
	solved := len(req.Moves) == len(drill.Solution)
	if solved {
		for i, token := range req.Moves {
			mv, ok := matchMove(&pos, token)
			if !ok || !strings.EqualFold(moveToUCI(mv), drill.Solution[i]) {
				solved = false
				break
			}
			chess.MakeMove(&pos, mv)
		}
	}
	resp := EndgameVerifyResponse{OK: true, Solved: solved}
	if solved {
		resp.Message = "Ders çözüldü"
	} else {
		resp.Message = "Çözüm hamlesi değil"
		resp.Solution = drill.Solution[0]
	}
	writeJSON(w, http.StatusOK, resp)
}
