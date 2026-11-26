package server

import (
	"errors"
	"net/http"
	"strings"

	"go-satranc/internal/chess"
)

type BerserkRequest struct {
	GameID   string `json:"gameId"`
	RoomID   string `json:"roomId"`
	Color    string `json:"color"`
	ClientID string `json:"clientId"`
	Token    string `json:"token"`
}

var (
	errBerserkNoSeat      = errors.New("you are not seated")
	errBerserkNotStarted  = errors.New("game has not started")
	errBerserkNotAllowed  = errors.New("berserk is disabled for this tournament")
	errBerserkNotEligible = errors.New("not an active tournament pairing")
)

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

	// Resolve the authoritative room first. Tournament games are not always in
	// Manager.games, so the room registry is the source of truth for pairings.
	var room *Room
	if req.RoomID != "" {
		room, _ = mgr.Rooms().Get(req.RoomID)
	}
	if room == nil {
		room = mgr.Rooms().RoomForGame(id)
	}
	if room != nil {
		room.mu.Lock()
		if !room.Started {
			room.mu.Unlock()
			writeJSON(w, http.StatusBadRequest, APIError{Error: errBerserkNotStarted.Error()})
			return
		}
		seat := seatByTokenLocked(room, req.ClientID)
		if seat == nil {
			seat = seatOfLocked(room, req.ClientID)
		}
		if seat == nil {
			room.mu.Unlock()
			writeJSON(w, http.StatusBadRequest, APIError{Error: errBerserkNoSeat.Error()})
			return
		}
		if mgr.Sessions() != nil && req.Token != "" && !mgr.Sessions().AuthorizeSeat(room, req.ClientID, req.Token) {
			room.mu.Unlock()
			writeJSON(w, http.StatusForbidden, APIError{Error: errBerserkNoSeat.Error()})
			return
		}
		color := seat.Color
		game := room.Game
		roomID := room.ID
		room.mu.Unlock()

		arena, pairing := mgr.Arenas().PairingForRoom(roomID)
		if arena != nil {
			if !arena.AllowBerserk || arena.Status != "running" {
				writeJSON(w, http.StatusForbidden, APIError{Error: errBerserkNotAllowed.Error()})
				return
			}
			if pairing == nil || pairing.Finished {
				writeJSON(w, http.StatusForbidden, APIError{Error: errBerserkNotEligible.Error()})
				return
			}
			playerID := req.ClientID
			if playerID == pairing.WhiteClientID {
				playerID = pairing.White
			} else if playerID == pairing.BlackClientID {
				playerID = pairing.Black
			}
			if playerID != pairing.White && playerID != pairing.Black {
				writeJSON(w, http.StatusForbidden, APIError{Error: errBerserkNotEligible.Error()})
				return
			}
			expected := chess.Black
			if playerID == pairing.White {
				expected = chess.White
			}
			if color != expected {
				writeJSON(w, http.StatusForbidden, APIError{Error: errBerserkNotEligible.Error()})
				return
			}
		}

		game.mu.Lock()
		err := game.Berserk(color)
		game.mu.Unlock()
		if err != nil {
			writeJSON(w, http.StatusBadRequest, APIError{Error: err.Error()})
			return
		}
		if room, ok := mgr.Rooms().Get(roomID); ok {
			mgr.Rooms().Broadcast(room, "berserk")
		}
		writeJSON(w, http.StatusOK, SuccessResponse{OK: true})
		return
	}

	g, ok := mgr.Get(id)
	if !ok {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "game not found"})
		return
	}
	color := chessColor(req.Color)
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
