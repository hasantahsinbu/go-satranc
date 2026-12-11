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
	return fairPlaySeatAuthorized(mgr, r, room) || fairPlayRoomIsPublic(room)
}

// fairPlaySeatAuthorized reports proven seat possession (seat token or a
// session bound to the seat). Reading a public room's report is allowed for
// anyone, but writing telemetry mutates the record, so the write path
// requires a seat (MINIPRO-8).
func fairPlaySeatAuthorized(mgr *Manager, r *http.Request, room *Room) bool {
	if room == nil {
		return false
	}
	clientID := strings.TrimSpace(r.URL.Query().Get("clientId"))
	token := strings.TrimSpace(r.URL.Query().Get("sessionToken"))
	room.mu.Lock()
	defer room.mu.Unlock()
	ok := clientID != "" && mgr.Rooms().sessions != nil && mgr.Rooms().sessions.AuthorizeSeat(room, clientID, token)
	if !ok && clientID != "" {
		ok = seatByTokenLocked(room, clientID) != nil
	}
	return ok
}

func fairPlayRoomIsPublic(room *Room) bool {
	if room == nil {
		return false
	}
	room.mu.Lock()
	defer room.mu.Unlock()
	return room.IsPublic
}

func authorizeFairPlayTelemetry(mgr *Manager, r *http.Request, g *Game, room *Room) bool {
	if g == nil {
		return false
	}
	if room == nil {
		return authorizeGame(mgr, r, g, "")
	}
	return fairPlaySeatAuthorized(mgr, r, room)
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
	if !authorizeFairPlayTelemetry(mgr, r, g, room) {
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
	// The per-board timing/engine report is a host review tool: only the
	// arena host (validated session identity or server-issued host key) may
	// read it. Previously any caller who knew an arena id could fetch it
	// (MINIPRO-8).
	am := mgr.Arenas()
	arena := am.resolve(id)
	if arena == nil {
		writeJSON(w, http.StatusNotFound, ArenaFairPlayResponse{OK: false, ArenaID: id})
		return
	}
	identity := arenaHostIdentity(r, mgr, strings.TrimSpace(r.URL.Query().Get("sessionToken")))
	hostKey := strings.TrimSpace(r.URL.Query().Get("hostKey"))
	am.mu.Lock()
	authorized := authorizeHostLocked(arena, identity, hostKey)
	am.mu.Unlock()
	if !authorized {
		writeJSON(w, http.StatusForbidden, ArenaFairPlayResponse{OK: false, ArenaID: id})
		return
	}
	report := mgr.FairPlay().ArenaReport(id)
	if !report.OK {
		writeJSON(w, http.StatusNotFound, report)
		return
	}
	writeJSON(w, http.StatusOK, report)
}
