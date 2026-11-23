package server

import (
	"net/http"
	"strings"

	"go-satranc/internal/chess"
)

type BerserkRequest struct {
	GameID   string `json:"gameId"`
	RoomID   string `json:"roomId"`
	Color    string `json:"color"`
	ClientID string `json:"clientId"`
}

func handleBerserk(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/games/"), "/berserk")
	var req BerserkRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid JSON"})
		return
	}
	if id == "" {
		id = req.GameID
	}
	color := chessColor(req.Color)

	if req.RoomID != "" {
		room, ok := mgr.Rooms().Get(req.RoomID)
		if !ok {
			writeJSON(w, http.StatusBadRequest, APIError{Error: "room not found"})
			return
		}
		room.mu.Lock()
		seat := seatByTokenLocked(room, req.ClientID)
		if seat == nil {
			seat = seatOfLocked(room, req.ClientID)
		}
		room.mu.Unlock()
		if seat == nil {
			writeJSON(w, http.StatusBadRequest, APIError{Error: "you are not seated"})
			return
		}
		color = seat.Color
		g := room.Game
		g.mu.Lock()
		err := g.Berserk(color)
		g.mu.Unlock()
		if err != nil {
			writeJSON(w, http.StatusBadRequest, APIError{Error: err.Error()})
			return
		}
		mgr.Rooms().Broadcast(room, "berserk")
		writeJSON(w, http.StatusOK, SuccessResponse{OK: true})
		return
	}

	g, ok := mgr.Get(id)
	if !ok {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "game not found"})
		return
	}
	g.mu.Lock()
	err := g.Berserk(color)
	g.mu.Unlock()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, SuccessResponse{OK: true})
}

func chessColor(s string) chess.Color {
	if s == "b" || s == "black" {
		return chess.Black
	}
	return chess.White
}
