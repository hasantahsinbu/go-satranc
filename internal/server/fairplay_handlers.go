package server

import (
	"encoding/json"
	"net/http"
	"strings"
)

func fairPlayGame(mgr *Manager, id string) (*Game, *Room) {
	if g, ok := mgr.Get(id); ok {
		return g, nil
	}
	if room := mgr.Rooms().RoomForGame(id); room != nil {
		room.mu.Lock()
		g := room.Game
		room.mu.Unlock()
		return g, room
	}
	return nil, nil
}

func authorizeFairPlay(mgr *Manager, r *http.Request, g *Game, room *Room) bool {
	if g == nil {
		return false
	}
	if room == nil {
		return authorizeGame(mgr, r, g, "")
	}
	clientID := strings.TrimSpace(r.URL.Query().Get("clientId"))
	token := strings.TrimSpace(r.URL.Query().Get("sessionToken"))
	room.mu.Lock()
	public := room.IsPublic
	ok := clientID != "" && mgr.Rooms().sessions != nil && mgr.Rooms().sessions.AuthorizeSeat(room, clientID, token)
	if !ok && clientID != "" {
		ok = seatByTokenLocked(room, clientID) != nil
	}
	room.mu.Unlock()
	return ok || public
}

func handleGameFairPlay(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/game/"), "/fairplay")
	g, room := fairPlayGame(mgr, id)
	if g == nil {
		writeJSON(w, http.StatusNotFound, FairPlayReport{GameID: id})
		return
	}
	if !authorizeFairPlay(mgr, r, g, room) {
		writeJSON(w, http.StatusForbidden, FairPlayReport{GameID: id})
		return
	}
	writeJSON(w, http.StatusOK, mgr.FairPlay().Analyze(g))
}

func handleGameTelemetry(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/game/"), "/telemetry")
	g, room := fairPlayGame(mgr, id)
	if g == nil {
		writeJSON(w, http.StatusNotFound, APIError{Error: "game not found"})
		return
	}
	if !authorizeFairPlay(mgr, r, g, room) {
		writeJSON(w, http.StatusForbidden, APIError{Error: "credential required"})
		return
	}
	var upd FairPlayTelemetryUpdate
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&upd); err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid JSON"})
		return
	}
	mgr.FairPlay().RecordTelemetry(g, upd)
	writeJSON(w, http.StatusOK, SuccessResponse{OK: true})
}

func handleArenaFairPlay(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/arena/"), "/fairplay")
	report := mgr.FairPlay().ArenaReport(id)
	if !report.OK {
		writeJSON(w, http.StatusNotFound, report)
		return
	}
	writeJSON(w, http.StatusOK, report)
}
