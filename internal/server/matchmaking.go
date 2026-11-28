package server

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/matchmaking"
)

// MatchmakingService bridges the queue with HTTP callers. A found pairing is
// held for both players so either poll receives the same opponent.
type MatchmakingService struct {
	queue     *matchmaking.Queue
	mu        sync.Mutex
	delivered map[string]MatchDetails
}

func NewMatchmakingService() *MatchmakingService {
	return &MatchmakingService{queue: matchmaking.NewQueue(), delivered: make(map[string]MatchDetails)}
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

// invalidMatchToken reports a supplied but unusable credential: it must never
// silently fall back to a client-controlled id.
func invalidMatchToken(mgr *Manager, req MatchmakingRequest) bool {
	return req.Token != "" && IdentityFromToken(mgr.Sessions(), req.Token) == ""
}

func (s *MatchmakingService) identity(mgr *Manager, req MatchmakingRequest) (string, float64) {
	if req.Token != "" {
		if mgr.Sessions() == nil {
			return "", 1500
		}
		if sess, ok := mgr.Sessions().Validate(req.Token); ok && sess.UserID != "" {
			return sess.UserID, mgr.Ratings().Get(sess.UserID, matchmakingVariant(req.Variant)).Rating
		}
		return "", 1500
	}
	id := strings.TrimSpace(req.ClientID)
	if id == "" {
		return "", 1500
	}
	return id, 1500
}

func (s *MatchmakingService) join(mgr *Manager, req MatchmakingRequest) (bool, error) {
	id, rating := s.identity(mgr, req)
	if id == "" {
		return false, errInvalidAccount
	}
	if s.queue.Has(id) {
		return false, errors.New("already queued")
	}
	s.queue.Add(matchmaking.Player{
		ID: id, ClientID: req.ClientID, Variant: matchmakingVariant(req.Variant),
		TimeControl: matchmakingControl(req.TimeControl), Rating: rating,
		EnqueuedAt: time.Now(),
	})
	return true, nil
}

func (s *MatchmakingService) leave(mgr *Manager, req MatchmakingRequest) bool {
	id, _ := s.identity(mgr, req)
	s.mu.Lock()
	delete(s.delivered, id)
	s.mu.Unlock()
	return s.queue.Remove(id)
}

func (s *MatchmakingService) poll(id string) *MatchDetails {
	s.mu.Lock()
	if details, ok := s.delivered[id]; ok {
		delete(s.delivered, id)
		s.mu.Unlock()
		return &details
	}
	s.mu.Unlock()

	match, ok := s.queue.Find(time.Now())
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
	s.mu.Lock()
	s.delivered[first.PlayerID] = first
	s.delivered[second.PlayerID] = second
	details, mine := s.delivered[id]
	if mine {
		delete(s.delivered, id)
	}
	s.mu.Unlock()
	if mine {
		return &details
	}
	return nil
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
	if invalidMatchToken(mgr, req) {
		writeJSON(w, http.StatusUnauthorized, MatchmakingResponse{Error: "invalid credential"})
		return
	}
	queued, err := mgr.Matchmaking().join(mgr, req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, MatchmakingResponse{Error: "player identity required"})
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
	if invalidMatchToken(mgr, req) {
		writeJSON(w, http.StatusUnauthorized, MatchmakingResponse{Error: "invalid credential"})
		return
	}
	mgr.Matchmaking().leave(mgr, req)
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
	if invalidMatchToken(mgr, req) {
		writeJSON(w, http.StatusUnauthorized, MatchmakingResponse{Error: "invalid credential"})
		return
	}
	id, _ := mgr.Matchmaking().identity(mgr, req)
	if id == "" {
		writeJSON(w, http.StatusOK, MatchmakingResponse{OK: true})
		return
	}
	writeJSON(w, http.StatusOK, MatchmakingResponse{OK: true, Match: mgr.Matchmaking().poll(id)})
}
