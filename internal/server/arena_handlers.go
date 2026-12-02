package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// arenaHostIdentity resolves the caller's server-issued identity from a body
// token or the session cookie. Body hostId values are deliberately ignored.
func arenaHostIdentity(r *http.Request, mgr *Manager, token string) string {
	if token == "" {
		if cookie, err := r.Cookie(sessionCookieName); err == nil {
			token = cookie.Value
		}
	}
	return IdentityFromToken(mgr.Sessions(), token)
}

func requireHostIdentity(w http.ResponseWriter, r *http.Request, mgr *Manager, token string) (string, bool) {
	identity := arenaHostIdentity(r, mgr, token)
	if identity == "" {
		writeJSON(w, http.StatusForbidden, ArenaResponse{Error: "authentication required"})
		return "", false
	}
	return identity, true
}

func handleArenaCreate(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req ArenaRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, ArenaResponse{Error: "invalid JSON"})
		return
	}
	identity, ok := requireHostIdentity(w, r, mgr, req.SessionToken)
	if !ok {
		return
	}
	req.HostIdentity, req.HostID = identity, ""
	a, err := mgr.Arenas().Create(req)
	if err != nil {
		writeJSON(w, http.StatusOK, ArenaResponse{Error: err.Error()})
		return
	}
	state, _ := mgr.Arenas().State(a.ID)
	state.InviteURL = "/?arena=" + a.Code
	playerToken := ""
	if req.PlayerID != "" {
		req.PlayerID = identity
		if _, err := mgr.Arenas().JoinWithSession(a.ID, req.PlayerID, req.PlayerName, req.Password, identity); err != nil {
			writeJSON(w, http.StatusForbidden, ArenaResponse{Error: err.Error()})
			return
		}
		playerToken = requestToken(r, req.SessionToken)
		state, _ = mgr.Arenas().State(a.ID)
		state.InviteURL = "/?arena=" + a.Code
	}
	writeJSON(w, http.StatusOK, ArenaResponse{OK: true, ID: a.ID, Code: a.Code, HostKey: a.HostKey, PlayerToken: playerToken, State: &state})
}

// issuePlayerToken binds a tournament player id to a server-issued credential
// so seat provisioning cannot be requested with a publicly visible id.
func issuePlayerToken(mgr *Manager, playerID string) string {
	if mgr.Sessions() == nil || playerID == "" {
		return ""
	}
	sess, err := mgr.Sessions().Issue("", playerID)
	if err != nil {
		return ""
	}
	return sess.Token
}

func handleArenaJoin(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req ArenaRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, ArenaResponse{Error: "invalid JSON"})
		return
	}
	credential := requestToken(r, req.SessionToken)
	identity := IdentityFromToken(mgr.Sessions(), credential)
	if credential != "" && identity == "" {
		writeJSON(w, http.StatusUnauthorized, ArenaResponse{Error: "invalid player credential"})
		return
	}
	if identity != "" {
		req.PlayerID = identity
	}
	a, err := mgr.Arenas().JoinWithSession(req.Code, req.PlayerID, req.PlayerName, req.Password, identity)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, ErrArenaPlayerAuth) {
			status = http.StatusForbidden
		}
		writeJSON(w, status, ArenaResponse{Error: err.Error()})
		return
	}
	playerToken := credential
	if identity == "" {
		// Only a proven first join reaches this branch. Existing IDs without a
		// credential are rejected inside the manager's locked join transition.
		playerToken = issuePlayerToken(mgr, req.PlayerID)
		if playerToken == "" {
			writeJSON(w, http.StatusInternalServerError, ArenaResponse{Error: "could not issue player credential"})
			return
		}
		setSessionCookie(w, r, playerToken)
	}
	state, _ := mgr.Arenas().State(a.ID)
	state.InviteURL = "/?arena=" + a.Code
	writeJSON(w, http.StatusOK, ArenaResponse{OK: true, ID: a.ID, Code: a.Code,
		PlayerToken: playerToken, State: &state})
}

func handleArenaState(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	id := r.URL.Query().Get("id")
	if id == "" {
		id = r.URL.Query().Get("code")
	}
	state, ok := mgr.Arenas().State(id)
	if !ok {
		writeJSON(w, http.StatusOK, ArenaResponse{Error: "arena not found"})
		return
	}
	writeJSON(w, http.StatusOK, ArenaResponse{OK: true, State: &state})
}

func handleArenaList(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	arenas := mgr.Arenas().PublicArenas()
	out := make([]ArenaStateJSON, 0, len(arenas))
	for _, a := range arenas {
		st, ok := mgr.Arenas().State(a.ID)
		if ok {
			out = append(out, st)
		}
	}
	writeJSON(w, http.StatusOK, ArenaResponse{OK: true, Arenas: out})
}

func handleArenaEvents(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	id := r.URL.Query().Get("id")
	if _, ok := mgr.Arenas().State(id); !ok {
		http.Error(w, "arena not found", http.StatusNotFound)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	_, _ = w.Write([]byte(": connected\n\n"))
	flusher.Flush()

	events, cancel := mgr.Arenas().transport.Subscribe("arena:" + id)
	defer cancel()
	send := func(name string, payload any) {
		raw, _ := json.Marshal(payload)
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, raw)
		flusher.Flush()
	}
	for _, replayed := range mgr.Arenas().transport.Replay("arena:"+id, lastEventID(r)) {
		payload := any(replayed)
		if len(replayed.Data) > 0 {
			payload = replayed.Data
		}
		send(replayed.Type, payload)
	}
	st, _ := mgr.Arenas().State(id)
	send("arena_leaderboard", st)
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case ev, open := <-events:
			if !open {
				return
			}
			payload := any(ev)
			if len(ev.Data) > 0 {
				payload = ev.Data
			}
			send(ev.Type, payload)
		case <-ticker.C:
			_, _ = fmt.Fprint(w, ": keepalive\n\n")
			flusher.Flush()
		case <-r.Context().Done():
			return
		}
	}
}

func handleTournamentCreate(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req ArenaRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, ArenaResponse{Error: "invalid JSON"})
		return
	}
	identity, ok := requireHostIdentity(w, r, mgr, req.SessionToken)
	if !ok {
		return
	}
	req.HostIdentity, req.HostID = identity, ""
	req.IsPublic = true
	a, err := mgr.Arenas().Create(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, ArenaResponse{Error: err.Error()})
		return
	}
	state, _ := mgr.Arenas().State(a.ID)
	state.InviteURL = "/?arena=" + a.Code
	playerToken := ""
	if req.PlayerID != "" {
		req.PlayerID = identity
		if _, err := mgr.Arenas().JoinWithSession(a.ID, req.PlayerID, req.PlayerName, req.Password, identity); err != nil {
			writeJSON(w, http.StatusForbidden, ArenaResponse{Error: err.Error()})
			return
		}
		playerToken = requestToken(r, req.SessionToken)
		state, _ = mgr.Arenas().State(a.ID)
		state.InviteURL = "/?arena=" + a.Code
	}
	writeJSON(w, http.StatusOK, ArenaResponse{OK: true, ID: a.ID, Code: a.Code,
		HostKey: a.HostKey, PlayerToken: playerToken, State: &state})
}

func handleTournamentSettings(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/tournaments/"), "/settings")
	var req TournamentSettingsRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, ArenaResponse{Error: "invalid JSON"})
		return
	}
	req.HostIdentity, req.HostID = arenaHostIdentity(r, mgr, req.SessionToken), ""
	if err := mgr.Arenas().UpdateSettings(id, req); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, ErrArenaUnauthorized) {
			status = http.StatusForbidden
		}
		writeJSON(w, status, ArenaResponse{Error: err.Error()})
		return
	}
	Audit(req.HostIdentity, "tournament.settings", map[string]any{"arenaId": id, "result": "ok"})
	state, _ := mgr.Arenas().State(id)
	writeJSON(w, http.StatusOK, ArenaResponse{OK: true, ID: id, State: &state})
}

func handleTournamentAction(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/tournaments/")
	parts := strings.Split(trimmed, "/")
	if len(parts) != 2 {
		writeJSON(w, http.StatusBadRequest, ArenaResponse{Error: "invalid action path"})
		return
	}
	var req TournamentSettingsRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, ArenaResponse{Error: "invalid JSON"})
		return
	}
	if req.Action == "" {
		req.Action = parts[1]
	}
	req.HostIdentity, req.HostID = arenaHostIdentity(r, mgr, req.SessionToken), ""
	if err := mgr.Arenas().HostAction(parts[0], req); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, ErrArenaUnauthorized) {
			status = http.StatusForbidden
			Audit(req.HostIdentity, "tournament.action.denied", map[string]any{"arenaId": parts[0], "action": req.Action})
		}
		writeJSON(w, status, ArenaResponse{Error: err.Error()})
		return
	}
	Audit(req.HostIdentity, "tournament.action", map[string]any{"arenaId": parts[0], "action": req.Action})
	state, _ := mgr.Arenas().State(parts[0])
	writeJSON(w, http.StatusOK, ArenaResponse{OK: true, ID: parts[0], State: &state})
}

func handleArenaSeat(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req ArenaSeatRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, ArenaResponse{Error: "invalid JSON"})
		return
	}
	identity := IdentityFromToken(mgr.Sessions(), requestToken(r, req.SessionToken))
	if identity == "" || identity != req.PlayerID {
		writeJSON(w, http.StatusForbidden, ArenaResponse{Error: "player credential required"})
		return
	}
	clientID, token, color, err := mgr.Arenas().ProvisionSeat(req.ArenaID, req.RoomID, req.PlayerID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, ArenaResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, ArenaSeatResponse{
		OK: true, RoomID: req.RoomID, ClientID: clientID, SeatToken: token, Color: color,
	})
}

func handleArenaLeave(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/arenas/"), "/leave")
	var req ArenaRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, ArenaResponse{Error: "invalid JSON"})
		return
	}
	identity := IdentityFromToken(mgr.Sessions(), requestToken(r, req.SessionToken))
	if identity == "" {
		writeJSON(w, http.StatusForbidden, ArenaResponse{Error: "player credential required"})
		return
	}
	if req.PlayerID != identity {
		writeJSON(w, http.StatusForbidden, ArenaResponse{Error: "player credential does not match identity"})
		return
	}
	if err := mgr.Arenas().LeaveWithIdentity(id, req.PlayerID, identity); err != nil {
		writeJSON(w, http.StatusForbidden, ArenaResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, ArenaResponse{OK: true})
}
