package server

import (
	crand "crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/realtime"
	"go-satranc/internal/storage"
)

const (
	arenaGracePeriod = 5 * time.Minute
	arenaWinPoints   = 2
	arenaDrawPoints  = 1
	// arenaFireWinPoints/arenaFireDrawPoints apply when the player already
	// carried a 2+ win streak into the result ("on fire").
	arenaFireWinPoints  = 4
	arenaFireDrawPoints = 2
)

var (
	ErrArenaUnauthorized = errors.New("only the host may perform this action")
	ErrArenaPlayerAuth   = errors.New("player credential required")
)

type arenaPlayer struct {
	ID           string
	Name         string
	Score        int
	Streak       int
	LastOpponent string
	Status       string
	GamesPlayed  int
}

func pairKey(a, b string) string {
	if a < b {
		return a + "|" + b
	}
	return b + "|" + a
}

type arenaRoundPair struct {
	White string `json:"white"`
	Black string `json:"black"`
}

type arenaPairing struct {
	ID            string
	White         string
	Black         string
	WhiteClientID string
	BlackClientID string
	WhiteToken    string
	BlackToken    string
	RoomID        string
	Result        string
	Finished      bool
	BerserkWhite  bool
	BerserkBlack  bool
}

func (p *arenaPairing) seatFor(playerID string) (clientID, token string) {
	switch playerID {
	case p.White:
		return p.WhiteClientID, p.WhiteToken
	case p.Black:
		return p.BlackClientID, p.BlackToken
	}
	return "", ""
}

type Arena struct {
	ID              string
	Code            string
	Name            string
	Duration        time.Duration
	StartedAt       time.Time
	EndsAt          time.Time
	FinishedAt      time.Time
	Settings        Settings
	MaxPlayers      int
	IsPublic        bool
	Players         map[string]*arenaPlayer
	Pairings        []*arenaPairing
	Status          string
	lastPairingTime time.Time
	Format          string
	Password        string
	AllowBerserk    bool
	HostID          string
	// HostKey is server-issued at creation and returned only to the creator.
	// It is never serialized into public arena state.
	HostKey     string
	kicked      map[string]bool
	Rounds      [][]arenaRoundPair
	RoundIndex  int
	PlayedPairs map[string]bool
	Byes        map[string]bool
	Forfeits    []ArenaForfeit
}

// ArenaForfeit is one recorded forfeit. Forfeited prevents duplicate results.
type ArenaForfeit struct {
	PlayerID string    `json:"playerId"`
	Reason   string    `json:"reason"`
	At       time.Time `json:"at"`
}

type ArenaManager struct {
	mu        sync.RWMutex
	arenas    map[string]*Arena
	transport realtime.Transport
	rooms     *RoomManager
	rng       *rand.Rand
	store     storage.Store
	// persistMu serialises snapshot writes and preserves their order without
	// keeping ArenaManager.mu held during disk I/O. Lock order is always
	// ArenaManager.mu -> persistMu; no path may take persistMu then mu.
	persistMu sync.Mutex
}

func (m *ArenaManager) Count() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.arenas) / 2
}

func (m *ArenaManager) SetStore(store storage.Store) {
	m.mu.Lock()
	m.store = store
	m.mu.Unlock()
}

type arenaSnapshot struct {
	ID              string
	Code            string
	Name            string
	Duration        time.Duration
	StartedAt       time.Time
	EndsAt          time.Time
	FinishedAt      time.Time
	Settings        Settings
	MaxPlayers      int
	IsPublic        bool
	Players         map[string]*arenaPlayer
	Pairings        []*arenaPairing
	Status          string
	lastPairingTime time.Time
	Format          string
	Password        string
	AllowBerserk    bool
	HostID          string
	// HostKey is server-issued at creation and returned only to the creator.
	// It is never serialized into public arena state.
	HostKey     string
	kicked      map[string]bool
	Rounds      [][]arenaRoundPair
	RoundIndex  int
	PlayedPairs map[string]bool
	Byes        map[string]bool
	Forfeits    []ArenaForfeit
}

// PersistAll snapshots every live arena. Caller must not hold m.mu.
func (m *ArenaManager) PersistAll() error {
	m.mu.RLock()
	arenas := make([]*Arena, 0, len(m.arenas))
	seen := map[string]bool{}
	for _, a := range m.arenas {
		if !seen[a.ID] {
			seen[a.ID] = true
			arenas = append(arenas, a)
		}
	}
	snaps := make([]arenaSnapshot, 0, len(arenas))
	for _, a := range arenas {
		snaps = append(snaps, snapshotArena(a))
	}
	m.mu.RUnlock()
	for _, snap := range snaps {
		if err := m.persistSnapshot(snap); err != nil {
			return err
		}
	}
	return nil
}

// snapshotArena deep-copies every mutable structure. PersistAll and
// RecordResult marshal the snapshot after releasing ArenaManager.mu, so a
// shallow copy would race live arena mutations during JSON encoding
// (MINIPRO-4): concurrent map iteration and map write could crash the
// process. The caller must hold m.mu (or the arena must be unpublished).
func snapshotArena(a *Arena) arenaSnapshot {
	snap := arenaSnapshot{
		ID: a.ID, Code: a.Code, Name: a.Name, Duration: a.Duration,
		StartedAt: a.StartedAt, EndsAt: a.EndsAt, FinishedAt: a.FinishedAt,
		Settings: a.Settings, MaxPlayers: a.MaxPlayers, IsPublic: a.IsPublic,
		Status:          a.Status,
		lastPairingTime: a.lastPairingTime, Format: a.Format, Password: a.Password,
		AllowBerserk: a.AllowBerserk, HostID: a.HostID, HostKey: a.HostKey,
		RoundIndex: a.RoundIndex,
	}
	if a.Players != nil {
		snap.Players = make(map[string]*arenaPlayer, len(a.Players))
		for id, p := range a.Players {
			if p == nil {
				snap.Players[id] = nil
				continue
			}
			cp := *p
			snap.Players[id] = &cp
		}
	}
	if a.Pairings != nil {
		snap.Pairings = make([]*arenaPairing, len(a.Pairings))
		for i, p := range a.Pairings {
			if p == nil {
				continue
			}
			cp := *p
			snap.Pairings[i] = &cp
		}
	}
	if a.kicked != nil {
		snap.kicked = make(map[string]bool, len(a.kicked))
		for k, v := range a.kicked {
			snap.kicked[k] = v
		}
	}
	if a.Rounds != nil {
		snap.Rounds = make([][]arenaRoundPair, len(a.Rounds))
		for i, round := range a.Rounds {
			snap.Rounds[i] = append([]arenaRoundPair(nil), round...)
		}
	}
	if a.PlayedPairs != nil {
		snap.PlayedPairs = make(map[string]bool, len(a.PlayedPairs))
		for k, v := range a.PlayedPairs {
			snap.PlayedPairs[k] = v
		}
	}
	if a.Byes != nil {
		snap.Byes = make(map[string]bool, len(a.Byes))
		for k, v := range a.Byes {
			snap.Byes[k] = v
		}
	}
	if a.Forfeits != nil {
		snap.Forfeits = append([]ArenaForfeit(nil), a.Forfeits...)
	}
	return snap
}

func (m *ArenaManager) persistLocked(a *Arena) {
	if m.store == nil || a == nil {
		return
	}
	snap := snapshotArena(a)
	if err := m.persistSnapshot(snap); err != nil {
		log.Printf("persist tournament %s: %v", a.ID, err)
	}
}

func (m *ArenaManager) persistSnapshot(snap arenaSnapshot) error {
	m.persistMu.Lock()
	defer m.persistMu.Unlock()
	return m.persistSnapshotLocked(m.store, snap)
}

// persistSnapshotLocked writes a previously captured snapshot. The caller must
// hold persistMu and must not hold ArenaManager.mu while the write blocks.
func (m *ArenaManager) persistSnapshotLocked(store storage.Store, snap arenaSnapshot) error {
	if store == nil {
		return nil
	}
	settings, err := json.Marshal(snap.Settings)
	if err != nil {
		return err
	}
	standings, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	return store.PutTournament(storage.TournamentRecord{
		ID: snap.ID, HostID: snap.HostID, Format: snap.Format,
		Settings: string(settings), Status: snap.Status, Standings: string(standings),
		CreatedAt: snap.StartedAt, UpdatedAt: now,
	})
}

// RestoreArena reconstructs an arena from a persisted snapshot.
func (m *ArenaManager) RestoreArena(snap arenaSnapshot) {
	a := &Arena{
		ID: snap.ID, Code: snap.Code, Name: snap.Name, Duration: snap.Duration,
		StartedAt: snap.StartedAt, EndsAt: snap.EndsAt, FinishedAt: snap.FinishedAt,
		Settings: snap.Settings, MaxPlayers: snap.MaxPlayers, IsPublic: snap.IsPublic,
		Players: snap.Players, Pairings: snap.Pairings, Status: snap.Status,
		lastPairingTime: snap.lastPairingTime, Format: snap.Format, Password: snap.Password,
		AllowBerserk: snap.AllowBerserk, HostID: snap.HostID, HostKey: snap.HostKey, kicked: snap.kicked,
		Rounds: snap.Rounds, RoundIndex: snap.RoundIndex, PlayedPairs: snap.PlayedPairs, Byes: snap.Byes,
		Forfeits: snap.Forfeits,
	}
	if a.Players == nil {
		a.Players = make(map[string]*arenaPlayer)
	}
	if a.kicked == nil {
		a.kicked = make(map[string]bool)
	}
	if a.PlayedPairs == nil {
		a.PlayedPairs = make(map[string]bool)
	}
	if a.Byes == nil {
		a.Byes = make(map[string]bool)
	}
	// Rooms are process-local and are not reconstructed from tournament JSON.
	// Abort unfinished pairings without awarding points instead of leaving
	// players permanently stuck on references to nonexistent rooms.
	aborted := false
	completed := make([]*arenaPairing, 0, len(a.Pairings))
	for _, pair := range a.Pairings {
		if pair == nil {
			continue
		}
		if !pair.Finished {
			aborted = true
			continue
		}
		completed = append(completed, pair)
	}
	if aborted {
		a.Pairings = completed
		a.lastPairingTime = time.Time{}
		for _, player := range a.Players {
			if player.Status == "playing" {
				player.Status = "waiting"
			}
		}
		if a.Format == "round_robin" {
			a.RoundIndex = 0
			a.PlayedPairs = make(map[string]bool)
			for _, pair := range completed {
				a.PlayedPairs[pairKey(pair.White, pair.Black)] = true
			}
		}
	}
	m.mu.Lock()
	m.arenas[a.ID] = a
	m.arenas[a.Code] = a
	m.mu.Unlock()
	if aborted {
		m.persistLocked(a)
	}
}

func NewArenaManager(t realtime.Transport, rooms *RoomManager) *ArenaManager {
	return &ArenaManager{
		arenas:    make(map[string]*Arena),
		transport: t,
		rooms:     rooms,
		rng:       rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// verifyArenaPassword accepts hashed passwords and one-time legacy plaintext
// snapshots so existing tournaments remain readable after an upgrade.
func verifyArenaPassword(stored, candidate string) bool {
	if strings.HasPrefix(stored, "pbkdf2-sha256$") {
		return verifyPassword(stored, candidate)
	}
	return subtle.ConstantTimeCompare([]byte(stored), []byte(candidate)) == 1
}

// newHostKey returns a 192-bit server-issued credential. It is handed to the
// creator once and never published in arena state or SSE payloads.
func newHostKey() (string, error) {
	buf := make([]byte, 24)
	if _, err := crand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// authorizeHostLocked accepts only a validated session identity or the
// server-issued host key. A body-supplied hostId is never an authority.
func authorizeHostLocked(a *Arena, identity, hostKey string) bool {
	if a == nil || a.HostID == "" {
		return false
	}
	if identity != "" && identity == a.HostID {
		return true
	}
	return hostKey != "" && hostKey == a.HostKey
}

func (m *ArenaManager) Create(req ArenaRequest) (*Arena, error) {
	if req.MaxPlayers < 4 || req.MaxPlayers > 16 {
		req.MaxPlayers = 8
	}
	if req.DurationMinutes != 15 && req.DurationMinutes != 30 && req.DurationMinutes != 45 {
		req.DurationMinutes = 15
	}
	s := Settings{
		TimeControl: req.TimeControl, BaseSeconds: req.BaseSeconds, IncrementSeconds: req.IncrementSeconds,
		Side: "white", Difficulty: "medium", Variant: req.Variant,
	}
	if s.BaseSeconds == 0 && s.IncrementSeconds == 0 {
		if base, inc, ok := presetSeconds(req.TimeControl); ok {
			s.BaseSeconds, s.IncrementSeconds = base, inc
		} else {
			s.BaseSeconds, s.IncrementSeconds = 180, 0
		}
	}
	if !chess.IsVariantValid(s.Variant) {
		s.Variant = string(chess.VariantStandard)
	} else {
		s.Variant = chess.NormalizeVariant(s.Variant)
	}
	id := realtime.RoomID()
	code := realtime.RoomID()
	for {
		m.mu.RLock()
		_, exists := m.arenas[id]
		m.mu.RUnlock()
		if !exists {
			break
		}
		id = realtime.RoomID()
		code = realtime.RoomID()
	}
	now := time.Now()
	format := req.Format
	if format != "round_robin" && format != "swiss" {
		format = "arena"
	}
	password := ""
	if req.Password != "" {
		hashed, err := hashPassword(req.Password)
		if err != nil {
			return nil, err
		}
		password = hashed
	}
	// ADR-AUTH-001: the host identity comes exclusively from the validated
	// session installed by the HTTP layer, never from the request body.
	hostID := req.HostIdentity
	if hostID == "" {
		// In-process callers (tests, background workers) may omit the trusted
		// identity. The HTTP layer never does: it rejects unauthenticated
		// creation before reaching this method.
		hostID = req.PlayerID
		if hostID == "" {
			hostID = req.HostID
		}
		if hostID == "" {
			hostID = "host-" + realtime.RoomID()
		}
	}
	hostKey, err := newHostKey()
	if err != nil {
		return nil, err
	}
	a := &Arena{
		ID: id, Code: code, Name: req.Name, Duration: time.Duration(req.DurationMinutes) * time.Minute,
		StartedAt: now, EndsAt: now.Add(time.Duration(req.DurationMinutes) * time.Minute),
		Settings: s, MaxPlayers: req.MaxPlayers, IsPublic: req.IsPublic,
		Players: make(map[string]*arenaPlayer), Status: "open",
		Format: format, Password: password, AllowBerserk: req.AllowBerserk,
		HostID: hostID, HostKey: hostKey, kicked: make(map[string]bool), Byes: make(map[string]bool),
	}
	m.mu.Lock()
	m.arenas[id] = a
	m.arenas[code] = a
	m.persistLocked(a)
	m.mu.Unlock()
	return a, nil
}

func (m *ArenaManager) resolve(identifier string) *Arena {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.arenas[identifier]
}

func (m *ArenaManager) Join(identifier, playerID, name string) (*Arena, error) {
	return m.JoinWithPassword(identifier, playerID, name, "")
}

func (m *ArenaManager) JoinWithPassword(identifier, playerID, name, password string) (*Arena, error) {
	return m.joinWithPassword(identifier, playerID, name, password, "", false)
}

// JoinWithSession joins a player through the untrusted HTTP boundary. Existing
// player IDs must prove ownership with a session already bound to that ID;
// the check and insertion share m.mu so a concurrent first join cannot race an
// anonymous rejoin into an identity takeover.
func (m *ArenaManager) JoinWithSession(identifier, playerID, name, password, identity string) (*Arena, error) {
	return m.joinWithPassword(identifier, playerID, name, password, identity, true)
}

func (m *ArenaManager) joinWithPassword(identifier, playerID, name, password, identity string, requireIdentity bool) (*Arena, error) {
	playerID = strings.TrimSpace(playerID)
	identity = strings.TrimSpace(identity)
	if playerID == "" || requireIdentity && identity != "" && identity != playerID {
		return nil, ErrArenaPlayerAuth
	}
	a := m.resolve(identifier)
	if a == nil {
		return nil, errors.New("arena not found")
	}
	if name == "" {
		name = "Guest-" + playerID
	}
	m.mu.Lock()
	if a.kicked[playerID] {
		m.mu.Unlock()
		return nil, errors.New("you were kicked from this tournament")
	}
	hostPasswordBypass := playerID == a.HostID && (!requireIdentity || identity == a.HostID)
	if a.Password != "" && !verifyArenaPassword(a.Password, password) && !hostPasswordBypass {
		m.mu.Unlock()
		return nil, errors.New("invalid tournament password")
	}
	if a.Status != "open" && a.Status != "running" {
		m.mu.Unlock()
		return nil, errors.New("arena has finished")
	}
	if _, exists := a.Players[playerID]; exists {
		if requireIdentity && identity != playerID {
			m.mu.Unlock()
			return nil, ErrArenaPlayerAuth
		}
		m.mu.Unlock()
		return a, nil
	}
	if len(a.Players) >= a.MaxPlayers {
		m.mu.Unlock()
		return nil, errors.New("arena is full")
	}
	a.Players[playerID] = &arenaPlayer{ID: playerID, Name: name, Status: "waiting"}
	if len(a.Players) >= 4 && a.Status == "open" {
		a.Status = "running"
	}
	m.mu.Unlock()
	m.pairIfNeeded(a)
	m.broadcastLeaderboard(a)
	return a, nil
}

// PairingForRoom returns the tournament and pairing that own a room, if any.
func (m *ArenaManager) PairingForRoom(roomID string) (*Arena, *arenaPairing) {
	if roomID == "" {
		return nil, nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, a := range m.arenas {
		for _, p := range a.Pairings {
			if p.RoomID == roomID {
				return a, p
			}
		}
	}
	return nil, nil
}

// ProvisionSeat returns the room credentials for a player seeded into an arena
// pairing. The white player owns the host seat created with the room; the
// black player is seated as guest on first request (idempotent thereafter).
func (m *ArenaManager) ProvisionSeat(arenaID, roomID, playerID string) (clientID, token string, color string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a := m.arenas[arenaID]
	if a == nil {
		return "", "", "", errors.New("arena not found")
	}
	var pair *arenaPairing
	for _, p := range a.Pairings {
		if p.RoomID == roomID {
			pair = p
			break
		}
	}
	if pair == nil {
		return "", "", "", errors.New("pairing not found")
	}
	if playerID != pair.White && playerID != pair.Black {
		return "", "", "", errors.New("not a player in this pairing")
	}
	if playerID == pair.White {
		return pair.WhiteClientID, pair.WhiteToken, "white", nil
	}
	if pair.BlackClientID != "" {
		return pair.BlackClientID, pair.BlackToken, "black", nil
	}
	seat, joinErr := m.rooms.Join(roomID, "arena-"+playerID)
	if joinErr != nil {
		return "", "", "", joinErr
	}
	pair.BlackClientID = seat.ID
	pair.BlackToken = seat.Token
	return seat.ID, seat.Token, "black", nil
}

// UpdateSettings applies host-controlled tournament settings.
func (m *ArenaManager) UpdateSettings(identifier string, req TournamentSettingsRequest) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	a := m.arenas[identifier]
	if a == nil {
		return errors.New("tournament not found")
	}
	// req.HostID is cleared by every HTTP handler; it is only a compatibility
	// path for in-process callers that never parse untrusted JSON.
	identity := req.HostIdentity
	if identity == "" {
		identity = req.HostID
	}
	if !authorizeHostLocked(a, identity, req.HostKey) {
		return ErrArenaUnauthorized
	}
	if req.Name != "" {
		a.Name = req.Name
	}
	if req.Format == "arena" || req.Format == "round_robin" || req.Format == "swiss" {
		a.Format = req.Format
	}
	if req.Password != "" {
		hashed, err := hashPassword(req.Password)
		if err != nil {
			return err
		}
		a.Password = hashed
	}
	if req.AllowBerserk != nil {
		a.AllowBerserk = *req.AllowBerserk
	}
	if req.MaxPlayers >= 4 && req.MaxPlayers <= 16 {
		a.MaxPlayers = req.MaxPlayers
	}
	if req.DurationMin > 0 {
		a.Duration = time.Duration(req.DurationMin) * time.Minute
		a.EndsAt = a.StartedAt.Add(a.Duration)
	}
	if req.BaseSeconds > 0 {
		a.Settings.BaseSeconds = req.BaseSeconds
	}
	if req.IncSeconds >= 0 {
		a.Settings.IncrementSeconds = req.IncSeconds
	}
	if req.Variant != "" && chess.IsVariantValid(req.Variant) {
		a.Settings.Variant = chess.NormalizeVariant(req.Variant)
	}
	m.persistLocked(a)
	return nil
}

// HostAction handles start early, kick and end actions from the host.
func (m *ArenaManager) HostAction(identifier string, req TournamentSettingsRequest) error {
	a := m.resolve(identifier)
	if a == nil {
		return errors.New("tournament not found")
	}
	m.mu.Lock()
	identity := req.HostIdentity
	if identity == "" {
		identity = req.HostID
	}
	if !authorizeHostLocked(a, identity, req.HostKey) {
		m.mu.Unlock()
		return ErrArenaUnauthorized
	}
	switch req.Action {
	case "start":
		a.Status = "running"
		a.EndsAt = time.Now().Add(a.Duration)
	case "end":
		a.Status = "finished"
		a.FinishedAt = time.Now()
		m.broadcastLeaderboardLocked(a)
	case "forfeit":
		if req.Target == "" {
			m.mu.Unlock()
			return errors.New("target player required")
		}
		if a.Players[req.Target] == nil {
			m.mu.Unlock()
			return errors.New("player not in tournament")
		}
		// A forfeit is terminal for that player: repeat requests are ignored
		// so a double-click cannot deduct the result twice.
		already := false
		for _, f := range a.Forfeits {
			if f.PlayerID == req.Target {
				already = true
			}
		}
		if !already {
			a.Forfeits = append(a.Forfeits, ArenaForfeit{
				PlayerID: req.Target, Reason: "forfeit", At: time.Now().UTC(),
			})
			a.Players[req.Target].Score -= 1
			a.Players[req.Target].Status = "forfeited"
			m.broadcastLeaderboardLocked(a)
		}
	case "kick":
		if req.Target == "" {
			m.mu.Unlock()
			return errors.New("target player required")
		}
		delete(a.Players, req.Target)
		if a.kicked == nil {
			a.kicked = make(map[string]bool)
		}
		a.kicked[req.Target] = true
		m.broadcastLeaderboardLocked(a)
	default:
		m.mu.Unlock()
		return errors.New("unknown host action")
	}
	m.persistLocked(a)
	m.mu.Unlock()
	return nil
}

func (m *ArenaManager) Leave(identifier, playerID string) error {
	return m.leave(identifier, playerID, "", false)
}

// LeaveWithIdentity removes a player only after the caller proves the same
// server-issued identity. Leave remains for trusted in-process callers.
func (m *ArenaManager) LeaveWithIdentity(identifier, playerID, identity string) error {
	return m.leave(identifier, playerID, identity, true)
}

func (m *ArenaManager) leave(identifier, playerID, identity string, requireIdentity bool) error {
	a := m.resolve(identifier)
	if a == nil {
		return errors.New("arena not found")
	}
	playerID = strings.TrimSpace(playerID)
	if requireIdentity && (playerID == "" || identity != playerID) {
		return ErrArenaPlayerAuth
	}
	m.mu.Lock()
	delete(a.Players, playerID)
	m.mu.Unlock()
	m.broadcastLeaderboard(a)
	return nil
}

// buildRoundRobinLocked generates a complete single round-robin schedule for
// the current players using the circle method. Already-played pairs are
// omitted so late joiners can be folded into the next cycle fairly.
func (m *ArenaManager) buildRoundRobinLocked(a *Arena) {
	ids := make([]string, 0, len(a.Players))
	for id := range a.Players {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if len(ids) < 2 {
		a.Rounds = nil
		a.RoundIndex = 0
		return
	}
	if len(ids)%2 == 1 {
		ids = append(ids, "")
	}
	if a.PlayedPairs == nil {
		a.PlayedPairs = make(map[string]bool)
	}
	fixed, rotating := ids[0], append([]string(nil), ids[1:]...)
	n := len(rotating) + 1
	rounds := make([][]arenaRoundPair, 0, n-1)
	for round := 0; round < n-1; round++ {
		pairs := make([]arenaRoundPair, 0, n/2)
		for i := 0; i < n/2; i++ {
			left, right := fixed, rotating[n-2-i]
			if i > 0 {
				left = rotating[i-1]
			}
			if left == "" || right == "" || a.PlayedPairs[pairKey(left, right)] {
				continue
			}
			pairs = append(pairs, arenaRoundPair{White: left, Black: right})
		}
		rounds = append(rounds, pairs)
		rotating = append([]string{rotating[len(rotating)-1]}, rotating[:len(rotating)-1]...)
	}
	whiteCount := make(map[string]int, len(ids))
	for r := range rounds {
		for i, pair := range rounds[r] {
			if whiteCount[pair.White] <= whiteCount[pair.Black] {
				whiteCount[pair.White]++
				continue
			}
			rounds[r][i] = arenaRoundPair{White: pair.Black, Black: pair.White}
			whiteCount[pair.Black]++
		}
	}
	a.Rounds = rounds
	a.RoundIndex = 0
}

// scheduleRoundRobinLocked starts the next unplayed round only after every
// previous game has finished, so no player can appear in two live pairings.
func (m *ArenaManager) scheduleRoundRobinLocked(a *Arena) {
	if len(a.Players) < 2 {
		return
	}
	if a.PlayedPairs == nil {
		a.PlayedPairs = make(map[string]bool)
	}
	for _, p := range a.Pairings {
		if !p.Finished {
			return
		}
	}
	if len(a.Rounds) == 0 || a.RoundIndex >= len(a.Rounds) {
		m.buildRoundRobinLocked(a)
	}
	for a.RoundIndex < len(a.Rounds) {
		pairs := a.Rounds[a.RoundIndex]
		a.RoundIndex++
		started := 0
		for _, rp := range pairs {
			key := pairKey(rp.White, rp.Black)
			if a.PlayedPairs[key] {
				continue
			}
			a.PlayedPairs[key] = true
			room, hostID := m.rooms.CreateWithVisibility(a.Settings, chess.White, false)
			room.mu.Lock()
			hostToken := room.Host.Token
			room.mu.Unlock()
			pair := &arenaPairing{
				ID: realtime.RoomID(), White: rp.White, Black: rp.Black, RoomID: room.ID,
				WhiteClientID: hostID, WhiteToken: hostToken,
			}
			a.Pairings = append(a.Pairings, pair)
			if white := a.Players[rp.White]; white != nil {
				white.Status = "playing"
			}
			if black := a.Players[rp.Black]; black != nil {
				black.Status = "playing"
			}
			payload := map[string]any{
				"arenaId": a.ID, "roomId": room.ID, "white": rp.White, "black": rp.Black,
			}
			m.transport.Publish(room.ID, realtime.NewEvent("arena_pairing", room.ID, payload))
			m.transport.Publish("arena:"+a.ID, realtime.NewEvent("arena_pairing", "arena:"+a.ID, payload))
			started++
		}
		if started > 0 {
			return
		}
	}
}

func (m *ArenaManager) pairIfNeeded(a *Arena) {
	if a == nil {
		return
	}
	m.mu.Lock()
	if a.Status != "running" || time.Since(a.lastPairingTime) < 2*time.Second {
		m.mu.Unlock()
		return
	}
	var waiting []*arenaPlayer
	for _, p := range a.Players {
		if p.Status == "waiting" {
			waiting = append(waiting, p)
		}
	}
	if len(waiting) < 2 {
		m.mu.Unlock()
		return
	}
	if a.Format == "round_robin" {
		a.lastPairingTime = time.Now()
		m.scheduleRoundRobinLocked(a)
		m.mu.Unlock()
		m.broadcastLeaderboard(a)
		return
	}
	if a.Format == "swiss" {
		a.lastPairingTime = time.Now()
		m.pairSwissLocked(a, waiting)
		m.mu.Unlock()
		m.broadcastLeaderboard(a)
		return
	}
	m.rng.Shuffle(len(waiting), func(i, j int) { waiting[i], waiting[j] = waiting[j], waiting[i] })
	sort.SliceStable(waiting, func(i, j int) bool {
		return len(waiting[i].LastOpponent) < len(waiting[j].LastOpponent)
	})
	a.lastPairingTime = time.Now()
	for i := 0; i+1 < len(waiting); i += 2 {
		p1, p2 := waiting[i], waiting[i+1]
		// Avoid immediate repeat pairings when an alternative exists.
		if p1.LastOpponent == p2.ID && i+3 < len(waiting) {
			waiting[i+1], waiting[i+2] = waiting[i+2], waiting[i+1]
			p2 = waiting[i+1]
		}
		room, hostID := m.rooms.CreateWithVisibility(a.Settings, chess.White, false)
		room.mu.Lock()
		hostToken := room.Host.Token
		room.mu.Unlock()
		pair := &arenaPairing{
			ID: realtime.RoomID(), White: p1.ID, Black: p2.ID, RoomID: room.ID,
			WhiteClientID: hostID, WhiteToken: hostToken,
		}
		a.Pairings = append(a.Pairings, pair)
		p1.Status, p2.Status = "playing", "playing"
		p1.LastOpponent, p2.LastOpponent = p2.ID, p1.ID
		payload := map[string]any{
			"arenaId": a.ID, "roomId": room.ID, "white": p1.ID, "black": p2.ID,
		}
		m.transport.Publish(room.ID, realtime.NewEvent("arena_pairing", room.ID, payload))
		m.transport.Publish("arena:"+a.ID, realtime.NewEvent("arena_pairing", "arena:"+a.ID, payload))
	}
	m.mu.Unlock()
	m.broadcastLeaderboard(a)
}

func (m *ArenaManager) RecordResult(a *Arena, pair *arenaPairing, winner chess.Color, reason string) {
	m.mu.Lock()
	if pair.Finished {
		m.mu.Unlock()
		return
	}
	white := a.Players[pair.White]
	black := a.Players[pair.Black]
	pair.Finished = true
	pair.Result = "1/2-1/2"
	// Points are decided from the streak carried into this result. A win
	// extends it; a draw or loss resets it. Berserk adds exactly one point on
	// a win, never on a draw or loss.
	if winner == chess.White {
		pair.Result = "1-0"
		if white != nil {
			points := arenaWinPoints
			if white.Streak >= 2 {
				points = arenaFireWinPoints
			}
			if pair.BerserkWhite {
				points++
			}
			white.Score += points
			white.Streak++
		}
		if black != nil {
			black.Streak = 0
		}
	} else if winner == chess.Black {
		pair.Result = "0-1"
		if black != nil {
			points := arenaWinPoints
			if black.Streak >= 2 {
				points = arenaFireWinPoints
			}
			if pair.BerserkBlack {
				points++
			}
			black.Score += points
			black.Streak++
		}
		if white != nil {
			white.Streak = 0
		}
	} else {
		if white != nil {
			if white.Streak >= 2 {
				white.Score += arenaFireDrawPoints
			} else {
				white.Score += arenaDrawPoints
			}
			white.Streak = 0
		}
		if black != nil {
			if black.Streak >= 2 {
				black.Score += arenaFireDrawPoints
			} else {
				black.Score += arenaDrawPoints
			}
			black.Streak = 0
		}
	}
	if white != nil {
		white.GamesPlayed++
		white.Status = "waiting"
	}
	if black != nil {
		black.GamesPlayed++
		black.Status = "waiting"
	}
	// Capture the durable snapshot and the public leaderboard under the arena
	// lock, then release it before fsync or network publication. persistMu is
	// taken before releasing mu so snapshot order always matches write order.
	m.persistMu.Lock()
	store := m.store
	var snap arenaSnapshot
	if store != nil {
		snap = snapshotArena(a)
	}
	state := m.StateLocked(a)
	m.mu.Unlock()
	if store != nil {
		if err := m.persistSnapshotLocked(store, snap); err != nil {
			log.Printf("persist tournament %s: %v", a.ID, err)
		}
	}
	m.persistMu.Unlock()
	if m.transport != nil {
		m.transport.Publish("arena:"+a.ID, realtime.NewEvent("arena_leaderboard", "arena:"+a.ID, state))
	}
}

// recordRoomResult eagerly credits an arena pairing as soon as a room's game
// ends, so an immediate Leave/abort cannot lose the points.
// collectBerserkFlags reads a finished room game's berserk flags without
// holding the arena mutex. The room lock is always taken before Game.mu.
func roomBerserkFlags(room *Room) (white, black bool) {
	if room == nil {
		return false, false
	}
	room.mu.Lock()
	g := room.Game
	room.mu.Unlock()
	if g == nil {
		return false, false
	}
	g.mu.Lock()
	white, black = g.berserkWhite, g.berserkBlack
	g.mu.Unlock()
	return white, black
}

// copyPairBerserk stores the game's flags on the pairing before scoring. It
// never publishes while holding the arena lock.
func (m *ArenaManager) copyPairBerserk(pair *arenaPairing, white, black bool) {
	if pair == nil {
		return
	}
	m.mu.Lock()
	if !pair.Finished {
		pair.BerserkWhite = white
		pair.BerserkBlack = black
	}
	m.mu.Unlock()
}

func (m *ArenaManager) recordRoomResult(roomID string, result chess.Result) {
	m.mu.RLock()
	var targetArena *Arena
	var targetPair *arenaPairing
	for _, a := range m.arenas {
		if a.ID == "" || a.Status == "finished" {
			continue
		}
		for _, p := range a.Pairings {
			if p.RoomID == roomID {
				targetArena, targetPair = a, p
				break
			}
		}
		if targetArena != nil {
			break
		}
	}
	m.mu.RUnlock()
	if targetArena == nil || targetPair == nil {
		return
	}
	whiteBerserk, blackBerserk := false, false
	if room, ok := m.rooms.Get(roomID); ok {
		whiteBerserk, blackBerserk = roomBerserkFlags(room)
	}
	m.copyPairBerserk(targetPair, whiteBerserk, blackBerserk)
	winner := chess.Color(0)
	if result.Over && result.Winner != 0 {
		winner = result.Winner
	}
	m.RecordResult(targetArena, targetPair, winner, "game")
}

func (m *ArenaManager) Tick(now time.Time) {
	m.mu.RLock()
	arenas := make([]*Arena, 0, len(m.arenas)/2)
	seen := map[string]bool{}
	for _, a := range m.arenas {
		if !seen[a.ID] {
			seen[a.ID] = true
			arenas = append(arenas, a)
		}
	}
	m.mu.RUnlock()
	for _, a := range arenas {
		// Pull results from finished pairing rooms. Snapshot the mutable flag
		// under the same lock that protects RecordResult's write.
		type pairingSnapshot struct {
			pair     *arenaPairing
			roomID   string
			finished bool
		}
		m.mu.RLock()
		pairs := make([]pairingSnapshot, 0, len(a.Pairings))
		for _, pair := range a.Pairings {
			pairs = append(pairs, pairingSnapshot{pair: pair, roomID: pair.RoomID, finished: pair.Finished})
		}
		m.mu.RUnlock()
		for _, snap := range pairs {
			if snap.finished {
				continue
			}
			room, ok := m.rooms.Get(snap.roomID)
			if !ok {
				continue
			}
			room.Game.mu.Lock()
			over, winner := room.Game.result.Over, room.Game.result.Winner
			whiteBerserk, blackBerserk := room.Game.berserkWhite, room.Game.berserkBlack
			room.Game.mu.Unlock()
			if over {
				m.copyPairBerserk(snap.pair, whiteBerserk, blackBerserk)
				m.RecordResult(a, snap.pair, winner, "game")
			}
		}
		m.mu.Lock()
		expired := now.After(a.EndsAt)
		if expired && a.Status != "finished" {
			a.Status = "finished"
			a.FinishedAt = now
			m.broadcastLeaderboardLocked(a)
		}
		cleanup := !a.FinishedAt.IsZero() && now.Sub(a.FinishedAt) > arenaGracePeriod
		m.mu.Unlock()
		if cleanup {
			m.Delete(a.ID)
		} else {
			m.pairIfNeeded(a)
		}
	}
}

func (m *ArenaManager) Delete(id string) {
	m.mu.Lock()
	a := m.arenas[id]
	if a == nil {
		m.mu.Unlock()
		return
	}
	delete(m.arenas, a.ID)
	delete(m.arenas, a.Code)
	m.mu.Unlock()
	m.transport.CloseRoom("arena:" + a.ID)
	if m.store != nil {
		if err := m.store.DeleteTournament(a.ID); err != nil {
			log.Printf("delete tournament %s: %v", a.ID, err)
		}
	}
}

func (m *ArenaManager) PublicArenas() []*Arena {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := []*Arena{}
	seen := map[string]bool{}
	for _, a := range m.arenas {
		if !a.IsPublic || seen[a.ID] {
			continue
		}
		seen[a.ID] = true
		out = append(out, a)
	}
	return out
}

func (m *ArenaManager) broadcastLeaderboard(a *Arena) {
	m.mu.Lock()
	m.broadcastLeaderboardLocked(a)
	m.mu.Unlock()
}

func (m *ArenaManager) broadcastLeaderboardLocked(a *Arena) {
	m.transport.Publish("arena:"+a.ID, realtime.NewEvent("arena_leaderboard", "arena:"+a.ID, m.StateLocked(a)))
}

func (m *ArenaManager) StateLocked(a *Arena) ArenaStateJSON {
	pairings := make([]ArenaPairingJSON, 0, len(a.Pairings))
	berserkPlayers := make(map[string]bool, len(a.Players))
	for _, p := range a.Pairings {
		pairings = append(pairings, ArenaPairingJSON{
			ID: p.ID, White: p.White, Black: p.Black, RoomID: p.RoomID,
			Result: p.Result, Finished: p.Finished,
			BerserkWhite: p.BerserkWhite, BerserkBlack: p.BerserkBlack,
		})
		if p.Finished {
			continue
		}
		if p.BerserkWhite {
			berserkPlayers[p.White] = true
		}
		if p.BerserkBlack {
			berserkPlayers[p.Black] = true
		}
	}
	players := make([]ArenaPlayerJSON, 0, len(a.Players))
	for _, p := range a.Players {
		onFire := p.Streak >= 2
		pointsPerWin := arenaWinPoints
		if onFire {
			pointsPerWin = arenaFireWinPoints
		}
		players = append(players, ArenaPlayerJSON{
			ID: p.ID, Name: p.Name, Score: p.Score, Streak: p.Streak,
			Status: p.Status, GamesPlayed: p.GamesPlayed,
			OnFire: onFire, PointsPerWin: pointsPerWin, Berserk: berserkPlayers[p.ID],
		})
	}
	var sb map[string]float64
	var bh map[string]int
	var cross map[string]map[string]string
	if a.Format == "swiss" {
		sb, bh, cross = swissStateExtras(a)
	}
	sort.SliceStable(players, func(i, j int) bool {
		if players[i].Score != players[j].Score {
			return players[i].Score > players[j].Score
		}
		if a.Format == "swiss" {
			if sb[players[i].ID] != sb[players[j].ID] {
				return sb[players[i].ID] > sb[players[j].ID]
			}
			if bh[players[i].ID] != bh[players[j].ID] {
				return bh[players[i].ID] > bh[players[j].ID]
			}
		}
		return players[i].GamesPlayed < players[j].GamesPlayed
	})
	return ArenaStateJSON{
		ID: a.ID, Code: a.Code, Name: a.Name, DurationMin: int(a.Duration / time.Minute),
		EndsAt: a.EndsAt.UnixMilli(), Variant: a.Settings.Variant, Status: a.Status,
		Players: players, Pairings: pairings, Leaderboard: append([]ArenaPlayerJSON(nil), players...),
		Format: a.Format, AllowBerserk: a.AllowBerserk, HasPassword: a.Password != "", HostID: a.HostID,
		SonnebornBerger: sb, Buchholz: bh, Crosstable: cross,
		Forfeits:    append([]ArenaForfeit(nil), a.Forfeits...),
		BaseSeconds: a.Settings.BaseSeconds, IncSeconds: a.Settings.IncrementSeconds,
	}
}

func (m *ArenaManager) State(identifier string) (ArenaStateJSON, bool) {
	a := m.resolve(identifier)
	if a == nil {
		return ArenaStateJSON{}, false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.StateLocked(a), true
}
