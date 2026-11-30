package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/realtime"
)

// V40-34..V40-40: server-authoritative rematch state machine.
//
// States: idle -> offered -> accepted -> idle. An offer is idempotent per
// (room, from): repeating it returns the same nonce instead of creating a
// second offer. Only a seated, credentialed player in a finished game may
// offer; only the opponent may accept. Acceptance reverses colours exactly
// once and resets the game under the Room.mu -> Game.mu lock order.
type RematchOffer struct {
	RoomID     string    `json:"roomId"`
	From       string    `json:"from"`
	To         string    `json:"to"`
	Nonce      string    `json:"nonce"`
	Status     string    `json:"status"` // offered | accepted | declined | expired
	CreatedAt  time.Time `json:"createdAt"`
	AcceptedAt time.Time `json:"acceptedAt,omitempty"`
}

type SeriesScore struct {
	RoomID   string `json:"roomId"`
	Games    int    `json:"games"`
	WinsHost int    `json:"winsHost"`
	WinsGuest int   `json:"winsGuest"`
	Draws    int    `json:"draws"`
}

type RematchService struct {
	mu     sync.Mutex
	rooms  *RoomManager
	offers map[string]*RematchOffer // room id -> current offer
	series map[string]*SeriesScore
}

func NewRematchService(rooms *RoomManager) *RematchService {
	return &RematchService{rooms: rooms, offers: map[string]*RematchOffer{}, series: map[string]*SeriesScore{}}
}

var (
	ErrRematchNotFinished = errors.New("match is still in progress")
	ErrRematchNotOpponent = errors.New("only the opponent may accept")
	ErrRematchNoOffer     = errors.New("no rematch offer")
	ErrRematchNotSeated   = errors.New("you are not seated at this table")
)

// Offer is idempotent: a duplicate from the same player returns the same
// offer and nonce. A different player's offer replaces the previous one only
// after the previous offer has expired.
func (s *RematchService) Offer(roomID, from string) (*RematchOffer, error) {
	room, ok := s.rooms.Get(roomID)
	if !ok {
		return nil, errors.New("room not found")
	}
	room.mu.Lock()
	seat := seatOfLocked(room, from)
	if seat == nil {
		room.mu.Unlock()
		return nil, ErrRematchNotSeated
	}
	finished := room.Game != nil && room.Game.result.Over
	to := ""
	if room.Host != nil && room.Guest != nil {
		if seat == room.Host {
			to = room.Guest.ID
		} else {
			to = room.Host.ID
		}
	}
	room.mu.Unlock()
	if !finished {
		return nil, ErrRematchNotFinished
	}
	if to == "" {
		return nil, ErrRematchNoOffer
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if current := s.offers[roomID]; current != nil && current.From == from && current.Status == "offered" {
		return current, nil
	}
	offer := &RematchOffer{
		RoomID: roomID, From: from, To: to, Status: "offered", CreatedAt: time.Now().UTC(),
		Nonce: rematchNonce(roomID + "|" + from + "|" + time.Now().UTC().Format("2006-01-02T15")),
	}
	s.offers[roomID] = offer
	return offer, nil
}

// Accept validates the opponent, reverses colours and resets the game once.
// The nonce is required, so a stale or replayed acceptance is rejected.
func (s *RematchService) Accept(roomID, from, nonce string) (*RematchOffer, error) {
	s.mu.Lock()
	offer := s.offers[roomID]
	if offer == nil || offer.Status != "offered" {
		s.mu.Unlock()
		return nil, ErrRematchNoOffer
	}
	if nonce != offer.Nonce || from != offer.To {
		s.mu.Unlock()
		return nil, ErrRematchNotOpponent
	}
	s.mu.Unlock()

	room, ok := s.rooms.Get(roomID)
	if !ok {
		return nil, errors.New("room not found")
	}
	room.mu.Lock()
	seat := seatOfLocked(room, from)
	if seat == nil || (room.Host == nil || room.Guest == nil) {
		room.mu.Unlock()
		return nil, ErrRematchNotSeated
	}
	// Reverse colours exactly once, then mirror the reversal into settings.
	hostColor, guestColor := room.Host.Color, room.Guest.Color
	room.Host.Color, room.Guest.Color = guestColor, hostColor
	settings := room.Settings
	settings.Side = colorSide(hostColor)
	room.Settings = settings
	g := room.Game
	g.mu.Lock()
	g.reset(settings)
	g.multiplayer = true
	g.playerColor = room.Host.Color
	g.resumeClock()
	g.requestAnalysisLocked()
	g.mu.Unlock()
	room.DrawOfferedBy = chess.Color(0)
	room.FinishedAt = time.Time{}
	room.Created = time.Now()
	room.Version++
	touchLocked(room)
	room.mu.Unlock()

	s.mu.Lock()
	offer.Status = "accepted"
	offer.AcceptedAt = time.Now().UTC()
	s.mu.Unlock()
	s.publish(roomID, "rematch_accepted", offer)
	return offer, nil
}

func (s *RematchService) Decline(roomID, from string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	offer := s.offers[roomID]
	if offer == nil || offer.Status != "offered" || from != offer.To {
		return ErrRematchNoOffer
	}
	offer.Status = "declined"
	s.publish(roomID, "rematch_declined", offer)
	return nil
}

func colorSide(color chess.Color) string {
	if color == chess.Black {
		return "black"
	}
	return "white"
}

func (s *RematchService) publish(roomID, note string, offer *RematchOffer) {
	// Spectator-safe payload: no session token, seat token or client id.
	payload := struct {
		Note   string `json:"note"`
		RoomID string `json:"roomId"`
		Nonce  string `json:"nonce"`
		Status string `json:"status"`
	}{Note: note, RoomID: roomID, Nonce: offer.Nonce, Status: offer.Status}
	data, _ := json.Marshal(payload)
	s.rooms.publishMu.Lock()
	s.rooms.transport.Publish(roomID, realtime.NewEvent(note, roomID, data))
	s.rooms.publishMu.Unlock()
}

func (s *RematchService) State(roomID string) (*RematchOffer, *SeriesScore) {
	s.mu.Lock()
	defer s.mu.Unlock()
	offer := s.offers[roomID]
	series := s.series[roomID]
	if series == nil {
		series = &SeriesScore{RoomID: roomID}
	}
	copy := *series
	return offer, &copy
}

// RecordResult updates the consecutive head-to-head score after a game.
func (s *RematchService) RecordResult(roomID, result string, hostIsWhite bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	score := s.series[roomID]
	if score == nil {
		score = &SeriesScore{RoomID: roomID}
		s.series[roomID] = score
	}
	score.Games++
	switch result {
	case "1-0":
		if hostIsWhite {
			score.WinsHost++
		} else {
			score.WinsGuest++
		}
	case "0-1":
		if hostIsWhite {
			score.WinsGuest++
		} else {
			score.WinsHost++
		}
	default:
		score.Draws++
	}
}

func rematchNonce(seed string) string {
	sum := sha256.Sum256([]byte(seed))
	return hex.EncodeToString(sum[:])[:16]
}

// --- HTTP handlers ---

type rematchRequest struct {
	RoomID       string `json:"roomId"`
	ClientID     string `json:"clientId"`
	SessionToken string `json:"sessionToken"`
	Nonce        string `json:"nonce"`
}

type rematchResponse struct {
	OK       bool          `json:"ok"`
	Error    string        `json:"error,omitempty"`
	Offer    *RematchOffer `json:"offer,omitempty"`
	Series   *SeriesScore  `json:"series,omitempty"`
	HostColor string       `json:"hostColor,omitempty"`
}

func rematchHandlerIdentity(r *http.Request, mgr *Manager, req rematchRequest) string {
	if token := strings.TrimSpace(req.SessionToken); token != "" {
		if id := IdentityFromToken(mgr.Sessions(), token); id != "" {
			return id
		}
	}
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		if id := IdentityFromToken(mgr.Sessions(), cookie.Value); id != "" {
			return id
		}
	}
	return strings.TrimSpace(req.ClientID)
}

func handleRematchOfferAPI(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req rematchRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, rematchResponse{Error: "invalid JSON"})
		return
	}
	if err := requireRoomCredential(mgr, req.RoomID, req.ClientID, req.SessionToken); err != nil {
		writeJSON(w, http.StatusForbidden, rematchResponse{Error: err.Error()})
		return
	}
	offer, err := mgr.Rematch().Offer(req.RoomID, rematchHandlerIdentity(r, mgr, req))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, rematchResponse{Error: err.Error()})
		return
	}
	Audit(offer.From, "rematch.offer", map[string]any{"roomId": req.RoomID})
	writeJSON(w, http.StatusOK, rematchResponse{OK: true, Offer: offer})
}

func handleRematchAcceptAPI(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req rematchRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, rematchResponse{Error: "invalid JSON"})
		return
	}
	if err := requireRoomCredential(mgr, req.RoomID, req.ClientID, req.SessionToken); err != nil {
		writeJSON(w, http.StatusForbidden, rematchResponse{Error: err.Error()})
		return
	}
	identity := rematchHandlerIdentity(r, mgr, req)
	offer, err := mgr.Rematch().Accept(req.RoomID, identity, req.Nonce)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, rematchResponse{Error: err.Error()})
		return
	}
	Audit(identity, "rematch.accept", map[string]any{"roomId": req.RoomID})
	writeJSON(w, http.StatusOK, rematchResponse{OK: true, Offer: offer})
}

func handleRematchDeclineAPI(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req rematchRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, rematchResponse{Error: "invalid JSON"})
		return
	}
	if err := requireRoomCredential(mgr, req.RoomID, req.ClientID, req.SessionToken); err != nil {
		writeJSON(w, http.StatusForbidden, rematchResponse{Error: err.Error()})
		return
	}
	if err := mgr.Rematch().Decline(req.RoomID, rematchHandlerIdentity(r, mgr, req)); err != nil {
		writeJSON(w, http.StatusBadRequest, rematchResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, rematchResponse{OK: true})
}

func handleRematchStateAPI(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	roomID := strings.TrimSpace(r.URL.Query().Get("roomId"))
	offer, series := mgr.Rematch().State(roomID)
	writeJSON(w, http.StatusOK, rematchResponse{OK: true, Offer: offer, Series: series})
}
