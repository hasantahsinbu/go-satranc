package server

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"sync"
	"time"

	"go-satranc/internal/realtime"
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
}

func NewManager() *Manager {
	return NewManagerWithConfig(os.Getenv("TRANSPORT_MODE"), os.Getenv("ABLY_API_KEY"))
}

// NewManagerWithConfig allows tests to force a transport mode and key.
func NewManagerWithConfig(mode, ablyKey string) *Manager {
	mode = realtime.ModeFromEnv(mode)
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
	}
	m.rooms = NewRoomManager(t)
	m.arenas = NewArenaManager(t, m.rooms)
	m.rooms.SetGameOverHook(m.arenas.recordRoomResult)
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
				m.rooms.CleanupExpired(now)
				m.arenas.Tick(now)
				globalChatLimiter.sweep(now)
				m.CleanupGames(now, 30*time.Minute)
			case <-done:
				return
			}
		}
	}()
	return func() { once.Do(func() { close(done) }) }
}

// CleanupGames evicts finished single-player games so m.games cannot grow
// without bound over the lifetime of the process.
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

func (m *Manager) Rooms() *RoomManager           { return m.rooms }
func (m *Manager) Arenas() *ArenaManager         { return m.arenas }
func (m *Manager) Transport() realtime.Transport { return m.transport }
func (m *Manager) Mode() string                  { return m.mode }
func (m *Manager) AblyKeyConfigured() bool       { return m.ablyKey != "" }
