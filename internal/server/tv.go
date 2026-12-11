package server

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"sort"
	"strconv"
	"sync"
	"time"

	"go-satranc/internal/chess"
)

// TVSnapshot is the public spectator projection of the featured live game.
// It deliberately contains no seat tokens, legal moves, private identities or
// engine evaluation: the TV transport is readable by anyone.
type TVSnapshot struct {
	RoomID         string     `json:"roomId"`
	Status         string     `json:"status"`
	Variant        string     `json:"variant"`
	TimeControl    string     `json:"timeControl"`
	White          TVPlayer   `json:"white"`
	Black          TVPlayer   `json:"black"`
	FEN            string     `json:"fen"`
	Board          [64]int8   `json:"board"`
	Turn           string     `json:"turn"`
	LastMove       *MoveJSON  `json:"lastMove"`
	Moves          []string   `json:"moves"`
	Clocks         ClockState `json:"clocks"`
	SpectatorCount int        `json:"spectatorCount"`
	MoveCount      int        `json:"moveCount"`
	ResultReason   string     `json:"resultReason"`
	StartedAt      int64      `json:"startedAt"`
}

// TVPlayer is the public player card on the TV overlay.
type TVPlayer struct {
	Name      string `json:"name"`
	Rating    int    `json:"rating"`
	Berserk   bool   `json:"berserk"`
	Connected bool   `json:"connected"`
}

// TVEvent is one event delivered to TV SSE subscribers.
type TVEvent struct {
	Type    string
	Payload any
}

// TVReaction is an ephemeral spectator reaction. It is never persisted and is
// never published on the room transport.
type TVReaction struct {
	ID     string  `json:"id"`
	RoomID string  `json:"roomId"`
	Emoji  string  `json:"emoji"`
	X      float64 `json:"x"`
	At     int64   `json:"at"`
}

// TVFeaturedResponse is the GET /api/tv/featured contract.
type TVFeaturedResponse struct {
	OK        bool        `json:"ok"`
	Featured  *TVSnapshot `json:"featured"`
	ServerNow int64       `json:"serverNow"`
}

// TVTick is the per-second liveness frame of the TV stream.
type TVTick struct {
	ServerNow int64  `json:"serverNow"`
	RoomID    string `json:"roomId"`
}

const (
	tvReactionWindow = 10 * time.Second
	tvReactionLimit  = 5
	tvReactionMapMax = 4096
	tvSubscriberMax  = 512
)

var tvReactionEmojis = map[string]bool{
	"🔥": true, "👏": true, "😱": true, "🤔": true, "👑": true,
}

type tvReactionBucket struct {
	start time.Time
	count int
}

// TVService owns the featured-game selection and the ephemeral spectator
// reaction hub. It has no background goroutine: SSE handlers tick, and all
// channels are closed exactly once on Close.
//
// Lock order: TVService.mu is a leaf lock. It is never held while taking a
// Room/Game lock, publishing to the room transport, searching, or writing SSE.
type TVService struct {
	mu          sync.RWMutex
	mgr         *Manager
	featured    *TVSnapshot
	featureKey  string
	subscribers map[uint64]chan TVEvent
	nextID      uint64
	reactions   map[string]*tvReactionBucket
	lastSweep   time.Time
	closed      bool
}

func newTVService(mgr *Manager) *TVService {
	return &TVService{
		mgr:         mgr,
		subscribers: make(map[uint64]chan TVEvent),
		reactions:   make(map[string]*tvReactionBucket),
	}
}

type tvCandidate struct {
	snapshot *TVSnapshot
	rating   int
	moves    int
	created  time.Time
	id       string
}

// Snapshot recomputes the featured game deterministically and publishes a
// tv_featured event when the selection or its visible state changed.
func (t *TVService) Snapshot() *TVSnapshot {
	snap := t.selectFeatured()
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return nil
	}
	t.featured = snap
	key := tvSnapshotKey(snap)
	if key != t.featureKey {
		t.featureKey = key
		t.broadcastLocked(TVEvent{Type: "tv_featured", Payload: snap})
	}
	t.mu.Unlock()
	return snap
}

// Current returns the last computed snapshot without rescanning rooms.
func (t *TVService) Current() *TVSnapshot {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.featured
}

func tvSnapshotKey(s *TVSnapshot) string {
	if s == nil {
		return "<none>"
	}
	h := sha256.New()
	h.Write([]byte(s.RoomID))
	h.Write([]byte{byte(len(s.Moves))}) // #nosec G115 -- deliberate truncation into a snapshot cache key hash, not arithmetic
	h.Write([]byte(s.FEN))
	h.Write([]byte(s.Status))
	h.Write([]byte(s.ResultReason))
	if s.White.Connected {
		h.Write([]byte{'w'})
	}
	if s.Black.Connected {
		h.Write([]byte{'b'})
	}
	if s.White.Berserk {
		h.Write([]byte{'W'})
	}
	if s.Black.Berserk {
		h.Write([]byte{'B'})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (t *TVService) selectFeatured() *TVSnapshot {
	if t == nil || t.mgr == nil {
		return nil
	}
	rooms := t.candidateRooms()
	candidates := make([]tvCandidate, 0, len(rooms))
	for _, room := range rooms {
		snap, rating, moves, created := t.snapshotCandidate(room)
		if snap == nil {
			continue
		}
		candidates = append(candidates, tvCandidate{snapshot: snap, rating: rating, moves: moves, created: created, id: snap.RoomID})
	}
	if len(candidates) == 0 {
		return nil
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].rating != candidates[j].rating {
			return candidates[i].rating > candidates[j].rating
		}
		if candidates[i].moves != candidates[j].moves {
			return candidates[i].moves > candidates[j].moves
		}
		if !candidates[i].created.Equal(candidates[j].created) {
			return candidates[i].created.Before(candidates[j].created)
		}
		return candidates[i].id < candidates[j].id
	})
	return candidates[0].snapshot
}

func (t *TVService) candidateRooms() []*Room {
	rooms := t.mgr.Rooms()
	if rooms == nil {
		return nil
	}
	rooms.mu.RLock()
	out := make([]*Room, 0, len(rooms.rooms))
	for _, room := range rooms.rooms {
		out = append(out, room)
	}
	rooms.mu.RUnlock()
	return out
}

func (t *TVService) snapshotCandidate(room *Room) (*TVSnapshot, int, int, time.Time) {
	if room == nil {
		return nil, 0, 0, time.Time{}
	}
	// Room.mu before Game.mu; both are released before ratings or TV locks.
	room.mu.Lock()
	if !room.IsPublic || !room.Started || room.Host == nil || room.Guest == nil || room.Game == nil || room.deleted {
		room.mu.Unlock()
		return nil, 0, 0, time.Time{}
	}
	g := room.Game
	whiteName, blackName := tvSeatName(room.Host), tvSeatName(room.Guest)
	whiteID, blackID := tvIdentity(room.Host), tvIdentity(room.Guest)
	whiteConnected := room.Host != nil && room.Host.Connected
	blackConnected := room.Guest != nil && room.Guest.Connected
	spectators := len(room.Spectators)
	created := room.Created
	roomID := room.ID
	timeControl := room.Settings.TimeControl
	baseSeconds := room.Settings.BaseSeconds
	incrementSeconds := room.Settings.IncrementSeconds
	room.mu.Unlock()

	g.mu.Lock()
	if g.result.Over {
		g.mu.Unlock()
		return nil, 0, 0, time.Time{}
	}
	variant := chess.NormalizeVariant(g.pos.Variant)
	if variant == "" {
		variant = string(chess.VariantStandard)
	}
	now := time.Now()
	remaining := g.clock.Remaining
	if g.clock.Running && g.clock.Base > 0 {
		idx := colorIndex(g.clock.Active)
		elapsed := now.Sub(g.clock.LastTick)
		if elapsed > 0 {
			remaining[idx] -= elapsed
			if remaining[idx] < 0 {
				remaining[idx] = 0
			}
		}
	}
	clocks := ClockState{
		White:     remaining[0].Milliseconds(),
		Black:     remaining[1].Milliseconds(),
		Active:    colorName(g.clock.Active),
		ServerNow: now.UnixNano(),
		Unlimited: g.clock.Base == 0 && g.clock.Increments[0] == 0 && g.clock.Increments[1] == 0,
		Running:   g.clock.Running,
	}
	var lastMove *MoveJSON
	if len(g.history) > 0 {
		last := g.history[len(g.history)-1]
		lastMove = &MoveJSON{To: squareString(last.To), SAN: g.san[len(g.san)-1]}
		if last.IsDrop() {
			lastMove.Drop = chess.PieceLetter(last.Promo)
		} else {
			lastMove.From = squareString(last.From)
		}
	}
	flat := g.pos.FlatBoard()
	var board [64]int8
	for i, pc := range flat {
		board[i] = int8(pc)
	}
	snap := &TVSnapshot{
		RoomID: roomID, Status: "playing", Variant: variant,
		TimeControl: tvTimeControl(timeControl, baseSeconds, incrementSeconds),
		White:       TVPlayer{Name: whiteName, Connected: whiteConnected, Berserk: g.berserkWhite},
		Black:       TVPlayer{Name: blackName, Connected: blackConnected, Berserk: g.berserkBlack},
		FEN:         g.pos.FEN(), Board: board, Turn: colorName(g.pos.STM), LastMove: lastMove,
		Moves: append([]string(nil), g.san...), Clocks: clocks, SpectatorCount: spectators,
		MoveCount: len(g.san), ResultReason: g.result.Reason, StartedAt: created.Unix(),
	}
	if snap.Moves == nil {
		snap.Moves = []string{}
	}
	g.mu.Unlock()

	score := 0
	if t.mgr.Ratings() != nil {
		whiteRating := int(math.Round(t.mgr.Ratings().Get(whiteID, variant).Rating))
		blackRating := int(math.Round(t.mgr.Ratings().Get(blackID, variant).Rating))
		snap.White.Rating = whiteRating
		snap.Black.Rating = blackRating
		score = whiteRating + blackRating
	}
	return snap, score, snap.MoveCount, created
}

func tvIdentity(seat *Seat) string {
	if seat == nil {
		return ""
	}
	if seat.Identity != "" {
		return seat.Identity
	}
	return seat.ID
}

func tvSeatName(seat *Seat) string {
	if seat == nil {
		return ""
	}
	if seat.Identity != "" {
		return seat.Identity
	}
	if seat.ID != "" {
		return seat.ID
	}
	return "Guest"
}

func tvTimeControl(name string, base, inc int) string {
	if name != "" && name != "custom" {
		return name
	}
	return formatTimeControl(base, inc)
}

func formatTimeControl(base, inc int) string {
	return strconv.Itoa(base/60) + "+" + strconv.Itoa(inc)
}

// Subscribe registers a TV SSE subscriber. The returned cancel function is
// idempotent and safe to call after Close.
func (t *TVService) Subscribe() (<-chan TVEvent, func()) {
	ch := make(chan TVEvent, 32)
	t.mu.Lock()
	if t.closed || len(t.subscribers) >= tvSubscriberMax {
		t.mu.Unlock()
		close(ch)
		return ch, func() {}
	}
	t.nextID++
	id := t.nextID
	t.subscribers[id] = ch
	t.mu.Unlock()
	var once sync.Once
	return ch, func() {
		once.Do(func() {
			t.mu.Lock()
			if existing, ok := t.subscribers[id]; ok {
				delete(t.subscribers, id)
				close(existing)
			}
			t.mu.Unlock()
		})
	}
}

func (t *TVService) broadcastLocked(ev TVEvent) {
	for _, ch := range t.subscribers {
		select {
		case ch <- ev:
		default: // a stalled spectator must never block the hub
		}
	}
}

// React applies the allowlist, stale-room and per-client rate checks, then
// broadcasts only on the TV hub. The room transport is never touched.
func (t *TVService) React(roomID, emoji, clientKey string) (TVReaction, time.Duration, error) {
	if roomID == "" {
		return TVReaction{}, 0, errTVStaleRoom
	}
	if !tvReactionEmojis[emoji] {
		return TVReaction{}, 0, errTVEmoji
	}
	now := time.Now()
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return TVReaction{}, 0, errTVClosed
	}
	if t.featured == nil || t.featured.RoomID != roomID {
		return TVReaction{}, 0, errTVStaleRoom
	}
	if retry, ok := t.allowReactionLocked(clientKey, now); !ok {
		return TVReaction{}, retry, errTVRateLimited
	}
	sum := sha256.Sum256([]byte(roomID + "|" + emoji + "|" + clientKey + "|" + now.Format(time.RFC3339Nano)))
	id := hex.EncodeToString(sum[:12])
	x := 8 + float64(int(sum[0])%85)
	reaction := TVReaction{ID: id, RoomID: roomID, Emoji: emoji, X: x, At: now.UnixMilli()}
	t.broadcastLocked(TVEvent{Type: "tv_reaction", Payload: reaction})
	return reaction, 0, nil
}

func (t *TVService) allowReactionLocked(key string, now time.Time) (time.Duration, bool) {
	if key == "" {
		key = "anonymous"
	}
	if now.Sub(t.lastSweep) > tvReactionWindow {
		for k, bucket := range t.reactions {
			if now.Sub(bucket.start) >= tvReactionWindow {
				delete(t.reactions, k)
			}
		}
		t.lastSweep = now
	}
	bucket := t.reactions[key]
	if bucket == nil {
		if len(t.reactions) >= tvReactionMapMax {
			// Bounded map: reclaim the oldest bucket deterministically.
			var oldestKey string
			var oldest time.Time
			for k, b := range t.reactions {
				if oldestKey == "" || b.start.Before(oldest) {
					oldestKey, oldest = k, b.start
				}
			}
			delete(t.reactions, oldestKey)
		}
		t.reactions[key] = &tvReactionBucket{start: now, count: 1}
		return 0, true
	}
	if now.Sub(bucket.start) >= tvReactionWindow {
		bucket.start = now
		bucket.count = 1
		return 0, true
	}
	if bucket.count >= tvReactionLimit {
		retry := tvReactionWindow - now.Sub(bucket.start)
		if retry < time.Second {
			retry = time.Second
		}
		return retry, false
	}
	bucket.count++
	return 0, true
}

// Close detaches every subscriber and rejects later reactions. It is
// idempotent so shutdown paths may call it more than once.
func (t *TVService) Close() {
	if t == nil {
		return
	}
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return
	}
	t.closed = true
	for id, ch := range t.subscribers {
		delete(t.subscribers, id)
		close(ch)
	}
	t.featured = nil
	t.mu.Unlock()
}

// Internal TV errors are mapped to HTTP statuses by the handler.
var (
	errTVEmoji       = tvError("unsupported reaction")
	errTVStaleRoom   = tvError("featured game changed")
	errTVRateLimited = tvError("reaction rate limit exceeded")
	errTVClosed      = tvError("tv is shutting down")
)

type tvError string

func (e tvError) Error() string { return string(e) }
