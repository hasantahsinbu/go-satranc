package server

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

// RushService implements the authoritative Rush / Survival contract (V30-01..V30-05).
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

func cloneRushSession(session *storage.RushSession) *storage.RushSession {
	if session == nil {
		return nil
	}
	copy := *session
	copy.Events = append([]storage.RushEvent(nil), session.Events...)
	return &copy
}

// Restore hydrates all persisted runs when a manager is attached to an
// existing store. Records are cloned so callers cannot mutate service state
// without passing through the locked state machine.
func (s *RushService) Restore() error {
	if s == nil || s.mgr == nil || s.mgr.Store() == nil {
		return nil
	}
	records, err := s.mgr.Store().ListRushSessions("")
	if err != nil {
		return err
	}
	restored := make(map[string]*storage.RushSession, len(records))
	for i := range records {
		if strings.TrimSpace(records[i].ID) == "" {
			return fmt.Errorf("persisted rush session has an empty id")
		}
		session := records[i]
		restored[session.ID] = cloneRushSession(&session)
	}
	s.mu.Lock()
	s.sessions = restored
	s.mu.Unlock()
	return nil
}

func (s *RushService) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func rushID() string {
	buf := make([]byte, 12)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		panic("server: crypto/rand failure in rushID: " + err.Error())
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
	return cloneRushSession(session), nil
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
		return cloneRushSession(session), true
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
	eventID = strings.TrimSpace(eventID)
	puzzleID = strings.TrimSpace(puzzleID)
	if eventID == "" {
		return nil, fmt.Errorf("event id required")
	}
	if puzzleID == "" {
		return nil, fmt.Errorf("puzzle id required")
	}
	for _, ev := range session.Events {
		if ev.EventID == eventID {
			return cloneRushSession(session), nil // idempotent replay cannot extend the deadline
		}
	}
	now := s.clock()
	if session.DurationSec > 0 {
		deadline := session.StartedAt.Add(time.Duration(session.DurationSec) * time.Second)
		if !now.Before(deadline) {
			return nil, fmt.Errorf("session has expired")
		}
	}
	// Server clock only: a client timestamp is never trusted.
	_ = at
	if session.Mode == "survival" {
		_, strikes := ScoreRushEvents(session.Events)
		if strikes >= RushSurvivalStrikes {
			return nil, fmt.Errorf("session already terminal")
		}
	}
	session.Events = append(session.Events, storage.RushEvent{
		EventID: eventID, PuzzleID: puzzleID, Outcome: outcome, At: now,
	})
	session.Score, session.Strikes = ScoreRushEvents(session.Events)
	session.Version++
	s.persist(*session)
	return cloneRushSession(session), nil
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
		return cloneRushSession(session), nil
	}
	now := s.clock()
	expired := session.DurationSec > 0 &&
		!now.Before(session.StartedAt.Add(time.Duration(session.DurationSec)*time.Second))
	session.Score, session.Strikes = ScoreRushEvents(session.Events)
	if expired {
		session.Status = "expired"
	} else {
		session.Status = "finished"
	}
	session.EndedAt = now
	session.Version++
	s.persist(*session)
	if s.mgr != nil && s.mgr.Store() != nil {
		bestKey := session.OwnerID + "\x00" + session.Mode
		best, found, _ := s.mgr.Store().GetRushBest(session.OwnerID, session.Mode)
		if !found || session.Score > best.Score {
			_ = s.mgr.Store().PutRushBest(storage.RushBest{
				OwnerID: session.OwnerID, Mode: session.Mode, Score: session.Score,
				SessionID: session.ID, UpdatedAt: now,
			})
		}
		_ = bestKey
	}
	return cloneRushSession(session), nil
}

// verifyPuzzleEvent derives the authoritative outcome from the submitted
// position and legal move. The requested outcome is deliberately not an input:
// correct moves are solves, other legal moves are failures, and malformed or
// illegal moves are rejected without changing the run.
func verifyPuzzleEvent(puzzleID, fen, from, to, promo string) (string, error) {
	problem, ok := ai.PuzzleByID(puzzleID)
	if !ok {
		return "", fmt.Errorf("unknown puzzle")
	}
	return verifyPuzzleEventFor(problem, fen, from, to, promo)
}

func verifyPuzzleEventFor(problem ai.Puzzle, fen, from, to, promo string) (string, error) {
	fen = strings.TrimSpace(fen)
	ply, err := ai.PuzzlePly(problem, fen)
	if err != nil || ply >= len(problem.Solution) {
		return "", fmt.Errorf("invalid puzzle position")
	}
	pos, err := chess.FromFEN(fen)
	if err != nil {
		return "", fmt.Errorf("invalid puzzle position")
	}
	fromSquare, toSquare := chess.ParseSquare(from), chess.ParseSquare(to)
	if !fromSquare.Valid() || !toSquare.Valid() {
		return "", fmt.Errorf("invalid move")
	}
	promotion := chess.Empty
	switch strings.ToLower(strings.TrimSpace(promo)) {
	case "":
	case "q":
		promotion = chess.Queen
	case "r":
		promotion = chess.Rook
	case "b":
		promotion = chess.Bishop
	case "n":
		promotion = chess.Knight
	default:
		return "", fmt.Errorf("invalid promotion")
	}
	legal := false
	for _, move := range chess.GenerateLegalMoves(&pos) {
		if move.From == fromSquare && move.To == toSquare && move.Promo == promotion {
			legal = true
			break
		}
	}
	if !legal {
		return "", fmt.Errorf("illegal puzzle move")
	}
	expected := problem.Solution[ply]
	if len(expected) >= 4 && strings.EqualFold(from, expected[:2]) && strings.EqualFold(to, expected[2:4]) {
		if len(expected) == 4 || len(expected) == 5 && strings.EqualFold(promo, expected[4:5]) {
			return "solved", nil
		}
	}
	return "failed", nil
}
