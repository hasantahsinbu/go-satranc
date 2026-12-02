package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"os"
	"sync"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
	"go-satranc/internal/matchmaking"
	"go-satranc/internal/realtime"
	"go-satranc/internal/storage"
)

// Manager owns all live games and multiplayer rooms, keyed by opaque IDs.
type Manager struct {
	mu        sync.RWMutex
	games     map[string]*Game
	rooms     *RoomManager
	arenas    *ArenaManager
	transport realtime.Transport
	mode      string
	ablyKey   string
	store     storage.Store
	sessions  *SessionManager
	accounts  *AccountService
	ratings   *RatingService
	match     *MatchmakingService
	metrics   *Metrics
	rush      *RushService
	rematch   *RematchService
}

func NewManager() *Manager {
	return NewManagerWithConfig(os.Getenv("TRANSPORT_MODE"), os.Getenv("ABLY_API_KEY"))
}

// NewManagerWithConfig allows tests to force a transport mode and key.
func NewManagerWithConfig(mode, ablyKey string) *Manager {
	mode = realtime.ModeFromEnv(mode)
	if mode == realtime.ModeAbly && ablyKey == "" {
		// Fail closed: never mirror to an external provider without a key.
		mode = realtime.ModeInternal
	}
	var t realtime.Transport
	if mode == realtime.ModeAbly {
		t = realtime.NewAbly(ablyKey)
	} else {
		t = realtime.NewHub()
	}
	m := &Manager{
		games:     make(map[string]*Game),
		transport: t,
		mode:      mode,
		ablyKey:   ablyKey,
		match:     NewMatchmakingService(),
		metrics:   NewMetrics(),
	}
	m.rush = NewRushService(m)
	m.rooms = NewRoomManager(t)
	m.rematch = NewRematchService(m.rooms)
	m.arenas = NewArenaManager(t, m.rooms)
	m.rooms.SetGameOverHook(func(room *Room, result chess.Result) {
		m.arenas.recordRoomResult(room.ID, result)
		// Ratings must observe the colors used by the game that just ended;
		// recordSeriesResult rotates those colors for the next game.
		m.ratings.RecordRoomResult(room, result)
		m.recordSeriesResult(room, result)
	})
	return m
}

func (m *Manager) Create(s Settings) (*Game, string) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		for i := range b {
			b[i] = byte(time.Now().UnixNano() >> (i * 8))
		}
	}
	id := hex.EncodeToString(b)
	g := newGame(id, s)
	g.store = m.store
	m.mu.Lock()
	m.games[id] = g
	m.mu.Unlock()
	return g, id
}

func (m *Manager) Get(id string) (*Game, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	g, ok := m.games[id]
	return g, ok
}

// Abort freezes both clocks of a single-player game when the player returns
// to the menu instead of finishing the game.
func (m *Manager) Abort(id string) bool {
	g, ok := m.Get(id)
	if !ok {
		return false
	}
	g.mu.Lock()
	g.abort()
	g.mu.Unlock()
	return true
}

// RunRoomJanitor periodically removes expired rooms. It blocks and should be
// started in a goroutine; Stop() closes it when the process exits.
func (m *Manager) RunRoomJanitor(interval time.Duration) func() {
	done := make(chan struct{})
	var once sync.Once
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				now := time.Now()
				m.arenas.Tick(now)
				m.rooms.CleanupExpired(now)
				globalChatLimiter.sweep(now)
				m.CleanupGames(now, 30*time.Minute)
			case <-done:
				return
			}
		}
	}()
	return func() { once.Do(func() { close(done) }) }
}

// RestoreArenas reloads persisted tournaments and standings.
func (m *Manager) RestoreArenas() error {
	if m.store == nil {
		return nil
	}
	records, err := m.store.ListTournaments()
	if err != nil {
		return err
	}
	for _, rec := range records {
		var snap arenaSnapshot
		if json.Unmarshal([]byte(rec.Standings), &snap) != nil {
			continue
		}
		m.arenas.RestoreArena(snap)
	}
	return nil
}

// RestoreGames reloads persisted games and their event streams.
func (m *Manager) RestoreGames() error {
	if m.store == nil {
		return nil
	}
	records, err := m.store.ListGames()
	if err != nil {
		return err
	}
	for _, rec := range records {
		var snap gameSnapshot
		if json.Unmarshal([]byte(rec.SnapshotJSON), &snap) != nil {
			continue
		}
		pos, err := chess.FromFEN(snap.InitialFEN)
		if err != nil {
			pos = chess.NewGame()
		}
		hashes := map[uint64]int{pos.Hash: 1}
		history := []chess.Move{}
		for _, mv := range snap.Moves {
			legal := false
			for _, candidate := range chess.GenerateLegalMoves(&pos) {
				if candidate == mv {
					legal = true
					break
				}
			}
			if !legal {
				break
			}
			chess.MakeMove(&pos, mv)
			hashes[pos.Hash]++
			history = append(history, mv)
		}
		g := &Game{
			ID: rec.ID, Settings: snap.Settings, pos: pos, initialFEN: snap.InitialFEN,
			history: history, san: append([]string(nil), snap.SAN...), hashes: hashes,
			clock: snap.Clock, playerColor: snap.PlayerColor, level: ai.GetLevel(snap.Settings.Difficulty),
			evalCache: make(map[uint64]ai.Evaluation), result: snap.Result,
			berserkWhite: snap.BerserkWhite, berserkBlack: snap.BerserkBlack,
			store: m.store, LastActivityAt: time.Now(),
		}
		m.mu.Lock()
		m.games[rec.ID] = g
		m.mu.Unlock()
	}
	return nil
}

// CleanupGames evicts finished single-player games so m.games cannot grow
// without bound over the lifetime of the process.
// recordSeriesResult updates a best-of series when a game finishes and starts
// the next game with swapped colors until the target number of wins is reached.
func (m *Manager) recordSeriesResult(room *Room, result chess.Result) {
	notify := false
	room.mu.Lock()
	defer func() {
		room.mu.Unlock()
		if notify {
			m.rooms.Broadcast(room, "series_next")
		}
	}()
	if room.bestOf <= 1 {
		return
	}
	if result.Winner == chess.White {
		room.seriesWhite++
	} else if result.Winner == chess.Black {
		room.seriesBlack++
	} else {
		room.seriesDraws++
	}
	target := room.bestOf/2 + 1
	if room.seriesWhite >= target || room.seriesBlack >= target {
		room.seriesGame++
		return
	}
	room.seriesGame++
	settings := room.Settings
	swapped := room.seriesHost.Opponent()
	room.seriesHost = swapped
	if room.Host != nil {
		room.Host.Color = swapped
	}
	if room.Guest != nil {
		room.Guest.Color = swapped.Opponent()
	}
	g := room.Game
	g.mu.Lock()
	g.reset(settings)
	g.multiplayer = true
	g.playerColor = swapped
	g.bestOf = room.bestOf
	g.seriesWhite = room.seriesWhite
	g.seriesBlack = room.seriesBlack
	g.seriesDraws = room.seriesDraws
	g.seriesGame = room.seriesGame
	g.resumeClock()
	g.mu.Unlock()
	room.Started = true
	room.DrawOfferedBy = chess.Color(0)
	room.FinishedAt = time.Time{}
	room.Created = time.Now()
	room.Version++
	notify = true
}

func (m *Manager) CleanupGames(now time.Time, ttl time.Duration) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	removed := 0
	for id, g := range m.games {
		g.mu.Lock()
		expired := g.result.Over && now.Sub(g.LastActivityAt) > ttl
		g.mu.Unlock()
		if expired {
			delete(m.games, id)
			removed++
		}
	}
	return removed
}

// TickClocks charges elapsed time to every active game and room so timeouts
// are enforced even when no client is polling.
func (m *Manager) TickClocks(now time.Time) {
	m.mu.RLock()
	games := make([]*Game, 0, len(m.games))
	for _, g := range m.games {
		games = append(games, g)
	}
	m.mu.RUnlock()
	for _, g := range games {
		g.mu.Lock()
		g.syncClock(now)
		g.mu.Unlock()
	}
	m.rooms.TickClocks(now)
}

func (m *Manager) Rooms() *RoomManager   { return m.rooms }
func (m *Manager) Arenas() *ArenaManager { return m.arenas }

// Flush writes every live game and arena to the durable store. It is called
// during graceful shutdown so no in-memory state is lost on exit.
// CancelAISearches stops in-flight engine and evaluation work for every game
// before shutdown. The generation check in the callbacks already suppresses
// stale results; cancelling also releases the goroutines promptly.
func (m *Manager) CancelAISearches() {
	m.mu.RLock()
	games := make([]*Game, 0, len(m.games))
	for _, g := range m.games {
		games = append(games, g)
	}
	m.mu.RUnlock()
	for _, g := range games {
		g.mu.Lock()
		if g.aiCancel != nil {
			g.aiCancel()
			g.aiCancel = nil
		}
		if g.evalCancel != nil {
			g.evalCancel()
			g.evalCancel = nil
		}
		g.evalPending = false
		g.gen++
		g.mu.Unlock()
	}
}

func (m *Manager) Flush() error {
	m.mu.RLock()
	games := make([]*Game, 0, len(m.games))
	for _, g := range m.games {
		games = append(games, g)
	}
	m.mu.RUnlock()
	var firstErr error
	for _, g := range games {
		g.mu.Lock()
		err := g.persistLocked()
		g.mu.Unlock()
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if err := m.arenas.PersistAll(); err != nil && firstErr == nil {
		firstErr = err
	}
	// A shutdown flush also compacts the event log when the store supports it,
	// keeping the durable footprint bounded without losing acknowledged writes.
	if compactor, ok := m.store.(interface{ Compact() error }); ok {
		if err := compactor.Compact(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (m *Manager) Transport() realtime.Transport    { return m.transport }
func (m *Manager) Mode() string                     { return m.mode }
func (m *Manager) AblyKeyConfigured() bool          { return m.ablyKey != "" }
func (m *Manager) Sessions() *SessionManager        { return m.sessions }
func (m *Manager) Accounts() *AccountService        { return m.accounts }
func (m *Manager) Ratings() *RatingService          { return m.ratings }
func (m *Manager) Matchmaking() *MatchmakingService { return m.match }
func (m *Manager) MatchQueue() *matchmaking.Queue   { return m.match.queue }
func (m *Manager) Metrics() *Metrics                { return m.metrics }

func (m *Manager) GameCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.games)
}

func (m *Manager) RoomCount() int           { return m.rooms.Count() }
func (m *Manager) ArenaCount() int          { return m.arenas.Count() }
func (m *Manager) Store() storage.Store     { return m.store }
func (m *Manager) Rush() *RushService       { return m.rush }
func (m *Manager) Rematch() *RematchService { return m.rematch }

func (m *Manager) SetStore(store storage.Store) {
	m.store = store
	if store != nil {
		m.sessions = NewSessionManager(store)
		m.accounts = NewAccountService(store, m.sessions)
		m.ratings = NewRatingService(store)
		if err := m.rush.Restore(); err != nil {
			log.Printf("rush restore: %v", err)
		}
		m.rooms.SetSessionManager(m.sessions)
		m.arenas.SetStore(store)
	}
}
