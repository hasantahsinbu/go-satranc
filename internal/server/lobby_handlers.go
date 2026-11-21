package server

import (
	"net/http"
	"strings"
)

func handleLobbyList(w http.ResponseWriter, mgr *Manager) {
	rooms := mgr.Rooms().PublicRooms()
	if rooms == nil {
		rooms = []LobbyRoom{}
	}
	writeJSON(w, http.StatusOK, LobbyResponse{OK: true, Rooms: rooms})
}

func handleSpectate(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	roomID := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/rooms/"), "/spectate")
	id, st, err := mgr.Rooms().RegisterSpectator(roomID)
	if err != nil {
		roomError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, SpectateResponse{OK: true, RoomID: roomID, SpectatorID: id, State: st})
}
