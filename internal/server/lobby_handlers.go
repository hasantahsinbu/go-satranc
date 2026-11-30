package server

import (
	"net/http"
	"strings"
)

// handleLobbyList serves the public-game browser. Spectating is an
// authenticated-only capability (mission §5.1), so anonymous visitors and
// logged-out accounts are rejected on the server, never only in the UI.
func handleLobbyList(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	if AuthenticatedUserID(mgr, r, spectatorToken(r)) == "" {
		writeJSON(w, http.StatusUnauthorized, APIError{Error: "authentication required to spectate"})
		return
	}
	rooms := mgr.Rooms().PublicRooms()
	if rooms == nil {
		rooms = []LobbyRoom{}
	}
	writeJSON(w, http.StatusOK, LobbyResponse{OK: true, Rooms: rooms})
}

func handleSpectate(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	if AuthenticatedUserID(mgr, r, spectatorToken(r)) == "" {
		writeJSON(w, http.StatusUnauthorized, APIError{Error: "authentication required to spectate"})
		return
	}
	roomID := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/rooms/"), "/spectate")
	id, st, err := mgr.Rooms().RegisterSpectator(roomID)
	if err != nil {
		roomError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, SpectateResponse{OK: true, RoomID: roomID, SpectatorID: id, State: st})
}
