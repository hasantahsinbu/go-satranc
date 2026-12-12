// Package storage defines the v3.0 record contracts. All new records are additive: older snapshots simply
// restore empty maps for these types, and older readers ignore the new log
// kinds. No external dependency is introduced.
package storage

import "time"

// RushEvent is one server-verified event in a Rush/Survival session. EventID
// is the idempotency key: replayed events are collapsed on the server.
type RushEvent struct {
	EventID  string    `json:"eventId"`
	PuzzleID string    `json:"puzzleId"`
	Outcome  string    `json:"outcome"` // solved | failed
	At       time.Time `json:"at"`
}

// RushSession is the authoritative server-side contract for a timed run.
// Client-supplied score, strikes and timestamps are never part of this record.
type RushSession struct {
	ID          string      `json:"id"`
	OwnerID     string      `json:"ownerId"`
	Mode        string      `json:"mode"` // rush | survival
	DurationSec int         `json:"durationSec"`
	StartedAt   time.Time   `json:"startedAt"`
	EndedAt     time.Time   `json:"endedAt,omitempty"`
	Status      string      `json:"status"` // active | finished | expired
	Events      []RushEvent `json:"events,omitempty"`
	Score       int         `json:"score"`
	Strikes     int         `json:"strikes"`
	Version     uint64      `json:"version"`
}

// RushBest is one owner's personal best for a mode. The session id makes the
// score traceable to a verified run; offline scores are deduplicated by it.
type RushBest struct {
	OwnerID   string    `json:"ownerId"`
	Mode      string    `json:"mode"`
	Score     int       `json:"score"`
	SessionID string    `json:"sessionId"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// CustomPuzzle is a user-authored puzzle. Public puzzles are read-only to
// everyone except their owner; the canonical key prevents duplicate catalog
// entries.
type CustomPuzzle struct {
	ID        string    `json:"id"`
	OwnerID   string    `json:"ownerId"`
	FEN       string    `json:"fen"`
	Solution  string    `json:"solution"`
	Canonical string    `json:"canonical"`
	Public    bool      `json:"public"`
	CreatedAt time.Time `json:"createdAt"`
	// Phase 9 generated-puzzle metadata. Manual records leave Source empty
	// (interpreted as "manual") and the remaining fields zero-valued.
	Source  string   `json:"source,omitempty"`
	GameID  string   `json:"gameId,omitempty"`
	Title   string   `json:"title,omitempty"`
	Theme   string   `json:"theme,omitempty"`
	Motif   string   `json:"motif,omitempty"`
	Rating  int      `json:"rating,omitempty"`
	Variant string   `json:"variant,omitempty"`
	States  []string `json:"states,omitempty"`
}

// RushSessionRepository stores authoritative timed sessions.
type RushSessionRepository interface {
	PutRushSession(RushSession) error
	GetRushSession(id string) (RushSession, bool, error)
	ListRushSessions(ownerID string) ([]RushSession, error)
}

// RushBestRepository stores personal bests.
type RushBestRepository interface {
	PutRushBest(RushBest) error
	GetRushBest(ownerID, mode string) (RushBest, bool, error)
}

// CustomPuzzleRepository stores user-authored puzzles.
type CustomPuzzleRepository interface {
	PutCustomPuzzle(CustomPuzzle) error
	GetCustomPuzzle(id string) (CustomPuzzle, bool, error)
	ListCustomPuzzles(ownerID string) ([]CustomPuzzle, error)
	DeleteCustomPuzzle(id string) error
}
