package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
	"go-satranc/internal/realtime"
)

func handleConfig(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	book := ai.OpeningBookInfo()
	writeJSON(w, http.StatusOK, ConfigResponse{
		TransportMode:     mgr.Mode(),
		AblyKeyConfigured: mgr.AblyKeyConfigured(),
		Registered:        AuthenticatedUserID(mgr, r, "") != "",
		Threads:           ai.ConfiguredSearchWorkers(ai.Level{}),
		BookSource:        book.Source,
		BookEntries:       book.Entries,
		OwnBook:           book.Enabled,
		Variants:          append([]string(nil), ratedVariants...),
		TVEnabled:         mgr.TV() != nil,
	})
}

// handleAblyToken produces a signed Ably token request using only the
// server-configured key. Client-supplied keys are never accepted from URLs.
func handleAblyToken(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	key := mgr.ablyKey
	if key == "" {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "No Ably API key configured on server"})
		return
	}
	roomID := strings.TrimSpace(r.URL.Query().Get("roomId"))
	room, ok := mgr.Rooms().Get(roomID)
	if !ok {
		writeJSON(w, http.StatusNotFound, APIError{Error: "room not found"})
		return
	}
	spectatorID := strings.TrimSpace(r.URL.Query().Get("spectatorId"))
	role, clientID := "player", ""
	if spectatorID != "" {
		if AuthenticatedUserID(mgr, r, r.URL.Query().Get("sessionToken")) == "" {
			writeJSON(w, http.StatusUnauthorized, APIError{Error: "İzlemek için giriş yapılmalı"})
			return
		}
		room.mu.Lock()
		public := room.IsPublic
		room.mu.Unlock()
		if !public {
			// Match SSE: the spectator capability must have been registered, and
			// private rooms remain closed even to authenticated spectators.
			if !mgr.Rooms().IsSpectator(roomID, spectatorID) {
				writeJSON(w, http.StatusForbidden, APIError{Error: "spectator session not registered"})
				return
			}
			writeJSON(w, http.StatusForbidden, APIError{Error: "private room: spectators forbidden"})
			return
		}
		role, clientID = "spectator", spectatorID
	} else {
		credential := strings.TrimSpace(r.URL.Query().Get("clientId"))
		room.mu.Lock()
		if seat := seatByTokenLocked(room, credential); seat != nil {
			clientID = seat.ID
		} else if identity := IdentityFromToken(mgr.Sessions(), r.URL.Query().Get("sessionToken")); identity != "" {
			if seat := seatOfLocked(room, identity); seat != nil {
				clientID = seat.ID
			}
		}
		room.mu.Unlock()
		if clientID == "" {
			writeJSON(w, http.StatusUnauthorized, APIError{Error: "seat credential required"})
			return
		}
	}
	token, err := realtime.CreateScopedTokenRequest(key, clientID, roomID, role)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, token)
}

// filteredSSEData removes another player's private view from shared events.
func filteredSSEData(name string, payload any, viewerID string, spectator bool) []byte {
	if name == "state" {
		if ev, ok := payload.(realtime.Event); ok {
			return RoomEventForViewer(ev.Data, viewerID, spectator)
		}
		raw, _ := json.Marshal(payload)
		return RoomEventForViewer(raw, viewerID, spectator)
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return []byte(`{}`)
	}
	return raw
}

// requireSSEViewer enforces private-room subscription auth.
func requireSSEViewer(w http.ResponseWriter, r *http.Request, mgr *Manager, roomID, viewerID, spectatorID string) bool {
	room, ok := mgr.Rooms().Get(roomID)
	if !ok {
		writeJSON(w, http.StatusNotFound, RoomResponse{Error: "room not found"})
		return false
	}
	// A spectator must be an authenticated registered user even for a public
	// room. The spectator id is a capability, not an identity: possession of it
	// alone can never authorise a subscription.
	if spectatorID != "" {
		if !mgr.Rooms().IsSpectator(roomID, spectatorID) {
			writeJSON(w, http.StatusForbidden, RoomResponse{Error: "spectator session not registered"})
			return false
		}
		if AuthenticatedUserID(mgr, r, r.URL.Query().Get("sessionToken")) == "" {
			writeJSON(w, http.StatusForbidden, RoomResponse{Error: "İzlemek için giriş yapılmalı"})
			return false
		}
	}
	room.mu.Lock()
	public := room.IsPublic
	room.mu.Unlock()
	if public {
		return true
	}
	if spectatorID != "" || viewerID == "" || requireRoomCredential(mgr, roomID, viewerID, r.URL.Query().Get("sessionToken")) != nil {
		writeJSON(w, http.StatusForbidden, RoomResponse{Error: "Özel oda: giriş yapılmalı"})
		return false
	}
	return true
}

func roomError(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	if errors.Is(err, ErrSeatAuth) {
		status = http.StatusForbidden
	}
	writeJSON(w, status, RoomResponse{Error: err.Error()})
}

// requireRoomCredential rejects public seat ids used without a seat token or
// a session bound to that seat.
func requireRoomCredential(mgr *Manager, roomID, clientID, token string) error {
	room, ok := mgr.Rooms().Get(roomID)
	if !ok {
		return errors.New("room not found")
	}
	room.mu.Lock()
	defer room.mu.Unlock()
	if mgr.Rooms().sessions == nil {
		// Even in-process test managers must not accept a public id at the
		// HTTP boundary; only possession of the seat token counts.
		if seatByTokenLocked(room, clientID) == nil {
			return ErrSeatAuth
		}
		return nil
	}
	if !mgr.Rooms().sessions.AuthorizeSeat(room, clientID, token) {
		return ErrSeatAuth
	}
	return nil
}

// maxActiveRooms bounds live room objects. Empty rooms are reaped after
// EmptyRoomTTL, but at the 600/min/IP creation budget an attacker could
// still pin thousands of rooms (and their games) in memory; the cap makes
// the bound independent of source addresses (MINIPRO-8).
var maxActiveRooms = 2048

func handleRoomCreate(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req RoomRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, RoomResponse{Error: "invalid JSON"})
		return
	}
	if mgr.RoomCount() >= maxActiveRooms {
		w.Header().Set("Retry-After", "60")
		writeJSON(w, http.StatusTooManyRequests, RoomResponse{Error: "too many active rooms"})
		return
	}
	s := Settings{TimeControl: req.TimeControl, BaseSeconds: req.BaseSeconds, IncrementSeconds: req.IncrementSeconds,
		DelaySeconds: req.DelaySeconds, DelayType: req.DelayType,
		Side: "white", Difficulty: "medium", Variant: req.Variant}
	normalize(&s)
	hostColor := chess.White
	if req.Side == "black" {
		hostColor = chess.Black
	}
	owner, ok := ensureGameOwner(w, r, mgr)
	if !ok {
		return
	}
	room, hostID := mgr.Rooms().CreateWithVisibility(s, hostColor, req.IsPublic)
	room.mu.Lock()
	room.Host.Identity = owner
	syncRoomGamePlayersLocked(room)
	room.mu.Unlock()
	if req.BestOf == 3 || req.BestOf == 5 {
		room.mu.Lock()
		room.bestOf = req.BestOf
		room.seriesHost = hostColor
		room.seriesGame = 1
		room.mu.Unlock()
		room.Game.mu.Lock()
		room.Game.bestOf = req.BestOf
		room.Game.seriesGame = 1
		room.Game.mu.Unlock()
	}
	st, _ := mgr.Rooms().Snapshot(room.ID, hostID)
	invite := "/?room=" + url.QueryEscape(room.ID)
	if requestIsHTTPS(r) {
		invite = "https://" + r.Host + invite
	} else {
		invite = "http://" + r.Host + invite
	}
	writeJSON(w, http.StatusOK, RoomResponse{
		OK: true, RoomID: room.ID, ClientID: hostID, SeatToken: room.Host.Token,
		InviteURL: invite, State: st,
	})
}

func handleRoomJoin(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req RoomRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, RoomResponse{Error: "invalid JSON"})
		return
	}
	owner, ok := ensureGameOwner(w, r, mgr)
	if !ok {
		return
	}
	seat, err := mgr.Rooms().Join(req.RoomID, req.ClientID)
	if err != nil {
		roomError(w, err)
		return
	}
	room, ok := mgr.Rooms().Get(req.RoomID)
	if ok {
		room.mu.Lock()
		if seat.Identity == "" {
			seat.Identity = owner
		}
		syncRoomGamePlayersLocked(room)
		room.mu.Unlock()
	}
	st, err := mgr.Rooms().Snapshot(req.RoomID, seat.ID)
	if err != nil {
		roomError(w, err)
		return
	}
	room, ok = mgr.Rooms().Get(req.RoomID)
	if ok {
		mgr.Rooms().Broadcast(room, "friend_joined")
	}
	writeJSON(w, http.StatusOK, RoomResponse{
		OK: true, RoomID: req.RoomID, ClientID: seat.ID, SeatToken: seat.Token, State: st,
	})
}

func handleRoomStart(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req RoomRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, RoomResponse{Error: "invalid JSON"})
		return
	}
	if err := requireRoomCredential(mgr, req.RoomID, req.ClientID, req.SessionToken); err != nil {
		roomError(w, err)
		return
	}
	if err := mgr.Rooms().StartWithSession(req.RoomID, req.ClientID, req.SessionToken); err != nil {
		roomError(w, err)
		return
	}
	st, _ := mgr.Rooms().Snapshot(req.RoomID, req.ClientID)
	writeJSON(w, http.StatusOK, RoomResponse{OK: true, State: st})
}

func handleRoomMove(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req RoomRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, RoomResponse{Error: "invalid JSON"})
		return
	}
	// Move validates and applies in memory. Ably REST fanout is dispatched by
	// Transport.Publish in its own goroutine and the 10-ply evaluation is queued
	// on the evaluator pool by Game.applyMove, so no external I/O is awaited.
	if err := requireRoomCredential(mgr, req.RoomID, req.ClientID, req.SessionToken); err != nil {
		roomError(w, err)
		return
	}
	err := mgr.Rooms().MoveDropWithPly(req.RoomID, req.ClientID, req.SessionToken, req.From, req.To, req.Promo, req.Drop, req.Ply)
	if err != nil {
		if errors.Is(err, ErrStalePly) || errors.Is(err, ErrFuturePly) {
			// Idempotency rejection (MINIPRO-5): attach the current
			// snapshot so the client can resync its ply counter
			// instead of guessing.
			st, _ := mgr.Rooms().Snapshot(req.RoomID, req.ClientID)
			resp := RoomResponse{Error: err.Error()}
			if st != nil {
				resp.State = st
				resp.MoveCount = st.MoveCount
			}
			writeJSON(w, http.StatusBadRequest, resp)
			return
		}
		roomError(w, err)
		return
	}
	st, _ := mgr.Rooms().Snapshot(req.RoomID, req.ClientID)
	moveCount := 0
	if st != nil {
		moveCount = st.MoveCount
	}
	writeJSON(w, http.StatusOK, RoomResponse{OK: true, MoveCount: moveCount, State: st})
}

func handleRoomAction(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req RoomRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, RoomResponse{Error: "invalid JSON"})
		return
	}
	if err := requireRoomCredential(mgr, req.RoomID, req.ClientID, req.SessionToken); err != nil {
		roomError(w, err)
		return
	}
	if err := mgr.Rooms().ActionWithSession(req.RoomID, req.ClientID, req.SessionToken, req.Action); err != nil {
		roomError(w, err)
		return
	}
	st, _ := mgr.Rooms().Snapshot(req.RoomID, req.ClientID)
	writeJSON(w, http.StatusOK, RoomResponse{OK: true, State: st})
}

func handleRoomPing(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req RoomRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, RoomResponse{Error: "invalid JSON"})
		return
	}
	if err := requireRoomCredential(mgr, req.RoomID, req.ClientID, req.SessionToken); err != nil {
		roomError(w, err)
		return
	}
	mgr.Rooms().Ping(req.RoomID, req.ClientID)
	writeJSON(w, http.StatusOK, RoomResponse{OK: true})
}

func handleRoomState(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	roomID := strings.TrimSpace(r.URL.Query().Get("roomId"))
	credential := strings.TrimSpace(r.URL.Query().Get("clientId"))
	room, ok := mgr.Rooms().Get(roomID)
	if !ok {
		roomError(w, errors.New("room not found"))
		return
	}
	room.mu.Lock()
	public := room.IsPublic
	room.mu.Unlock()
	if !public {
		if err := requireRoomCredential(mgr, roomID, credential, r.URL.Query().Get("sessionToken")); err != nil {
			writeJSON(w, http.StatusForbidden, RoomResponse{Error: "Özel oda: giriş yapılmalı"})
			return
		}
	}
	viewerID := canonicalRoomViewer(room, credential)
	st, err := mgr.Rooms().Snapshot(roomID, viewerID)
	if err != nil {
		roomError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, RoomResponse{OK: true, State: st})
}

func handleRoomReclaim(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req RoomRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, RoomResponse{Error: "invalid JSON"})
		return
	}
	seat, err := mgr.Rooms().Reclaim(req.RoomID, req.ClientID)
	if err != nil {
		roomError(w, err)
		return
	}
	st, _ := mgr.Rooms().Snapshot(req.RoomID, seat.ID)
	writeJSON(w, http.StatusOK, RoomResponse{
		OK: true, RoomID: req.RoomID, ClientID: seat.ID, SeatToken: seat.Token, State: st,
	})
}

func handleRoomSignal(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req RoomRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, RoomResponse{Error: "invalid JSON"})
		return
	}
	if err := requireRoomCredential(mgr, req.RoomID, req.ClientID, req.SessionToken); err != nil {
		roomError(w, err)
		return
	}
	if err := mgr.Rooms().Signal(req.RoomID, req.ClientID, req.Type, req.Data); err != nil {
		roomError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, RoomResponse{OK: true})
}

func handleRoomLeave(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	roomID := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/rooms/"), "/leave")
	var req RoomRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, RoomResponse{Error: "invalid JSON"})
		return
	}
	credential := req.ClientID
	if credential == "" {
		credential = r.URL.Query().Get("seatToken")
	}
	if err := requireRoomCredential(mgr, roomID, credential, ""); err != nil {
		roomError(w, err)
		return
	}
	if err := mgr.Rooms().Leave(roomID, credential); err != nil {
		writeJSON(w, http.StatusOK, RoomResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, RoomResponse{OK: true})
}

// handleRoomStream is the direct, low-latency Server-Sent Events endpoint used
// by browsers in parallel with Ably. It forwards every hub event (state,
// rematch, reaction, chat) immediately and adds cheap clock ticks so clients
// never have to poll for an opponent move.
func handleRoomStream(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	roomID := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/rooms/"), "/stream")
	room, ok := mgr.Rooms().Get(roomID)
	if !ok {
		http.Error(w, "room not found", http.StatusNotFound)
		return
	}
	clientID := r.URL.Query().Get("clientId")
	spectatorID := r.URL.Query().Get("spectatorId")
	if !requireSSEViewer(w, r, mgr, roomID, clientID, spectatorID) {
		return
	}
	projectionID := canonicalRoomViewer(room, clientID)
	flusher, ok := ssePrepare(w)
	if !ok {
		return
	}

	if spectatorID != "" {
		defer mgr.Rooms().UnregisterSpectator(roomID, spectatorID)
	}
	// Atomic subscribe+replay (MINIPRO-5): no event is delivered both
	// in the replay slice and on the live channel.
	events, replay, cancel := mgr.Transport().SubscribeWithReplay(roomID, lastEventID(r))
	defer cancel()

	send := func(name string, payload any) bool {
		raw := filteredSSEData(name, payload, projectionID, spectatorID != "")
		parts := []string{}
		if ev, ok := payload.(realtime.Event); ok && ev.Seq > 0 {
			parts = append(parts, fmt.Sprintf("id: %d\n", ev.Seq))
		}
		parts = append(parts, fmt.Sprintf("event: %s\ndata: %s\n\n", name, raw))
		return sseWrite(w, flusher, parts...) == nil
	}
	for _, replayed := range replay {
		if !send(replayed.Type, replayed) {
			return
		}
	}
	snap, _ := mgr.Rooms().Snapshot(roomID, projectionID)
	if !send("hello", snap) {
		return
	}

	ticker := time.NewTicker(RoomStreamTick)
	defer ticker.Stop()
	shutdownDone := mgr.streamContext().Done()
	for {
		select {
		case ev, open := <-events:
			if !open {
				return
			}
			if !send(ev.Type, ev) {
				return
			}
		case <-ticker.C:
			mgr.Rooms().TouchSpectator(roomID, spectatorID)
			if !send("tick", map[string]any{"serverNow": time.Now().UnixMilli(), "roomId": room.ID}) {
				return
			}
		case <-shutdownDone:
			return
		case <-r.Context().Done():
			return
		}
	}
}

// handleRoomEvents streams realtime events to the browser using SSE. It works
// with the built-in transport and doubles as the fallback stream in Ably mode.
func handleRoomEvents(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	roomID := r.URL.Query().Get("roomId")
	clientID := r.URL.Query().Get("clientId")
	spectatorID := r.URL.Query().Get("spectatorId")
	room, ok := mgr.Rooms().Get(roomID)
	if !ok {
		http.Error(w, "room not found", http.StatusNotFound)
		return
	}
	if !requireSSEViewer(w, r, mgr, roomID, clientID, spectatorID) {
		return
	}
	projectionID := canonicalRoomViewer(room, clientID)
	flusher, ok := ssePrepare(w)
	if !ok {
		return
	}

	// Atomic subscribe+replay (MINIPRO-5), as in handleRoomStream.
	events, replay, cancel := mgr.Transport().SubscribeWithReplay(roomID, lastEventID(r))
	defer cancel()

	send := func(name string, payload any) bool {
		raw := filteredSSEData(name, payload, projectionID, spectatorID != "")
		parts := []string{}
		if ev, ok := payload.(realtime.Event); ok && ev.Seq > 0 {
			parts = append(parts, fmt.Sprintf("id: %d\n", ev.Seq))
		}
		parts = append(parts, fmt.Sprintf("event: %s\ndata: %s\n\n", name, raw))
		return sseWrite(w, flusher, parts...) == nil
	}

	if spectatorID != "" {
		defer mgr.Rooms().UnregisterSpectator(roomID, spectatorID)
	}
	for _, replayed := range replay {
		if !send(replayed.Type, replayed) {
			return
		}
	}
	snap, _ := mgr.Rooms().Snapshot(roomID, projectionID)
	if !send("hello", snap) {
		return
	}
	keepalive := time.NewTicker(RoomKeepaliveTick)
	defer keepalive.Stop()
	shutdownDone := mgr.streamContext().Done()
	for {
		select {
		case ev, open := <-events:
			if !open {
				return
			}
			if !send(ev.Type, ev) {
				return
			}
		case <-keepalive.C:
			mgr.Rooms().TouchSpectator(roomID, spectatorID)
			if err := sseWrite(w, flusher, ": keepalive\n\n"); err != nil {
				return
			}
		case <-shutdownDone:
			return
		case <-r.Context().Done():
			return
		}
	}
}

func handleRoomPremove(w http.ResponseWriter, r *http.Request, mgr *Manager, cancel bool) {
	var req RoomRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, RoomResponse{Error: "invalid JSON"})
		return
	}
	var err error
	if cancel {
		err = mgr.Rooms().CancelPremove(req.RoomID, req.ClientID, req.SessionToken)
	} else {
		err = mgr.Rooms().QueuePremoveDrop(req.RoomID, req.ClientID, req.SessionToken, req.From, req.To, req.Promo, req.Drop)
	}
	if err != nil {
		roomError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, RoomResponse{OK: true})
}

func handleRoomTakeback(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req RoomRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, RoomResponse{Error: "invalid JSON"})
		return
	}
	applied, err := mgr.Rooms().RequestTakeback(req.RoomID, req.ClientID, req.SessionToken)
	if err != nil {
		roomError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, RoomResponse{OK: true, Applied: applied})
}
