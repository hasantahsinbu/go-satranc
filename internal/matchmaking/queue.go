// Package matchmaking implements a rating-aware queue for casual matches.
package matchmaking

import (
	"math"
	"sort"
	"sync"
	"time"
)

const (
	baseRange       = 100.0
	growthPerSecond = 10.0
	// No upper cap on the tolerated gap: the range keeps growing with wait
	// time so a long-waiting outlier eventually matches anyone (§4
	// starvation). A previous 1500 cap starved pairs with a larger gap
	// forever (MINIPRO-6). The matchmaking service's queue TTL bounds how
	// long a search can actually wait.
)

// Player is one queued search. Rating is the player's per-variant Glicko-2
// value; guests use the provisional default.
type Player struct {
	ID          string
	ClientID    string
	Variant     string
	TimeControl string
	Rating      float64
	Deviation   float64
	EnqueuedAt  time.Time
}

// Match is a pairing found by the queue. Both players have been removed.
type Match struct {
	A         Player
	B         Player
	RatingGap float64
	WaitA     time.Duration
	WaitB     time.Duration
}

// Queue pairs players from the same variant and time-control pool. The
// acceptable rating gap grows with each player's wait time so short waits stay
// close and long waits eventually find any opponent.
type Queue struct {
	mu      sync.Mutex
	players map[string]Player
}

func NewQueue() *Queue { return &Queue{players: make(map[string]Player)} }

// RangeFor returns the widest rating gap tolerated after waiting d. It
// grows without bound so any finite gap eventually becomes acceptable.
func (q *Queue) RangeFor(d time.Duration) float64 {
	if d < 0 {
		d = 0
	}
	return baseRange + growthPerSecond*d.Seconds()
}

// Add enqueues a player, replacing an existing entry with the same ID.
func (q *Queue) Add(p Player) {
	if p.ID == "" {
		return
	}
	if p.EnqueuedAt.IsZero() {
		p.EnqueuedAt = time.Now()
	}
	if p.Rating <= 0 {
		p.Rating = 1500
	}
	q.mu.Lock()
	q.players[p.ID] = p
	q.mu.Unlock()
}

// AddIfAbsent atomically enqueues p only when the same identity is not
// already waiting. It closes the Has/Add race in concurrent HTTP joins.
func (q *Queue) AddIfAbsent(p Player) bool {
	if p.ID == "" {
		return false
	}
	if p.EnqueuedAt.IsZero() {
		p.EnqueuedAt = time.Now()
	}
	if p.Rating <= 0 {
		p.Rating = 1500
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if _, exists := q.players[p.ID]; exists {
		return false
	}
	q.players[p.ID] = p
	return true
}

// SweepExpired removes abandoned searches and returns the number removed.
func (q *Queue) SweepExpired(now time.Time, ttl time.Duration) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	removed := 0
	for id, p := range q.players {
		if ttl > 0 && now.Sub(p.EnqueuedAt) >= ttl {
			delete(q.players, id)
			removed++
		}
	}
	return removed
}

// Has reports whether a player id is already in the queue.
func (q *Queue) Has(id string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	_, ok := q.players[id]
	return ok
}

// Remove cancels a search. It reports whether a player was removed.
func (q *Queue) Remove(id string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if _, ok := q.players[id]; !ok {
		return false
	}
	delete(q.players, id)
	return true
}

func (q *Queue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.players)
}

// Find returns the fairest eligible pairing at time now, preferring long
// waits and small rating gaps, and removes both players from the queue.
func (q *Queue) Find(now time.Time) (Match, bool) {
	return q.find(now, "")
}

// FindFor is like Find but only returns a pairing that involves id. A poll
// by an unrelated identity can therefore never consume (and strand) other
// players' pairing (MINIPRO-6).
func (q *Queue) FindFor(now time.Time, id string) (Match, bool) {
	if id == "" {
		return Match{}, false
	}
	return q.find(now, id)
}

func (q *Queue) find(now time.Time, onlyID string) (Match, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	list := make([]Player, 0, len(q.players))
	for _, p := range q.players {
		list = append(list, p)
	}
	sort.Slice(list, func(i, j int) bool {
		if !list[i].EnqueuedAt.Equal(list[j].EnqueuedAt) {
			return list[i].EnqueuedAt.Before(list[j].EnqueuedAt)
		}
		return list[i].ID < list[j].ID
	})
	var best Match
	found := false
	bestScore := math.Inf(1)
	for i := 0; i < len(list); i++ {
		for j := i + 1; j < len(list); j++ {
			a, b := list[i], list[j]
			if onlyID != "" && a.ID != onlyID && b.ID != onlyID {
				continue
			}
			if a.Variant != b.Variant || a.TimeControl != b.TimeControl {
				continue
			}
			gap := math.Abs(a.Rating - b.Rating)
			waitA, waitB := now.Sub(a.EnqueuedAt), now.Sub(b.EnqueuedAt)
			if gap > q.RangeFor(waitA) || gap > q.RangeFor(waitB) {
				continue
			}
			// Prefer pairs which have waited longer, then smaller rating gaps.
			// The deterministic sorted list makes exact ties reproducible.
			score := gap/50 - waitA.Seconds() - waitB.Seconds()
			if found && score >= bestScore {
				continue
			}
			best = Match{A: a, B: b, RatingGap: gap, WaitA: waitA, WaitB: waitB}
			bestScore = score
			found = true
		}
	}
	if !found {
		return Match{}, false
	}
	delete(q.players, best.A.ID)
	delete(q.players, best.B.ID)
	return best, true
}
