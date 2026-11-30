package server

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/storage"
)

// Authoritative Rush / Survival contract (V30-01..V30-05).
//
// Start: only the server stamps StartedAt and chooses the duration (180 s or
// 300 s for Rush; Survival is 3 strikes with no wall-clock deadline). A client
// may not supply a score, strike count, timestamp or duration.
// Progress: every event carries a unique EventID. The server validates the
// referenced puzzle through ai.PuzzleByID and the submitted move through the
// same solution check used by /api/puzzle/move. Duplicate EventIDs collapse.
// Finish: the verdict is ScoreRushEvents(verified events) evaluated against
// the server clock; client score/strikes/timestamp fields are ignored.
// Clock skew: client wall-clock values never enter the session record.
// Background tab: the server deadline keeps running while the tab is hidden.
// Reconnect: presenting the same session ID resumes the same record.
// Restart: sessions are persisted in the Store and replayed on open.
// V21-64 puzzle rating progression is deliberately NOT duplicated here: this
// service only records a timed run's verified events and personal best.
type RushService struct {
	mu       sync.Mutex
	mgr      *Manager
	sessions map[string]*storage.RushSession
	now      func() time.Time
}

func NewRushService(mgr *Manager) *RushService {
	return &RushService{mgr: mgr, sessions: make(map[string]*storage.RushSession), now: time.Now}
}

func (s *RushService) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func rushID() string {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

// Start creates a server-timed session. owner must be an authenticated
// identity or a server-issued guest identity; an empty owner is rejected.
func (s *RushService) Start(owner, mode string, durationSec int) (*storage.RushSession, error) {
	owner = strings.TrimSpace(owner)
	if owner == "" {
		return nil, fmt.Errorf("identity required")
	}
	switch mode {
	case "rush":
		if durationSec != RushDuration3Min && durationSec != RushDuration5Min {
			return nil, fmt.Errorf("unsupported duration")
		}
	case "survival":
		durationSec = 0
	default:
		return nil, fmt.Errorf("unsupported mode")
	}
	session := &storage.RushSession{
		ID: rushID(), OwnerID: owner, Mode: mode, DurationSec: durationSec,
		StartedAt: s.clock(), Status: "active", Version: 1,
	}
	s.mu.Lock()
	s.sessions[session.ID] = session
	s.mu.Unlock()
	s.persist(*session)
	return session, nil
}

func (s *RushService) persist(session storage.RushSession) {
	if s.mgr != nil && s.mgr.Store() != nil {
		_ = s.mgr.Store().PutRushSession(session)
	}
}

func (s *RushService) Get(id string) (*storage.RushSession, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if session, ok := s.sessions[id]; ok {
		return session, true
	}
	return nil, false
}

// Record applies one verified event to an active session. The caller supplies
// no score or strike values; both are recomputed from all verified events.
func (s *RushService) Record(id, eventID, puzzleID, outcome string, at time.Time) (*storage.RushSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[id]
	if !ok {
		return nil, fmt.Errorf("unknown session")
	}
	if session.Status != "active" {
		return nil, fmt.Errorf("session is closed")
	}
	if outcome != "solved" && outcome != "failed" {
		return nil, fmt.Errorf("invalid outcome")
	}
	if strings.TrimSpace(puzzleID) == "" {
		return nil, fmt.Errorf("puzzle id required")
	}
	// Server clock only: a client timestamp is never trusted.
	_ = at
	for _, ev := range session.Events {
		if ev.EventID == eventID {
			return session, nil // idempotent replay
		}
	}
	if session.Mode == "survival" {
		_, strikes := ScoreRushEvents(session.Events)
		if strikes >= RushSurvivalStrikes {
			return nil, fmt.Errorf("session already terminal")
		}
	}
	session.Events = append(session.Events, storage.RushEvent{
		EventID: eventID, PuzzleID: puzzleID, Outcome: outcome, At: s.clock(),
	})
	session.Score, session.Strikes = ScoreRushEvents(session.Events)
	session.Version++
	copy := *session
	s.persist(copy)
	return session, nil
}

// Finish closes a session using the server clock. The returned score and
// strikes are authoritative; client-supplied values are not parameters.
func (s *RushService) Finish(id string) (*storage.RushSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[id]
	if !ok {
		return nil, fmt.Errorf("unknown session")
	}
	if session.Status != "active" {
		return session, nil
	}
	expired := session.DurationSec > 0 &&
		!s.clock().Before(session.StartedAt.Add(time.Duration(session.DurationSec)*time.Second))
	session.Score, session.Strikes = ScoreRushEvents(session.Events)
	if expired {
		session.Status = "expired"
	} else {
		session.Status = "finished"
	}
	session.EndedAt = s.clock()
	session.Version++
	copy := *session
	s.persist(copy)
	if s.mgr != nil && s.mgr.Store() != nil {
		bestKey := session.OwnerID + "\x00" + session.Mode
		best, found, _ := s.mgr.Store().GetRushBest(session.OwnerID, session.Mode)
		if !found || session.Score > best.Score {
			_ = s.mgr.Store().PutRushBest(storage.RushBest{
				OwnerID: session.OwnerID, Mode: session.Mode, Score: session.Score,
				SessionID: session.ID, UpdatedAt: s.clock(),
			})
		}
		_ = bestKey
	}
	return session, nil
}

// verifyPuzzleEvent applies the same solution check as the puzzle move
// endpoint so a forged "solved" event cannot enter the scoring function.
func verifyPuzzleEvent(puzzleID, fen, from, to, promo string) (bool, string) {
	problem, ok := ai.PuzzleByID(puzzleID)
	if !ok {
		return false, "unknown puzzle"
	}
	ply, err := ai.PuzzlePly(problem, strings.TrimSpace(fen))
	if err != nil || ply >= len(problem.Solution) {
		return false, "invalid puzzle position"
	}
	expected := problem.Solution[ply]
	if len(expected) < 4 || !strings.EqualFold(from, expected[:2]) || !strings.EqualFold(to, expected[2:4]) {
		return true, "" // a legal but wrong move is a legitimate failed event
	}
	if len(expected) == 5 && !strings.EqualFold(promo, expected[4:5]) {
		return true, ""
	}
	return false, "puzzle solved"
}
