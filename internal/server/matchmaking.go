package server

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/matchmaking"
	"go-satranc/internal/rating"
)

const (
	matchmakingQueueTTL    = 15 * time.Minute
	matchmakingDeliveryTTL = 2 * time.Minute
)

type matchDelivery struct {
	details    MatchDetails
	opponentID string
	expiresAt  time.Time
}

// MatchmakingService bridges the queue with HTTP callers. Pairing and delivery
// transitions share mu so leave-after-pair cannot race a stale delivery back
// into existence. Deliveries are idempotent until they expire or are cancelled.
type MatchmakingService struct {
	queue     *matchmaking.Queue
	mu        sync.Mutex
	delivered map[string]matchDelivery
	now       func() time.Time
}

func NewMatchmakingService() *MatchmakingService {
	return &MatchmakingService{queue: matchmaking.NewQueue(), delivered: make(map[string]matchDelivery), now: time.Now}
}

func (s *MatchmakingService) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func matchmakingVariant(v string) string {
	v = chess.NormalizeVariant(strings.TrimSpace(v))
	if v == "" {
		return string(chess.VariantStandard)
	}
	return v
}

func matchmakingControl(c string) string {
	c = strings.TrimSpace(c)
	if c == "" {
		return "3+0"
	}
	return c
}

// invalidMatchToken rejects a supplied but unusable credential; it never
// silently falls back to a client-controlled identity.
func invalidMatchToken(mgr *Manager, r *http.Request, req MatchmakingRequest) bool {
	token := requestToken(r, req.Token)
	return token != "" && IdentityFromToken(mgr.Sessions(), token) == ""
}

func (s *MatchmakingService) identity(mgr *Manager, r *http.Request, req MatchmakingRequest) (string, rating.Rating) {
	token := requestToken(r, req.Token)
	if token != "" {
		if mgr.Sessions() == nil {
			return "", rating.New()
		}
		sess, ok := mgr.Sessions().Validate(token)
		if !ok {
			return "", rating.New()
		}
		if sess.UserID != "" {
			rt := rating.New()
			if mgr.Ratings() != nil {
				rt = mgr.Ratings().Get(sess.UserID, matchmakingVariant(req.Variant))
			}
			return sess.UserID, rt
		}
		return sess.GuestID, rating.New()
	}
	if mgr.Sessions() != nil {
		// Public client IDs are display hints, not credentials.
		return "", rating.New()
	}
	// Trusted in-process managers without a session service retain the legacy
	// guest API. The production HTTP server always installs SessionManager.
	id := strings.TrimSpace(req.ClientID)
	if id == "" {
		return "", rating.New()
	}
	return id, rating.New()
}

func (s *MatchmakingService) join(mgr *Manager, r *http.Request, req MatchmakingRequest) (bool, error) {
	id, rt := s.identity(mgr, r, req)
	if id == "" {
		return false, errInvalidAccount
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if delivery, found := s.delivered[id]; found {
		if s.clock().Before(delivery.expiresAt) {
			return false, errors.New("match already found")
		}
		// Expired delivery: drop both sides so the player can search again
		// instead of being rejected until some poll happens to clean up.
		delete(s.delivered, id)
		delete(s.delivered, delivery.opponentID)
	}
	added := s.queue.AddIfAbsent(matchmaking.Player{
		ID: id, ClientID: strings.TrimSpace(req.ClientID), Variant: matchmakingVariant(req.Variant),
		TimeControl: matchmakingControl(req.TimeControl), Rating: rt.Rating, Deviation: rt.Deviation,
		EnqueuedAt: s.clock(),
	})
	if !added {
		return false, errors.New("already queued")
	}
	return true, nil
}

func (s *MatchmakingService) leave(mgr *Manager, r *http.Request, req MatchmakingRequest) bool {
	id, _ := s.identity(mgr, r, req)
	if id == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if delivery, found := s.delivered[id]; found {
		delete(s.delivered, id)
		delete(s.delivered, delivery.opponentID)
	}
	return s.queue.Remove(id)
}

func (s *MatchmakingService) poll(id string) *MatchDetails {
	if id == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock()
	if delivery, ok := s.delivered[id]; ok {
		if now.Before(delivery.expiresAt) {
			details := delivery.details
			return &details
		}
		delete(s.delivered, id)
		delete(s.delivered, delivery.opponentID)
	}
	s.queue.SweepExpired(now, matchmakingQueueTTL)
	// Only pairings involving the caller may be consumed: a global Find
	// here let any poller drain two strangers into a delivered limbo
	// (MINIPRO-6).
	match, ok := s.queue.FindFor(now, id)
	if !ok {
		return nil
	}
	first := MatchDetails{
		PlayerID: match.A.ID, OpponentID: match.B.ID, Variant: match.A.Variant,
		TimeControl: match.A.TimeControl, RatingGap: match.RatingGap,
		WaitSeconds: match.WaitA.Seconds(),
	}
	second := MatchDetails{
		PlayerID: match.B.ID, OpponentID: match.A.ID, Variant: match.B.Variant,
		TimeControl: match.B.TimeControl, RatingGap: match.RatingGap,
		WaitSeconds: match.WaitB.Seconds(),
	}
	expires := now.Add(matchmakingDeliveryTTL)
	s.delivered[first.PlayerID] = matchDelivery{details: first, opponentID: second.PlayerID, expiresAt: expires}
	s.delivered[second.PlayerID] = matchDelivery{details: second, opponentID: first.PlayerID, expiresAt: expires}
	if first.PlayerID == id {
		return &first
	}
	if second.PlayerID == id {
		return &second
	}
	return nil
}

// Sweep expires abandoned queue entries and undelivered matches.
func (s *MatchmakingService) Sweep(now time.Time) {
	s.mu.Lock()
	for id, delivery := range s.delivered {
		if !now.Before(delivery.expiresAt) {
			delete(s.delivered, id)
			delete(s.delivered, delivery.opponentID)
		}
	}
	s.queue.SweepExpired(now, matchmakingQueueTTL)
	s.mu.Unlock()
}

func handleMatchmakingJoin(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	if requestCanceled(w, r) {
		return
	}
	var req MatchmakingRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, MatchmakingResponse{Error: "invalid JSON"})
		return
	}
	if invalidMatchToken(mgr, r, req) {
		writeJSON(w, http.StatusUnauthorized, MatchmakingResponse{Error: "invalid credential"})
		return
	}
	if requestToken(r, req.Token) == "" && mgr.Sessions() != nil {
		if strings.TrimSpace(req.ClientID) == "" {
			writeJSON(w, http.StatusBadRequest, MatchmakingResponse{Error: "player identity required"})
			return
		}
		guestID, err := newSessionToken()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, MatchmakingResponse{Error: "could not issue guest identity"})
			return
		}
		sess, err := mgr.Sessions().Issue("", "guest-"+guestID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, MatchmakingResponse{Error: "could not issue guest identity"})
			return
		}
		setSessionCookie(w, r, sess.Token)
		req.Token = sess.Token
	}
	queued, err := mgr.Matchmaking().join(mgr, r, req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, MatchmakingResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, MatchmakingResponse{OK: true, Queued: queued})
}

func handleMatchmakingLeave(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	if requestCanceled(w, r) {
		return
	}
	var req MatchmakingRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, MatchmakingResponse{Error: "invalid JSON"})
		return
	}
	if invalidMatchToken(mgr, r, req) {
		writeJSON(w, http.StatusUnauthorized, MatchmakingResponse{Error: "invalid credential"})
		return
	}
	id, _ := mgr.Matchmaking().identity(mgr, r, req)
	if id == "" {
		writeJSON(w, http.StatusUnauthorized, MatchmakingResponse{Error: "player credential required"})
		return
	}
	mgr.Matchmaking().leave(mgr, r, req)
	writeJSON(w, http.StatusOK, MatchmakingResponse{OK: true})
}

func handleMatchmakingPoll(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	if requestCanceled(w, r) {
		return
	}
	var req MatchmakingRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, MatchmakingResponse{Error: "invalid JSON"})
		return
	}
	if invalidMatchToken(mgr, r, req) {
		writeJSON(w, http.StatusUnauthorized, MatchmakingResponse{Error: "invalid credential"})
		return
	}
	id, _ := mgr.Matchmaking().identity(mgr, r, req)
	if id == "" {
		writeJSON(w, http.StatusUnauthorized, MatchmakingResponse{Error: "player credential required"})
		return
	}
	writeJSON(w, http.StatusOK, MatchmakingResponse{OK: true, Match: mgr.Matchmaking().poll(id)})
}
