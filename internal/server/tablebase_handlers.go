package server

import (
	"net/http"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
)

type TablebaseProbeRequest struct {
	FEN     string `json:"fen"`
	Timeout int    `json:"timeoutMs,omitempty"`
}

func handleTablebaseProbe(w http.ResponseWriter, r *http.Request) {
	var req TablebaseProbeRequest
	if err := decode(r, &req); err != nil || req.FEN == "" {
		writeJSON(w, http.StatusBadRequest, ai.TablebaseResult{})
		return
	}
	pos, err := chess.FromFEN(req.FEN)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, ai.TablebaseResult{})
		return
	}
	timeout := 1500 * time.Millisecond
	if req.Timeout > 0 && req.Timeout <= 5000 {
		timeout = time.Duration(req.Timeout) * time.Millisecond
	}
	writeJSON(w, http.StatusOK, ai.TablebaseProbe(&pos, timeout))
}

type OpeningDrillResponse struct {
	OK     bool              `json:"ok"`
	Drills []ai.OpeningDrill `json:"drills"`
	Error  string            `json:"error,omitempty"`
}

func handleOpeningDrills(w http.ResponseWriter, r *http.Request) {
	side := r.URL.Query().Get("side")
	limit := 0
	if v := r.URL.Query().Get("limit"); v != "" {
		for _, ch := range v {
			if ch < '0' || ch > '9' {
				writeJSON(w, http.StatusBadRequest, OpeningDrillResponse{Error: "invalid limit"})
				return
			}
			limit = limit*10 + int(ch-'0')
			if limit > 100 {
				limit = 100
			}
		}
	}
	writeJSON(w, http.StatusOK, OpeningDrillResponse{OK: true, Drills: ai.OpeningDrillsForSide(side, limit)})
}

type OpeningDrillVerifyRequest struct {
	ID         string   `json:"id"`
	Moves      []string `json:"moves"`
	ElapsedMs  int64    `json:"elapsedMs,omitempty"`
	ElapsedSec int      `json:"elapsedSec,omitempty"`
}

func handleOpeningDrillVerify(w http.ResponseWriter, r *http.Request) {
	var req OpeningDrillVerifyRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, ai.OpeningDrillValidation{})
		return
	}
	elapsed := time.Duration(req.ElapsedMs) * time.Millisecond
	if elapsed <= 0 && req.ElapsedSec > 0 {
		elapsed = time.Duration(req.ElapsedSec) * time.Second
	}
	writeJSON(w, http.StatusOK, ai.VerifyOpeningDrill(req.ID, req.Moves, elapsed))
}
