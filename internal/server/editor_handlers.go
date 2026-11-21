package server

import (
	"net/http"
	"strings"

	"go-satranc/internal/chess"
)

func handleValidateFEN(w http.ResponseWriter, r *http.Request) {
	var req ValidateFENRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, ValidateFENResponse{Error: "invalid JSON"})
		return
	}
	fen := strings.TrimSpace(req.FEN)
	if fen == "" {
		writeJSON(w, http.StatusOK, ValidateFENResponse{OK: false, Error: "enter a FEN"})
		return
	}
	pos, err := chess.FromFEN(fen)
	if err != nil {
		if verr := chess.ValidateFEN(fen); verr != nil {
			writeJSON(w, http.StatusOK, ValidateFENResponse{OK: false, Error: verr.Error()})
			return
		}
		writeJSON(w, http.StatusOK, ValidateFENResponse{OK: false, Error: err.Error()})
		return
	}
	variant := pos.Variant
	if variant == "" {
		variant = string(chess.VariantStandard)
	}
	writeJSON(w, http.StatusOK, ValidateFENResponse{OK: true, Variant: variant})
}

func handleStartFromFEN(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req StartFromFENRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, StartFromFENResponse{Error: "invalid JSON"})
		return
	}
	fen := strings.TrimSpace(req.FEN)
	if fen == "" {
		writeJSON(w, http.StatusBadRequest, StartFromFENResponse{Error: "enter a FEN"})
		return
	}
	if _, err := chess.FromFEN(fen); err != nil {
		writeJSON(w, http.StatusBadRequest, StartFromFENResponse{Error: "invalid FEN: " + err.Error()})
		return
	}
	variant := req.Variant
	if variant == "" {
		variant = string(chess.VariantStandard)
	}

	if req.CreateRoom {
		s := Settings{
			TimeControl: "custom", BaseSeconds: req.BaseSeconds, IncrementSeconds: req.IncrementSeconds,
			Side: "white", Difficulty: "medium", FEN: fen, Variant: variant,
		}
		if s.BaseSeconds == 0 && s.IncrementSeconds == 0 {
			s.BaseSeconds, s.IncrementSeconds = 180, 0
		}
		room, hostID := mgr.Rooms().CreateWithVisibility(s, chess.White, req.IsPublic)
		st, _ := mgr.Rooms().Snapshot(room.ID, hostID)
		writeJSON(w, http.StatusOK, StartFromFENResponse{OK: true, RoomID: room.ID, ClientID: hostID, SeatToken: room.Host.Token, Room: st})
		return
	}

	s := Settings{
		TimeControl: "custom", BaseSeconds: req.BaseSeconds, IncrementSeconds: req.IncrementSeconds,
		Side: req.Side, Difficulty: req.Difficulty, FEN: fen, Variant: variant,
	}
	if s.BaseSeconds == 0 && s.IncrementSeconds == 0 {
		s.BaseSeconds, s.IncrementSeconds = 180, 0
	}
	if s.Side == "" {
		s.Side = "white"
	}
	if s.Difficulty == "" {
		s.Difficulty = "medium"
	}
	s.Variant = variant
	normalize(&s)
	g, id := mgr.Create(s)
	g.mu.Lock()
	g.maybeStartAI()
	g.requestAnalysisLocked()
	st := g.stateLocked()
	g.mu.Unlock()
	writeJSON(w, http.StatusOK, StartFromFENResponse{OK: true, GameID: id, State: &st})
}
