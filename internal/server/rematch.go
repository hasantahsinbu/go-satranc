package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/realtime"
)

// RematchOffer is one offer in the server-authoritative rematch state machine. Offers contain only public seat
// IDs; credentials are canonicalized at the boundary and never persisted in an
// offer or emitted in a state response.
type RematchOffer struct {
	RoomID     string    `json:"roomId"`
	From       string    `json:"from"`
	To         string    `json:"to"`
	Nonce      string    `json:"nonce"`
	Status     string    `json:"status"` // offered | accepting | accepted | declined | expired
	CreatedAt  time.Time `json:"createdAt"`
	AcceptedAt time.Time `json:"acceptedAt,omitempty"`
}

type SeriesScore struct {
	RoomID    string `json:"roomId"`
	Games     int    `json:"games"`
	WinsHost  int    `json:"winsHost"`
	WinsGuest int    `json:"winsGuest"`
	Draws     int    `json:"draws"`
}

const rematchOfferTTL = time.Minute

type RematchService struct {
	mu     sync.Mutex
	rooms  *RoomManager
	offers map[string]*RematchOffer
	series map[string]*SeriesScore
	now    func() time.Time
}

func NewRematchService(rooms *RoomManager) *RematchService {
	return &RematchService{rooms: rooms, offers: map[string]*RematchOffer{}, series: map[string]*SeriesScore{}, now: time.Now}
}

var (
	ErrRematchNotFinished = errors.New("match is still in progress")
	ErrRematchNotOpponent = errors.New("only the opponent may accept")
	ErrRematchNoOffer     = errors.New("no rematch offer")
	ErrRematchNotSeated   = errors.New("you are not seated at this table")
)

func (s *RematchService) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func cloneRematchOffer(offer *RematchOffer) *RematchOffer {
	if offer == nil {
		return nil
	}
	copy := *offer
	return &copy
}

// canonicalRematchSeat accepts either a public seat ID or its secret token and
// returns the public identity. It never treats an unknown credential as seated.
func canonicalRematchSeat(room *Room, credential string) (string, error) {
	if room == nil {
		return "", ErrRematchNotSeated
	}
	room.mu.Lock()
	defer room.mu.Unlock()
	seat := seatByTokenLocked(room, strings.TrimSpace(credential))
	if seat == nil {
		seat = seatOfLocked(room, strings.TrimSpace(credential))
	}
	if seat == nil || room.Host == nil || room.Guest == nil {
		return "", ErrRematchNotSeated
	}
	return seat.ID, nil
}

func rematchGameFinished(room *Room) bool {
	room.mu.Lock()
	defer room.mu.Unlock()
	if room.Game == nil {
		return false
	}
	room.Game.mu.Lock()
	defer room.Game.mu.Unlock()
	return room.Game.result.Over
}

// Offer is idempotent per player. A pending opponent offer must be answered or
// expire before it can be replaced.
func (s *RematchService) Offer(roomID, from string) (*RematchOffer, error) {
	room, ok := s.rooms.Get(roomID)
	if !ok {
		return nil, errors.New("room not found")
	}
	from, err := canonicalRematchSeat(room, from)
	if err != nil {
		return nil, err
	}
	if !rematchGameFinished(room) {
		return nil, ErrRematchNotFinished
	}
	room.mu.Lock()
	to := ""
	if room.Host != nil && room.Guest != nil {
		if from == room.Host.ID {
			to = room.Guest.ID
		} else if from == room.Guest.ID {
			to = room.Host.ID
		}
	}
	room.mu.Unlock()
	if to == "" {
		return nil, ErrRematchNoOffer
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock().UTC()
	if current := s.offers[roomID]; current != nil && current.Status == "offered" {
		if now.Sub(current.CreatedAt) >= rematchOfferTTL {
			current.Status = "expired"
		} else if current.From == from {
			return cloneRematchOffer(current), nil
		} else {
			return nil, ErrRematchNoOffer
		}
	}
	offer := &RematchOffer{
		RoomID: roomID, From: from, To: to, Status: "offered", CreatedAt: now,
		Nonce: realtime.Secret(),
	}
	s.offers[roomID] = offer
	return cloneRematchOffer(offer), nil
}

// Accept reserves the offer before releasing s.mu, then resets the room once.
// Concurrent callers therefore cannot pass nonce validation together.
func (s *RematchService) Accept(roomID, from, nonce string) (*RematchOffer, error) {
	room, ok := s.rooms.Get(roomID)
	if !ok {
		return nil, errors.New("room not found")
	}
	from, err := canonicalRematchSeat(room, from)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	offer := s.offers[roomID]
	if offer == nil || offer.Status != "offered" {
		s.mu.Unlock()
		return nil, ErrRematchNoOffer
	}
	if s.clock().Sub(offer.CreatedAt) >= rematchOfferTTL {
		offer.Status = "expired"
		s.mu.Unlock()
		return nil, ErrRematchNoOffer
	}
	if nonce == "" || nonce != offer.Nonce || from != offer.To {
		s.mu.Unlock()
		return nil, ErrRematchNotOpponent
	}
	offer.Status = "accepting"
	s.mu.Unlock()

	rollback := func(err error) (*RematchOffer, error) {
		s.mu.Lock()
		if offer.Status == "accepting" {
			offer.Status = "offered"
		}
		s.mu.Unlock()
		return nil, err
	}
	room.mu.Lock()
	if room.Host == nil || room.Guest == nil || seatOfLocked(room, from) == nil || room.Game == nil {
		room.mu.Unlock()
		return rollback(ErrRematchNotSeated)
	}
	g := room.Game
	g.mu.Lock()
	finished := g.result.Over
	g.mu.Unlock()
	if !finished {
		room.mu.Unlock()
		return rollback(ErrRematchNotFinished)
	}
	hostColor, guestColor := room.Host.Color, room.Guest.Color
	room.Host.Color, room.Guest.Color = guestColor, hostColor
	syncRoomGamePlayersLocked(room)
	settings := room.Settings
	settings.Side = colorSide(hostColor)
	if settings.Variant == "" {
		settings.Variant = g.pos.Variant
	}
	room.Settings = settings
	g.mu.Lock()
	g.reset(settings)
	g.multiplayer = true
	g.playerColor = room.Host.Color
	g.resumeClock()
	g.requestAnalysisLocked()
	g.persistTransitionLocked()
	g.mu.Unlock()
	room.DrawOfferedBy = chess.Color(0)
	room.Premove = [2][]pendingPremove{}
	room.TakebackAsked = [2]bool{}
	room.FinishedAt = time.Time{}
	room.Started = true
	room.Created = time.Now()
	room.Version++
	touchLocked(room)
	room.mu.Unlock()

	s.mu.Lock()
	offer.Status = "accepted"
	offer.AcceptedAt = s.clock().UTC()
	s.mu.Unlock()
	s.publish(roomID, "rematch_accepted", offer)
	return cloneRematchOffer(offer), nil
}

func (s *RematchService) Decline(roomID, from string) error {
	room, ok := s.rooms.Get(roomID)
	if !ok {
		return errors.New("room not found")
	}
	from, err := canonicalRematchSeat(room, from)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	offer := s.offers[roomID]
	if offer == nil || offer.Status != "offered" || from != offer.To {
		return ErrRematchNoOffer
	}
	if s.clock().Sub(offer.CreatedAt) >= rematchOfferTTL {
		offer.Status = "expired"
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
	if s.rooms.transport == nil {
		return
	}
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
	if offer != nil && offer.Status == "offered" && s.clock().Sub(offer.CreatedAt) >= rematchOfferTTL {
		offer.Status = "expired"
	}
	series := s.series[roomID]
	if series == nil {
		series = &SeriesScore{RoomID: roomID}
	}
	copy := *series
	return cloneRematchOffer(offer), &copy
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

// --- HTTP handlers ---

type rematchRequest struct {
	RoomID       string `json:"roomId"`
	ClientID     string `json:"clientId"`
	SessionToken string `json:"sessionToken"`
	Nonce        string `json:"nonce"`
}

type rematchResponse struct {
	OK        bool          `json:"ok"`
	Error     string        `json:"error,omitempty"`
	Offer     *RematchOffer `json:"offer,omitempty"`
	Series    *SeriesScore  `json:"series,omitempty"`
	HostColor string        `json:"hostColor,omitempty"`
	CanAccept bool          `json:"canAccept,omitempty"`
}

func rematchHandlerIdentity(r *http.Request, mgr *Manager, req rematchRequest) string {
	if credential := strings.TrimSpace(req.ClientID); credential != "" {
		return credential
	}
	return IdentityFromToken(mgr.Sessions(), requestToken(r, req.SessionToken))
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
	req := rematchRequest{
		RoomID:       strings.TrimSpace(r.URL.Query().Get("roomId")),
		ClientID:     strings.TrimSpace(r.URL.Query().Get("clientId")),
		SessionToken: strings.TrimSpace(r.URL.Query().Get("sessionToken")),
	}
	if err := requireRoomCredential(mgr, req.RoomID, req.ClientID, req.SessionToken); err != nil {
		writeJSON(w, http.StatusForbidden, rematchResponse{Error: "seat credential required"})
		return
	}
	offer, series := mgr.Rematch().State(req.RoomID)
	canAccept := false
	if offer != nil && offer.Status == "offered" {
		identity := rematchHandlerIdentity(r, mgr, req)
		if room, ok := mgr.Rooms().Get(req.RoomID); ok {
			if canonical, err := canonicalRematchSeat(room, identity); err == nil {
				canAccept = canonical == offer.To
			}
		}
	}
	writeJSON(w, http.StatusOK, rematchResponse{OK: true, Offer: offer, Series: series, CanAccept: canAccept})
}
