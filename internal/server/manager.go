package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/ai/cluster"
	"go-satranc/internal/chess"
	"go-satranc/internal/lan"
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
	battles   *BattleManager
	simuls    *SimulManager
	fairplay  *FairPlayService
	tv        *TVService
	reviewsMu sync.Mutex
	reviews   map[string]*reviewJob
	reviewsWG sync.WaitGroup
	// writeMu serialises multi-step read-modify-write cycles against the
	// store that FileStore's whole-record Put cannot make atomic alone
	// (MINIPRO-7): puzzle-progress results, SM-2 review submissions and
	// version-checked repertoire/analysis saves. Without it, concurrent
	// handlers each read the same snapshot and the last Put silently wins,
	// losing solves, attempts and version increments. Single-process by
	// design (the file store admits one writer process); services with
	// their own lock (league, quests, ratings) keep using theirs.
	writeMu sync.Mutex
	// generatedSlots bounds post-review puzzle generation to two jobs.
	generatedSlots chan struct{}
	generatedMu    sync.Mutex
	league         *LeagueService
	quests         *QuestService
	lan            *lan.Service
	cluster        *cluster.Master
	// shutdownCtx is set once by APIHandler at handler construction
	// (before the server starts serving) and read by SSE stream handlers
	// so they exit on server shutdown instead of leaning on http.Server
	// force-close (MINIPRO-4). Nil in tests that build handlers without
	// a server context.
	shutdownCtx context.Context
}

func NewManager() *Manager {
	return NewManagerWithConfig(os.Getenv("TRANSPORT_MODE"), os.Getenv("ABLY_API_KEY"))
}

// NewManagerWithConfig allows tests to force a transport mode and key.
func NewManagerWithConfig(mode, ablyKey string) *Manager {
	mode = realtime.ModeFromEnv(mode)
	if path := strings.TrimSpace(os.Getenv("GO_SATRANC_BOOK")); path != "" {
		if err := ai.SetOpeningBook(path); err != nil {
			// Optional external book failure must never prevent startup; the
			// package falls back to the embedded book.
			log.Printf("opening book %q: %v; using embedded fallback", path, err)
		}
	}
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
		games:          make(map[string]*Game),
		transport:      t,
		mode:           mode,
		ablyKey:        ablyKey,
		match:          NewMatchmakingService(),
		metrics:        NewMetrics(),
		reviews:        make(map[string]*reviewJob),
		generatedSlots: make(chan struct{}, 2),
	}
	m.league = NewLeagueService()
	m.quests = NewQuestService(m.league)
	m.rush = NewRushService(m)
	m.battles = NewBattleManager(m)
	m.simuls = NewSimulManager(m)
	m.fairplay = NewFairPlayService(m)
	m.rooms = NewRoomManager(t)
	m.rematch = NewRematchService(m.rooms)
	m.arenas = NewArenaManager(t, m.rooms)
	m.rooms.SetGameOverHook(func(room *Room, result chess.Result) {
		m.recordProgressForRoom(room, result)
		m.arenas.recordRoomResult(room.ID, result)
		// Result consumers must observe the colors used by the game that just
		// ended; rematch/series transitions rotate them for the next game.
		// hostColor reads Host.Color, which Leave/rematch write under
		// room.mu, so snapshot it under the lock (MINIPRO-4).
		room.mu.Lock()
		hostIsWhite := hostColor(room) == "w"
		room.mu.Unlock()
		m.ratings.RecordRoomResult(room, result)
		m.rematch.RecordResult(room.ID, chess.ResultString(result), hostIsWhite)
		m.recordSeriesResult(room, result)
	})
	m.tv = newTVService(m)
	return m
}

func (m *Manager) Create(s Settings) (*Game, string) {
	b := make([]byte, 12)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		// Game IDs are owner capabilities; never fall back to time-derived
		// bytes (MINIPRO-8).
		panic("server: crypto/rand failure in game ID generation: " + err.Error())
	}
	id := hex.EncodeToString(b)
	g := newGame(id, s)
	g.store = m.store
	m.mu.Lock()
	m.games[id] = g
	m.mu.Unlock()
	g.mu.Lock()
	g.persistTransitionLocked()
	g.mu.Unlock()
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
	g.persistTransitionLocked()
	g.mu.Unlock()
	return true
}

// RunRoomJanitor periodically removes expired rooms. It blocks and should be
// started in a goroutine; Stop() closes it when the process exits.
func (m *Manager) RunRoomJanitor(interval time.Duration) func() {
	done := make(chan struct{})
	stopped := make(chan struct{})
	var once sync.Once
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				now := time.Now()
				m.arenas.Tick(now)
				m.rooms.CleanupExpired(now)
				m.match.Sweep(now)
				globalChatLimiter.sweep(now)
				m.CleanupGames(now, 30*time.Minute)
			case <-done:
				return
			}
		}
	}()
	return func() {
		once.Do(func() { close(done) })
		<-stopped
	}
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
	var firstErr error
	for _, rec := range records {
		var snap arenaSnapshot
		if err := json.Unmarshal([]byte(rec.Standings), &snap); err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("restore arena %s: %w", rec.ID, err)
			}
			continue
		}
		m.arenas.RestoreArena(snap)
	}
	return firstErr
}

// RestoreGames reloads and validates every persisted game. Corrupt records are
// reported rather than replaced with a different position or silently cut to a
// valid prefix; independent valid records are still restored.
func (m *Manager) RestoreGames() error {
	if m.store == nil {
		return nil
	}
	records, err := m.store.ListGames()
	if err != nil {
		return err
	}
	var firstErr error
	for _, rec := range records {
		g, err := restoreGameRecord(rec, m.store)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		m.mu.Lock()
		m.games[rec.ID] = g
		m.mu.Unlock()
	}
	return firstErr
}

func restoreGameRecord(rec storage.GameRecord, store storage.Store) (*Game, error) {
	var snap gameSnapshot
	if err := json.Unmarshal([]byte(rec.SnapshotJSON), &snap); err != nil {
		return nil, fmt.Errorf("restore game %s: invalid snapshot: %w", rec.ID, err)
	}
	if err := chess.ValidateFEN(snap.InitialFEN); err != nil {
		return nil, fmt.Errorf("restore game %s: invalid initial FEN: %w", rec.ID, err)
	}
	initial, err := chess.FromFEN(snap.InitialFEN)
	if err != nil {
		return nil, fmt.Errorf("restore game %s: invalid initial FEN: %w", rec.ID, err)
	}
	variant := chess.NormalizeVariant(snap.Settings.Variant)
	if variant != string(chess.VariantStandard) && chess.NormalizeVariant(initial.Variant) == string(chess.VariantStandard) {
		initial.Variant = variant
		initial.Hash = initial.ComputeHash()
	}
	if len(snap.Moves) != len(snap.SAN) {
		return nil, fmt.Errorf("restore game %s: %d moves have %d SAN records", rec.ID, len(snap.Moves), len(snap.SAN))
	}
	pos := initial.Clone()
	hashes := map[uint64]int{pos.Hash: 1}
	history := make([]chess.Move, 0, len(snap.Moves))
	undos := make([]chess.Undo, 0, len(snap.Moves))
	sans := make([]string, 0, len(snap.SAN))
	for i, mv := range snap.Moves {
		legal := false
		for _, candidate := range chess.GenerateLegalMoves(&pos) {
			if candidate == mv {
				legal = true
				break
			}
		}
		if !legal {
			return nil, fmt.Errorf("restore game %s: illegal move at ply %d", rec.ID, i+1)
		}
		san := chess.MoveToSAN(&pos, mv)
		if snap.SAN[i] != san {
			return nil, fmt.Errorf("restore game %s: SAN mismatch at ply %d", rec.ID, i+1)
		}
		sans = append(sans, san)
		undos = append(undos, chess.MakeMove(&pos, mv))
		history = append(history, mv)
		hashes[pos.Hash]++
	}
	now := time.Now()
	created := snap.CreatedAt
	if created.IsZero() {
		created = rec.CreatedAt
	}
	if created.IsZero() {
		created = now
	}
	if snap.Settings.Persona == "" {
		snap.Settings.Persona = ai.PersonaBalanced
	}
	clock := snap.Clock
	clock.LastTick = now
	clock.Active = pos.STM
	clock.Running = clock.Running && clock.Base > 0 && !snap.Result.Over
	g := &Game{
		ID: rec.ID, Settings: snap.Settings, pos: pos, initialFEN: initial.FEN(),
		history: history, undos: undos, san: sans, hashes: hashes,
		clock: clock, playerColor: snap.PlayerColor, level: engineProfile(snap.Settings.Difficulty, snap.Settings.Persona, rec.ID),
		evalCache: make(map[uint64]ai.Evaluation), result: snap.Result,
		claimableReason: snap.ClaimableReason, createdAt: created,
		ownerID: snap.OwnerID, whiteID: snap.WhiteID, blackID: snap.BlackID, multiplayer: snap.Multiplayer,
		moveTimes: append([]int64(nil), snap.MoveTimesMs...), tabBlurs: snap.TabBlurs,
		hiddenMs: snap.HiddenMs, focusReturns: snap.FocusReturns,
		berserkWhite: snap.BerserkWhite, berserkBlack: snap.BerserkBlack,
		berserkBonusW: snap.BerserkBonusW, berserkBonusB: snap.BerserkBonusB,
		tournamentID: snap.TournamentID, bestOf: snap.BestOf,
		seriesWhite: snap.SeriesWhite, seriesBlack: snap.SeriesBlack,
		seriesDraws: snap.SeriesDraws, seriesGame: snap.SeriesGame,
		store: store, LastActivityAt: now, clockSource: realClockSource{},
	}
	if g.playerColor != chess.Black {
		g.playerColor = chess.White
	}
	if !g.multiplayer && g.whiteID == "" && g.blackID == "" {
		g.setOwnerLocked(g.ownerID)
	}
	g.syncClock(now)
	if !g.result.Over {
		g.checkGameEnd()
	}
	return g, nil
}

// recordProgressForRoom awards authoritative quest/league progress for a
// finished room game. It copies identities under the room lock and does all
// persistence after releasing it.
func (m *Manager) recordProgressForRoom(room *Room, result chess.Result) {
	if room == nil || !result.Over {
		return
	}
	room.mu.Lock()
	hostID, guestID := "", ""
	if room.Host != nil {
		hostID = room.Host.Identity
	}
	if room.Guest != nil {
		guestID = room.Guest.Identity
	}
	hc := chess.White
	if hostColor(room) == "b" {
		hc = chess.Black
	}
	_, rated := ratedVariantFor(room.Settings.Variant)
	if room.Settings.Unrated {
		rated = false
	}
	room.mu.Unlock()
	m.recordAccountProgress(hostID, hc, result, guestID, rated)
	if guestID != "" {
		m.recordAccountProgress(guestID, hc.Opponent(), result, hostID, rated)
	}
}

func (m *Manager) recordAccountProgress(userID string, color chess.Color, result chess.Result, opponent string, rated bool) {
	if userID == "" || m.store == nil {
		return
	}
	if u, ok, _ := m.store.GetUser(userID); !ok || u.ID == "" {
		return // guests do not enter league/quest rankings
	}
	if m.quests != nil {
		m.quests.RecordEvent(userID, "games", 1)
		if result.Winner == color {
			m.quests.RecordEvent(userID, "wins", 1)
			if result.Reason == "checkmate" {
				m.quests.RecordEvent(userID, "mates", 1)
			}
		}
	}
	if rated && m.league != nil {
		outcome := "loss"
		if result.Winner == color {
			outcome = "win"
		} else if result.Winner == 0 {
			outcome = "draw"
		}
		_ = m.league.RecordRatedGame(userID, opponent, outcome)
	}
}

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
	syncRoomGamePlayersLocked(room)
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

// CleanupGames aborts and evicts stale single-player games, whether finished or
// abandoned in progress, so m.games and engine work cannot grow without bound.
func (m *Manager) CleanupGames(now time.Time, ttl time.Duration) int {
	// Phase 1: snapshot candidates under a short manager lock. Cleanup must
	// never hold Manager.mu while locking each Game and fsyncing a durable
	// transition: a slow disk used to block every game creation and lookup.
	m.mu.RLock()
	candidates := make([]*Game, 0, len(m.games))
	for _, g := range m.games {
		candidates = append(candidates, g)
	}
	m.mu.RUnlock()
	removed := make([]*Game, 0)
	for _, g := range candidates {
		g.mu.Lock()
		expired := ttl > 0 && now.Sub(g.LastActivityAt) > ttl
		if expired {
			if !g.result.Over {
				g.abort()
			}
			g.persistTransitionLocked()
			removed = append(removed, g)
		}
		g.mu.Unlock()
	}
	// Phase 2: remove only identities that are still the same map entry. The
	// game may have been replaced or already evicted while persistence ran.
	if len(removed) == 0 {
		return 0
	}
	count := 0
	m.mu.Lock()
	for _, g := range removed {
		if current, ok := m.games[g.ID]; ok && current == g {
			delete(m.games, g.ID)
			count++
		}
	}
	m.mu.Unlock()
	return count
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
	if m.tv != nil {
		m.tv.Close()
	}
	// Join the Ably REST mirror goroutine (if this transport has one) so
	// shutdown leaves no goroutine behind (MINIPRO-4). The internal hub
	// has no goroutine and does not implement Close.
	if closer, ok := m.transport.(interface{ Close() }); ok {
		closer.Close()
	}
	m.reviewsMu.Lock()
	for _, job := range m.reviews {
		if job != nil && job.cancel != nil {
			job.cancel()
		}
	}
	m.reviewsMu.Unlock()
	m.reviewsWG.Wait()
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

// streamContext returns the server shutdown context for SSE handlers,
// or Background when no server context was supplied at construction.
func (m *Manager) streamContext() context.Context {
	if m != nil && m.shutdownCtx != nil {
		return m.shutdownCtx
	}
	return context.Background()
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

func (m *Manager) RoomCount() int                    { return m.rooms.Count() }
func (m *Manager) ArenaCount() int                   { return m.arenas.Count() }
func (m *Manager) Store() storage.Store              { return m.store }
func (m *Manager) Rush() *RushService                { return m.rush }
func (m *Manager) Rematch() *RematchService          { return m.rematch }
func (m *Manager) Battles() *BattleManager           { return m.battles }
func (m *Manager) Simuls() *SimulManager             { return m.simuls }
func (m *Manager) FairPlay() *FairPlayService        { return m.fairplay }
func (m *Manager) TV() *TVService                    { return m.tv }
func (m *Manager) League() *LeagueService            { return m.league }
func (m *Manager) Quests() *QuestService             { return m.quests }
func (m *Manager) SetLAN(svc *lan.Service)           { m.lan = svc }
func (m *Manager) LAN() *lan.Service                 { return m.lan }
func (m *Manager) SetCluster(master *cluster.Master) { m.cluster = master }
func (m *Manager) Cluster() *cluster.Master          { return m.cluster }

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
		m.rooms.SetStore(store)
		m.arenas.SetStore(store)
		if repo, ok := store.(LeagueRepository); ok {
			m.league.SetRepository(repo)
		}
		if repo, ok := store.(QuestRepository); ok {
			m.quests.SetRepository(repo)
		}
	}
}
