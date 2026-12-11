package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/realtime"
	"go-satranc/internal/storage"
)

// Seat is one player's place at a multiplayer table. Host is seat 1 and Guest
// is seat 2; colours are assigned when the room is created.
type Seat struct {
	ID        string      `json:"id"`
	Token     string      `json:"-"`
	Identity  string      `json:"-"`
	Color     chess.Color `json:"color"`
	Connected bool        `json:"connected"`
	LastSeen  time.Time   `json:"-"`
}

// Room is an isolated multiplayer table. All fields are guarded by mu; the
// embedded Game has its own mutex which is always acquired after mu.
type Room struct {
	mu             sync.Mutex
	ID             string
	Settings       Settings
	Game           *Game
	Host           *Seat
	Guest          *Seat
	Started        bool
	IsPublic       bool
	Spectators     map[string]time.Time
	DrawOfferedBy  chess.Color
	Premove        [2][]pendingPremove
	TakebackAsked  [2]bool
	Version        uint64
	Created        time.Time
	FinishedAt     time.Time
	LastActivityAt time.Time
	deleted        bool
	bestOf         int
	seriesWhite    int
	seriesBlack    int
	seriesDraws    int
	seriesGame     int
	seriesHost     chess.Color
}

type pendingPremove struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Promo string `json:"promo,omitempty"`
	Drop  string `json:"drop,omitempty"`
}

func touchLocked(room *Room) { room.LastActivityAt = time.Now() }

// syncRoomGamePlayersLocked keeps durable color/identity metadata aligned with
// the seats used by the current game. Caller holds room.mu (or is constructing).
func syncRoomGamePlayersLocked(room *Room) {
	if room == nil || room.Game == nil {
		return
	}
	whiteID, blackID := "", ""
	identity := func(seat *Seat) string {
		if seat.Identity != "" {
			return seat.Identity
		}
		return seat.ID
	}
	if room.Host != nil {
		if room.Host.Color == chess.White {
			whiteID = identity(room.Host)
		} else {
			blackID = identity(room.Host)
		}
	}
	if room.Guest != nil {
		if room.Guest.Color == chess.White {
			whiteID = identity(room.Guest)
		} else {
			blackID = identity(room.Guest)
		}
	}
	room.Game.mu.Lock()
	room.Game.whiteID, room.Game.blackID = whiteID, blackID
	room.Game.mu.Unlock()
}

func hostColor(room *Room) string {
	if room == nil || room.Host == nil {
		return ""
	}
	return colorName(room.Host.Color)
}

// RoomManager owns all live rooms.
type RoomManager struct {
	mu         sync.RWMutex
	rooms      map[string]*Room
	transport  realtime.Transport
	publishMu  sync.Mutex // serialises snapshot+publish so seq order matches state order
	onGameOver func(room *Room, result chess.Result)
	sessions   *SessionManager
	store      storage.Store
	giftAt     map[string]time.Time
}

const giftCooldown = 10 * time.Second

func (m *RoomManager) SetSessionManager(sm *SessionManager) {
	m.mu.Lock()
	m.sessions = sm
	m.mu.Unlock()
}

// SetStore attaches persistence to every current and future room game.
func (m *RoomManager) SetStore(store storage.Store) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.store = store
	for _, room := range m.rooms {
		room.mu.Lock()
		if room.Game != nil {
			room.Game.mu.Lock()
			room.Game.store = store
			room.Game.mu.Unlock()
		}
		room.mu.Unlock()
	}
}

func NewRoomManager(t realtime.Transport) *RoomManager {
	return &RoomManager{rooms: make(map[string]*Room), transport: t, giftAt: make(map[string]time.Time)}
}

func (m *RoomManager) SetGameOverHook(fn func(room *Room, result chess.Result)) {
	m.mu.Lock()
	m.onGameOver = fn
	m.mu.Unlock()
}

func (m *RoomManager) notifyGameOver(room *Room, result chess.Result) {
	m.mu.RLock()
	fn := m.onGameOver
	m.mu.RUnlock()
	if fn != nil {
		fn(room, result)
	}
}

// finalizeGame records a terminal game exactly once and invokes the result
// hooks after releasing the room lock. Callers keep their own broadcast note.
func (m *RoomManager) finalizeGame(room *Room) bool {
	room.mu.Lock()
	g := room.Game
	g.mu.Lock()
	over, result := g.result.Over, g.result
	g.mu.Unlock()
	if !over || !room.FinishedAt.IsZero() {
		room.mu.Unlock()
		return false
	}
	room.FinishedAt = time.Now()
	room.Version++
	room.mu.Unlock()
	m.notifyGameOver(room, result)
	return true
}

// RoomForGame finds the room that owns a game ID, including tournament
// pairing games that are not registered in Manager.games.
func (m *RoomManager) RoomForGame(gameID string) *Room {
	if gameID == "" {
		return nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, r := range m.rooms {
		r.mu.Lock()
		g := r.Game
		r.mu.Unlock()
		if g == nil {
			continue
		}
		g.mu.Lock()
		id := g.ID
		g.mu.Unlock()
		if id == gameID {
			return r
		}
	}
	return nil
}

func (m *RoomManager) Count() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.rooms)
}

func (m *RoomManager) Get(id string) (*Room, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r, ok := m.rooms[id]
	if !ok {
		return nil, false
	}
	r.mu.Lock()
	deleted := r.deleted
	r.mu.Unlock()
	if deleted {
		return nil, false
	}
	return r, true
}

func (m *RoomManager) Create(s Settings, hostColor chess.Color) (*Room, string) {
	return m.CreateWithVisibility(s, hostColor, false)
}

func (m *RoomManager) CreateWithVisibility(s Settings, hostColor chess.Color, isPublic bool) (*Room, string) {
	// Unlimited/casual time controls never touch Glicko or the weekly league.
	// Timed friend and arena rooms keep their historical rated behaviour.
	if strings.EqualFold(strings.TrimSpace(s.TimeControl), "casual") ||
		strings.EqualFold(strings.TrimSpace(s.TimeControl), "unlimited") ||
		(s.BaseSeconds == 0 && s.IncrementSeconds == 0) {
		s.Unrated = true
	}
	id := realtime.RoomID()
	m.mu.Lock()
	for m.rooms[id] != nil {
		id = realtime.RoomID()
	}
	g := newMultiplayerGame(id, s, hostColor)
	g.store = m.store
	hostID := "host-" + realtime.RoomID()
	room := &Room{
		ID:             id,
		Settings:       s,
		Game:           g,
		Host:           &Seat{ID: hostID, Token: realtime.Secret(), Color: hostColor, Connected: true, LastSeen: time.Now()},
		Spectators:     make(map[string]time.Time),
		IsPublic:       isPublic,
		Created:        time.Now(),
		LastActivityAt: time.Now(),
		Version:        1,
	}
	syncRoomGamePlayersLocked(room)
	m.rooms[id] = room
	m.mu.Unlock()
	return room, hostID
}

// ErrSeatAuth is returned when a caller relies on a public seat id instead of
// proving possession of the seat token or a bound session.
var ErrSeatAuth = errors.New("seat token required")

// Ply idempotency sentinels (MINIPRO-5). A move carrying a ply below the
// server's current ply count is a duplicate/stale delivery of a move that
// was already applied (or superseded); a ply above it claims a predecessor
// the server has not seen. Both are rejected without touching the board.
var (
	ErrStalePly  = errors.New("stale ply")
	ErrFuturePly = errors.New("future ply")
)

// Join seats a guest or reconnects an existing player holding the seat token.
func (m *RoomManager) Join(roomID, clientID string) (*Seat, error) {
	room, ok := m.Get(roomID)
	if !ok {
		return nil, errors.New("room not found")
	}
	room.mu.Lock()
	defer room.mu.Unlock()
	touchLocked(room)
	// A saved seat token always reclaims the exact same seat, even if the
	// browser lost its client id after a refresh or app switch.
	if seat := seatByTokenLocked(room, clientID); seat != nil {
		m.reclaimLocked(room, seat)
		return seat, nil
	}
	// Seat ids are public in room state and SSE; they must never reclaim a
	// seat or return its token. Reclaim goes through Reclaim(token).
	if room.Host.ID == clientID || (room.Guest != nil && room.Guest.ID == clientID) {
		return nil, ErrSeatAuth
	}
	if room.Guest != nil {
		return nil, errors.New("room is full")
	}
	guestID := "guest-" + realtime.RoomID()
	if clientID != "" {
		guestID = clientID
	}
	seat := &Seat{ID: guestID, Token: realtime.Secret(), Color: room.Host.Color.Opponent(), Connected: true, LastSeen: time.Now()}
	room.Guest = seat
	syncRoomGamePlayersLocked(room)
	room.Version++
	return seat, nil
}

func seatByTokenLocked(room *Room, token string) *Seat {
	if token == "" {
		return nil
	}
	if room.Host != nil && room.Host.Token == token {
		return room.Host
	}
	if room.Guest != nil && room.Guest.Token == token {
		return room.Guest
	}
	return nil
}

// canonicalRoomViewerLocked maps a seat credential to the public identity used
// by viewer-scoped realtime envelopes. Unknown credentials remain unknown; in
// particular, they must never be inferred to be a seated player.
func canonicalRoomViewerLocked(room *Room, credential string) string {
	if seat := seatByTokenLocked(room, credential); seat != nil {
		return seat.ID
	}
	return credential
}

func canonicalRoomViewer(room *Room, credential string) string {
	if room == nil {
		return credential
	}
	room.mu.Lock()
	defer room.mu.Unlock()
	return canonicalRoomViewerLocked(room, credential)
}

// authorizeRoomSeatLocked checks the caller's credential under room.mu.
// Managers without a session manager are in-process/test instances.
func authorizeRoomSeatLocked(m *RoomManager, room *Room, clientID, token string) bool {
	if room == nil {
		return false
	}
	if m.sessions == nil {
		return seatOfLocked(room, clientID) != nil
	}
	return m.sessions.AuthorizeSeat(room, clientID, token)
}

// maybeResumeClockLocked only restarts clocks when both seats are present.
// A single reconnect must never charge time to the still-disconnected player.
func (m *RoomManager) maybeResumeClockLocked(room *Room) {
	if room == nil || !room.Started || room.Host == nil || room.Guest == nil ||
		!room.Host.Connected || !room.Guest.Connected {
		return
	}
	room.Game.mu.Lock()
	if !room.Game.result.Over {
		room.Game.resumeClock()
	}
	room.Game.mu.Unlock()
}

func (m *RoomManager) reclaimLocked(room *Room, seat *Seat) {
	touchLocked(room)
	wasConnected := seat.Connected
	seat.Connected = true
	seat.LastSeen = time.Now()
	if !wasConnected {
		room.Version++
		m.maybeResumeClockLocked(room)
	}
}

// Reclaim restores a browser to its previous seat using the saved secret.
func (m *RoomManager) Reclaim(roomID, token string) (*Seat, error) {
	room, ok := m.Get(roomID)
	if !ok {
		return nil, errors.New("room not found")
	}
	room.mu.Lock()
	seat := seatByTokenLocked(room, token)
	if seat == nil {
		room.mu.Unlock()
		return nil, errors.New("invalid seat token")
	}
	m.reclaimLocked(room, seat)
	room.mu.Unlock()
	m.Broadcast(room, "opponent_rejoined")
	return seat, nil
}

func (m *RoomManager) SeatOf(room *Room, clientID string) *Seat {
	room.mu.Lock()
	defer room.mu.Unlock()
	return seatOfLocked(room, clientID)
}

func seatOfLocked(room *Room, clientID string) *Seat {
	if seat := seatByTokenLocked(room, clientID); seat != nil {
		return seat
	}
	if room.Host != nil && room.Host.ID == clientID {
		return room.Host
	}
	if room.Guest != nil && room.Guest.ID == clientID {
		return room.Guest
	}
	return nil
}

func (m *RoomManager) Start(roomID, clientID string) error {
	return m.StartWithSession(roomID, clientID, "")
}

// StartWithSession requires a seat token (or a session bound to the seat).
func (m *RoomManager) StartWithSession(roomID, clientID, token string) error {
	room, ok := m.Get(roomID)
	if !ok {
		return errors.New("room not found")
	}
	room.mu.Lock()
	if !authorizeRoomSeatLocked(m, room, clientID, token) {
		room.mu.Unlock()
		return ErrSeatAuth
	}
	seat := seatOfLocked(room, clientID)
	if seat == nil || seat != room.Host {
		room.mu.Unlock()
		return errors.New("only the host can start the match")
	}
	if room.Guest == nil || !room.Guest.Connected {
		room.mu.Unlock()
		return errors.New("waiting for your friend to join")
	}
	room.Started = true
	room.Version++
	touchLocked(room)
	room.Game.mu.Lock()
	room.Game.requestAnalysisLocked()
	room.Game.mu.Unlock()
	m.maybeResumeClockLocked(room)
	room.mu.Unlock()
	m.Broadcast(room, "match_started")
	return nil
}

// Move validates the move with the Go chess engine before applying it.
func (m *RoomManager) Move(roomID, clientID, fromName, toName, promoName string) error {
	return m.MoveWithSession(roomID, clientID, "", fromName, toName, promoName)
}

func (m *RoomManager) MoveWithSession(roomID, clientID, token, fromName, toName, promoName string) error {
	return m.MoveDropWithSession(roomID, clientID, token, fromName, toName, promoName, "")
}

// MoveDropWithSession extends MoveWithSession with Crazyhouse pocket drops.
func (m *RoomManager) MoveDropWithSession(roomID, clientID, token, fromName, toName, promoName, dropName string) error {
	return m.moveDropWithSession(roomID, clientID, token, fromName, toName, promoName, dropName, nil)
}

// MoveDropWithPly is MoveDropWithSession plus the optional ply
// idempotency check (MINIPRO-5). ply, when non-nil, is the client's
// expected pre-move ply count: it must equal the server's current
// history length, otherwise the move is a stale duplicate
// (ErrStalePly) or from the future (ErrFuturePly) and is rejected
// before legality is considered.
func (m *RoomManager) MoveDropWithPly(roomID, clientID, token, fromName, toName, promoName, dropName string, ply *int) error {
	return m.moveDropWithSession(roomID, clientID, token, fromName, toName, promoName, dropName, ply)
}

func (m *RoomManager) moveDropWithSession(roomID, clientID, token, fromName, toName, promoName, dropName string, ply *int) error {
	room, ok := m.Get(roomID)
	if !ok {
		return errors.New("room not found")
	}
	room.mu.Lock()
	seat := seatOfLocked(room, clientID)
	if seat == nil {
		room.mu.Unlock()
		return errors.New("you are not seated at this table")
	}
	if m.sessions != nil && !m.sessions.AuthorizeSeat(room, clientID, token) {
		room.mu.Unlock()
		return errors.New("seat authorization failed")
	}
	if !room.Started {
		room.mu.Unlock()
		return errors.New("match has not started")
	}
	g := room.Game
	g.mu.Lock()
	if ply != nil {
		// Idempotency gate (MINIPRO-5): evaluated under both locks, so
		// concurrent duplicate deliveries serialize here and at most
		// one of them sees ply == current. The check precedes the
		// game-over/turn checks so a replayed delivery is always
		// reported as stale, never applied twice.
		current := len(g.history)
		if *ply < current {
			g.mu.Unlock()
			room.mu.Unlock()
			return fmt.Errorf("%w: ply %d, current %d", ErrStalePly, *ply, current)
		}
		if *ply > current {
			g.mu.Unlock()
			room.mu.Unlock()
			return fmt.Errorf("%w: ply %d, current %d", ErrFuturePly, *ply, current)
		}
	}
	if g.result.Over {
		g.mu.Unlock()
		room.mu.Unlock()
		return errors.New("game is over")
	}
	if g.pos.STM != seat.Color {
		g.mu.Unlock()
		room.mu.Unlock()
		return errors.New("not your turn")
	}
	from, to := chess.ParseSquare(fromName), chess.ParseSquare(toName)
	if !to.Valid() || (dropName == "" && !from.Valid()) {
		g.mu.Unlock()
		room.mu.Unlock()
		return errors.New("invalid squares")
	}
	var mv *chess.Move
	if dropName != "" {
		mv = g.findLegalDrop(to, chess.PieceFromLetter(dropName))
	} else {
		mv = g.findLegalMove(from, to, promotionPiece(promoName))
	}
	if mv == nil {
		g.mu.Unlock()
		room.mu.Unlock()
		return errors.New("illegal move")
	}
	if !g.applyMove(*mv) {
		// The move was rejected inside applyMove — in practice the
		// mover's flag fell when the clock was synced. Reporting
		// success here would tell the client a move was played that
		// the server discarded (MINIPRO-3).
		g.mu.Unlock()
		room.mu.Unlock()
		m.finalizeGame(room)
		m.Broadcast(room, "timeout")
		return errors.New("game is over")
	}
	room.DrawOfferedBy = chess.Color(0) // any move implicitly declines an offer
	m.consumePremoveLocked(room)
	g.mu.Unlock()
	room.Version++
	touchLocked(room)
	room.mu.Unlock()
	m.finalizeGame(room)
	m.Broadcast(room, "move")
	return nil
}

// QueuePremove records a server-authoritative premove for the seated player.
// A premove is geometry, not legality: it is consumed automatically when the
// turn arrives and is discarded if still illegal at that point.
func (m *RoomManager) QueuePremove(roomID, clientID, token, fromName, toName, promoName string) error {
	return m.QueuePremoveDrop(roomID, clientID, token, fromName, toName, promoName, "")
}

// QueuePremoveDrop appends one premove to a player's FIFO queue (max 3).
func (m *RoomManager) QueuePremoveDrop(roomID, clientID, token, fromName, toName, promoName, dropName string) error {
	room, ok := m.Get(roomID)
	if !ok {
		return errors.New("room not found")
	}
	room.mu.Lock()
	seat := seatOfLocked(room, clientID)
	if seat == nil || (m.sessions != nil && !m.sessions.AuthorizeSeat(room, clientID, token)) {
		room.mu.Unlock()
		return errors.New("seat authorization failed")
	}
	if !room.Started {
		room.mu.Unlock()
		return errors.New("match has not started")
	}
	from, to := chess.ParseSquare(fromName), chess.ParseSquare(toName)
	if !to.Valid() || (dropName == "" && !from.Valid()) {
		room.mu.Unlock()
		return errors.New("invalid squares")
	}
	ci := colorIndex(seat.Color)
	if len(room.Premove[ci]) >= 3 {
		room.mu.Unlock()
		return errors.New("premove queue is full")
	}
	room.Premove[ci] = append(room.Premove[ci], pendingPremove{From: fromName, To: toName, Promo: promoName, Drop: dropName})
	room.Version++
	room.mu.Unlock()
	m.Broadcast(room, "premove")
	return nil
}

func (m *RoomManager) CancelPremove(roomID, clientID, token string) error {
	room, ok := m.Get(roomID)
	if !ok {
		return errors.New("room not found")
	}
	room.mu.Lock()
	seat := seatOfLocked(room, clientID)
	if seat == nil || (m.sessions != nil && !m.sessions.AuthorizeSeat(room, clientID, token)) {
		room.mu.Unlock()
		return errors.New("seat authorization failed")
	}
	room.Premove[colorIndex(seat.Color)] = nil
	room.Version++
	room.mu.Unlock()
	m.Broadcast(room, "premove-canceled")
	return nil
}

// consumePremoveLocked is called with room.mu and Game.mu held, immediately
// after a legal move. Multiple queued premoves are consumed one per turn, so
// cancelling the queue takes effect before the next reply.
func (m *RoomManager) consumePremoveLocked(room *Room) bool {
	idx := colorIndex(room.Game.pos.STM)
	if len(room.Premove[idx]) == 0 {
		return false
	}
	pm := room.Premove[idx][0]
	room.Premove[idx] = room.Premove[idx][1:]
	from, to := chess.ParseSquare(pm.From), chess.ParseSquare(pm.To)
	if !to.Valid() || (pm.Drop == "" && !from.Valid()) {
		return false
	}
	var mv *chess.Move
	if pm.Drop != "" {
		mv = room.Game.findLegalDrop(to, chess.PieceFromLetter(pm.Drop))
	} else {
		mv = room.Game.findLegalMove(from, to, promotionPiece(pm.Promo))
	}
	if mv == nil {
		return false
	}
	room.Game.applyMove(*mv)
	room.DrawOfferedBy = chess.Color(0)
	return true
}

// RequestTakeback records one player's consent. A takeback is applied only
// when both seats have asked; a single request never changes the game.
func (m *RoomManager) RequestTakeback(roomID, clientID, token string) (bool, error) {
	room, ok := m.Get(roomID)
	if !ok {
		return false, errors.New("room not found")
	}
	room.mu.Lock()
	seat := seatOfLocked(room, clientID)
	if seat == nil || (m.sessions != nil && !m.sessions.AuthorizeSeat(room, clientID, token)) {
		room.mu.Unlock()
		return false, errors.New("seat authorization failed")
	}
	if !room.FinishedAt.IsZero() {
		room.mu.Unlock()
		return false, errors.New("finished games cannot be taken back")
	}
	room.TakebackAsked[colorIndex(seat.Color)] = true
	both := room.TakebackAsked[0] && room.TakebackAsked[1]
	applied := false
	if both {
		room.Game.mu.Lock()
		applied = room.Game.takebackLocked()
		if applied {
			room.Game.persistTransitionLocked()
		}
		room.Game.mu.Unlock()
		room.TakebackAsked = [2]bool{}
		room.Premove = [2][]pendingPremove{}
		room.DrawOfferedBy = chess.Color(0)
		room.Version++
	}
	room.mu.Unlock()
	if applied {
		m.finalizeGame(room)
		m.Broadcast(room, "takeback")
	} else {
		m.Broadcast(room, "takeback-requested")
	}
	return applied, nil
}

// Action handles resign, draw offers and multiplayer rematches.
func (m *RoomManager) Action(roomID, clientID, action string) error {
	return m.ActionWithSession(roomID, clientID, "", action)
}

func (m *RoomManager) ActionWithSession(roomID, clientID, token, action string) error {
	room, ok := m.Get(roomID)
	if !ok {
		return errors.New("room not found")
	}
	room.mu.Lock()
	seat := seatOfLocked(room, clientID)
	if seat == nil {
		room.mu.Unlock()
		return errors.New("you are not seated at this table")
	}
	if m.sessions != nil && !m.sessions.AuthorizeSeat(room, clientID, token) {
		room.mu.Unlock()
		return errors.New("seat authorization failed")
	}
	g := room.Game
	g.mu.Lock()
	var note string
	var actionErr error
	switch action {
	case "resign":
		if g.result.Over {
			g.mu.Unlock()
			room.mu.Unlock()
			return errors.New("game is over")
		}
		g.finish(chess.Win(seat.Color.Opponent(), "resignation"))
		note = "resigned"
		if g.result.Reason != "resignation" {
			// A flag fall charged during freezing takes precedence
			// over the resignation (server time is authoritative).
			note = "timeout"
		}
		// Terminal actions are not moves, so they must persist the completed
		// record themselves. Otherwise archives and post-game review cannot
		// find a game that ended without a final move.
		g.persistTransitionLocked()
	case "abort", "leave":
		// Returning to the menu freezes both clocks immediately and stops any
		// engine work, even if the match had not produced a result yet.
		g.abort()
		note = "aborted"
		g.persistTransitionLocked()
	case "offerDraw":
		if g.result.Over {
			g.mu.Unlock()
			room.mu.Unlock()
			return errors.New("game is over")
		}
		if !room.Started {
			g.mu.Unlock()
			room.mu.Unlock()
			return errors.New("match has not started")
		}
		if room.DrawOfferedBy == seat.Color {
			// Spam guard: one standing offer per player. A fresh
			// offer becomes possible again once the opponent moves
			// (which clears the offer) or it is declined.
			g.mu.Unlock()
			room.mu.Unlock()
			return errors.New("draw already offered")
		}
		room.DrawOfferedBy = seat.Color
		note = "draw_offered"
	case "declineDraw":
		room.DrawOfferedBy = chess.Color(0)
		note = "draw_declined"
	case "acceptDraw":
		if g.result.Over {
			g.mu.Unlock()
			room.mu.Unlock()
			return errors.New("game is over")
		}
		if room.DrawOfferedBy == chess.Color(0) || room.DrawOfferedBy == seat.Color {
			g.mu.Unlock()
			room.mu.Unlock()
			return errors.New("no draw offer to accept")
		}
		g.finish(chess.Draw("draw agreed"))
		room.DrawOfferedBy = chess.Color(0)
		note = "draw_accepted"
		if g.result.Reason != "draw agreed" {
			// The acceptor's flag fell while freezing the clocks:
			// the timeout result stands, so the accept did not
			// produce an agreed draw (MINIPRO-3).
			note = "timeout"
			actionErr = errors.New("game is over")
		}
		g.persistTransitionLocked()
	case "rematch":
		if !g.result.Over {
			g.mu.Unlock()
			room.mu.Unlock()
			return errors.New("match is still in progress")
		}
		if room.Guest == nil || !room.Guest.Connected {
			g.mu.Unlock()
			room.mu.Unlock()
			return errors.New("opponent is not connected")
		}
		g.reset(room.Settings)
		g.multiplayer = true
		g.playerColor = room.Host.Color
		g.resumeClock()
		g.requestAnalysisLocked()
		room.DrawOfferedBy = chess.Color(0)
		note = "rematch"
	default:
		g.mu.Unlock()
		room.mu.Unlock()
		return errors.New("unknown action")
	}
	g.mu.Unlock()
	room.Version++
	touchLocked(room)
	if action == "rematch" {
		room.FinishedAt = time.Time{}
		room.Created = time.Now() // restart idle timers for the new game
	}
	room.mu.Unlock()
	if action != "rematch" {
		m.finalizeGame(room)
	}
	m.Broadcast(room, note)
	return actionErr
}

func (m *RoomManager) Ping(roomID, clientID string) {
	room, ok := m.Get(roomID)
	if !ok {
		return
	}
	room.mu.Lock()
	seat := seatOfLocked(room, clientID)
	if seat == nil {
		room.mu.Unlock()
		return
	}
	wasConnected := seat.Connected
	seat.Connected = true
	seat.LastSeen = time.Now()
	touchLocked(room)
	if !wasConnected {
		m.maybeResumeClockLocked(room)
		room.Version++
	}
	room.mu.Unlock()
	if !wasConnected {
		m.Broadcast(room, "opponent_rejoined")
	}
}

func (m *RoomManager) SweepStale(timeout time.Duration) {
	m.mu.RLock()
	rooms := make([]*Room, 0, len(m.rooms))
	for _, r := range m.rooms {
		rooms = append(rooms, r)
	}
	m.mu.RUnlock()
	now := time.Now()
	for _, room := range rooms {
		room.mu.Lock()
		changed := false
		for _, seat := range []*Seat{room.Host, room.Guest} {
			if seat != nil && seat.Connected && now.Sub(seat.LastSeen) > timeout {
				seat.Connected = false
				changed = true
			}
		}
		if changed {
			room.Version++
			room.Game.mu.Lock()
			room.Game.pauseClock()
			room.Game.mu.Unlock()
		}
		room.mu.Unlock()
		if changed {
			m.Broadcast(room, "opponent_disconnected")
		}
	}
}

// RoomState is the per-viewer snapshot returned by HTTP and SSE endpoints.
type RoomState struct {
	RoomID         string           `json:"roomId"`
	Status         string           `json:"status"` // waiting | playing | finished
	Version        uint64           `json:"version"`
	HostConnected  bool             `json:"hostConnected"`
	GuestConnected bool             `json:"guestConnected"`
	GuestJoined    bool             `json:"guestJoined"`
	HostColor      string           `json:"hostColor"`
	GuestColor     string           `json:"guestColor"`
	YourSeat       string           `json:"yourSeat"` // host | guest | spectator
	Role           string           `json:"role"`     // host | guest | spectator
	YourColor      string           `json:"yourColor,omitempty"`
	SpectatorCount int              `json:"spectatorCount"`
	DrawOfferedBy  string           `json:"drawOfferedBy"`
	MatchStarted   bool             `json:"matchStarted"`
	Note           string           `json:"note,omitempty"`
	MoveCount      int              `json:"moveCount"`
	PremoveQueue   []pendingPremove `json:"premoveQueue,omitempty"`
	Game           *GameState       `json:"game"`
}

// Snapshot builds a viewer-specific room state.
func (m *RoomManager) Snapshot(roomID, clientID string) (*RoomState, error) {
	room, ok := m.Get(roomID)
	if !ok {
		return nil, errors.New("room not found")
	}
	return snapshotLocked(room, clientID), nil
}

func snapshotLocked(room *Room, clientID string) *RoomState {
	room.mu.Lock()
	defer room.mu.Unlock()
	g := room.Game
	g.mu.Lock()
	defer g.mu.Unlock()

	viewer := chess.Color(0)
	seatName := "spectator"
	if s := seatOfLocked(room, clientID); s != nil {
		viewer = s.Color
		if s == room.Host {
			seatName = "host"
		} else {
			seatName = "guest"
		}
	}
	st := g.stateForLocked(viewer)
	status := "playing"
	if !room.Started {
		status = "waiting"
	} else if g.result.Over {
		status = "finished"
	}
	drawBy := ""
	if room.DrawOfferedBy != chess.Color(0) {
		drawBy = colorName(room.DrawOfferedBy)
	}
	guestColor := ""
	if room.Guest != nil {
		guestColor = colorName(room.Guest.Color)
	}
	yourColor := ""
	if viewer != chess.Color(0) {
		yourColor = colorName(viewer)
	}
	var premoveView []pendingPremove
	if viewer != chess.Color(0) {
		premoveView = append([]pendingPremove(nil), room.Premove[colorIndex(viewer)]...)
	}
	return &RoomState{
		RoomID:         room.ID,
		Status:         status,
		Version:        room.Version,
		HostConnected:  room.Host != nil && room.Host.Connected,
		GuestConnected: room.Guest != nil && room.Guest.Connected,
		GuestJoined:    room.Guest != nil,
		HostColor:      hostColor(room),
		GuestColor:     guestColor,
		YourSeat:       seatName,
		Role:           seatName,
		YourColor:      yourColor,
		SpectatorCount: len(room.Spectators),
		DrawOfferedBy:  drawBy,
		MatchStarted:   room.Started,
		MoveCount:      len(st.Moves),
		PremoveQueue:   premoveView,
		Game:           &st,
	}
}

type roomBroadcast struct {
	RoomID  string     `json:"roomId"`
	Note    string     `json:"note"`
	Version uint64     `json:"version"`
	HostID  string     `json:"hostId,omitempty"`
	GuestID string     `json:"guestId,omitempty"`
	Host    *RoomState `json:"host"`
	Guest   *RoomState `json:"guest"`
}

// Broadcast publishes a fresh snapshot of both players' views to the room.
func (m *RoomManager) Broadcast(room *Room, note string) {
	if m.transport == nil || room == nil {
		return
	}
	room.mu.Lock()
	deleted := room.deleted
	hostID := ""
	if room.Host != nil {
		hostID = room.Host.ID
	}
	guestID := ""
	if room.Guest != nil {
		guestID = room.Guest.ID
	}
	room.mu.Unlock()
	if deleted || hostID == "" {
		return
	}
	m.publishMu.Lock()
	defer m.publishMu.Unlock()
	hostView := snapshotLocked(room, hostID)
	var guestView *RoomState
	if guestID != "" {
		guestView = snapshotLocked(room, guestID)
	}
	payload := roomBroadcast{
		RoomID:  room.ID,
		Note:    note,
		Version: hostView.Version,
		HostID:  hostID,
		GuestID: guestID,
		Host:    hostView,
		Guest:   guestView,
	}
	// Publish synchronously under publishMu so events keep state-change order.
	// Publish itself never blocks on network I/O: Ably REST is queued.
	m.transport.Publish(room.ID, realtime.NewEvent("state", room.ID, payload))
}

// Signal broadcasts an ephemeral emoji reaction from a seated player. All
// authoritative room events are reserved for server-produced state transitions.
func (m *RoomManager) Signal(roomID, clientID, eventType string, data json.RawMessage) error {
	if eventType != "reaction" {
		return errors.New("unsupported room signal type")
	}
	if m.transport == nil {
		return errors.New("realtime transport unavailable")
	}
	room, ok := m.Get(roomID)
	if !ok {
		return errors.New("room not found")
	}
	room.mu.Lock()
	touchLocked(room)
	seat := seatByTokenLocked(room, clientID)
	if seat == nil {
		seat = seatOfLocked(room, clientID)
	}
	room.mu.Unlock()
	if seat == nil {
		return errors.New("you are not seated at this table")
	}
	m.publishMu.Lock()
	m.transport.Publish(roomID, realtime.NewEvent(eventType, roomID, json.RawMessage(data)))
	m.publishMu.Unlock()
	return nil
}

// Delete removes a room from the map and detaches all of its SSE subscribers.
func (m *RoomManager) Delete(roomID string) bool {
	m.mu.Lock()
	room, ok := m.rooms[roomID]
	if ok {
		delete(m.rooms, roomID)
		room.mu.Lock()
		room.deleted = true
		room.mu.Unlock()
	}
	m.mu.Unlock()
	if !ok {
		return false
	}
	if m.transport != nil {
		m.transport.CloseRoom(roomID)
	}
	return true
}

// Leave removes one player from a room. The room is deleted when it is empty
// or the match has already ended; otherwise the remaining player is notified.
func (m *RoomManager) Leave(roomID, credential string) error {
	room, ok := m.Get(roomID)
	if !ok {
		return errors.New("room not found")
	}
	room.mu.Lock()
	seat := seatByTokenLocked(room, credential)
	if seat == nil {
		seat = seatOfLocked(room, credential)
	}
	if seat == nil {
		room.mu.Unlock()
		return errors.New("not seated at this table")
	}
	if seat == room.Host {
		if room.Guest != nil {
			room.Host, room.Guest = room.Guest, nil
		} else {
			room.Host = nil
		}
	} else {
		room.Guest = nil
	}
	room.Game.mu.Lock()
	room.Game.pauseClock()
	ended := room.Game.result.Over
	room.Game.mu.Unlock()
	room.Version++
	touchLocked(room)
	empty := room.Host == nil && room.Guest == nil
	room.mu.Unlock()
	if ended || empty {
		m.Delete(roomID)
		return nil
	}
	m.Broadcast(room, "opponent_left")
	return nil
}

// TickClocks enforces timeouts on room games without a client request.
func (m *RoomManager) TickClocks(now time.Time) {
	m.mu.RLock()
	rooms := make([]*Room, 0, len(m.rooms))
	for _, room := range m.rooms {
		rooms = append(rooms, room)
	}
	m.mu.RUnlock()
	for _, room := range rooms {
		room.mu.Lock()
		room.Game.mu.Lock()
		wasOver := room.Game.result.Over
		room.Game.syncClock(now)
		over := room.Game.result.Over
		room.Game.mu.Unlock()
		newlyFinished := over && !wasOver
		room.mu.Unlock()
		if m.finalizeGame(room) {
			// Clients on SSE get no other event when a clock expires.
			m.Broadcast(room, "timeout")
		} else if newlyFinished {
			m.Broadcast(room, "timeout")
		}
	}
}

// CleanupExpired deletes rooms past their finished-grace or idle deadlines.
func (m *RoomManager) CleanupExpired(now time.Time) []string {
	m.mu.RLock()
	rooms := make([]*Room, 0, len(m.rooms))
	for _, room := range m.rooms {
		rooms = append(rooms, room)
	}
	m.mu.RUnlock()

	expired := make([]string, 0)
	for _, room := range rooms {
		room.mu.Lock()
		room.Game.mu.Lock()
		moveCount := len(room.Game.history)
		room.Game.mu.Unlock()
		finishedAt, last, started := room.FinishedAt, room.LastActivityAt, room.Started
		room.mu.Unlock()

		deleteRoom := false
		switch {
		case !finishedAt.IsZero() && now.Sub(finishedAt) > FinishedGrace:
			deleteRoom = true
		case !started && moveCount == 0 && now.Sub(last) > EmptyRoomTTL:
			// A started game may think for a long time before its first move;
			// only unstarted, inactive rooms use the empty-room timeout.
			deleteRoom = true
		case !started && now.Sub(last) > IdleRoomTTL:
			deleteRoom = true
		}
		if deleteRoom && m.Delete(room.ID) {
			expired = append(expired, room.ID)
		}
	}
	return expired
}

func (m *RoomManager) Transport() realtime.Transport { return m.transport }
