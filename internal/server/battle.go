package server

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"math/big"
	"sort"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
	"go-satranc/internal/realtime"
)

const (
	BattleMaxActive       = 256
	BattleDefaultDuration = 180
	BattleMaxPuzzles      = 30
	BattleStrikeLimit     = 2
)

type battleSeat struct {
	ID      string
	Token   string
	Name    string
	Score   int
	Strikes int
	Streak  int
	Correct int
	Wrong   int
	Index   int
	Ready   bool
}

type PuzzleBattle struct {
	mu           sync.Mutex
	ID           string
	Host         *battleSeat
	Guest        *battleSeat
	Sequence     []string
	Status       string // waiting | playing | finished
	Duration     int
	StartedAt    time.Time
	EndsAt       time.Time
	FinishedAt   time.Time
	CreatedAt    time.Time
	Variant      string
	LastActivity time.Time
}

type BattleManager struct {
	mu      sync.RWMutex
	battles map[string]*PuzzleBattle
	manager *Manager
}

func NewBattleManager(m *Manager) *BattleManager {
	return &BattleManager{battles: make(map[string]*PuzzleBattle), manager: m}
}

func (m *BattleManager) Count() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.battles)
}

func (m *BattleManager) Get(id string) (*PuzzleBattle, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	b, ok := m.battles[id]
	return b, ok
}

func randomToken(bytes int) string {
	b := make([]byte, bytes)
	// io.ReadFull(rand.Reader) instead of rand.Read: since Go 1.26 rand.Read
	// throws (unrecoverable) on failure; ReadFull surfaces the error so the
	// fail-closed panic below is what actually runs (MINIPRO-8).
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		// Never degrade to a predictable time-based credential (battle ids,
		// host tokens, OAuth state): fail closed (MINIPRO-8).
		panic("server: crypto/rand failure in randomToken: " + err.Error())
	}
	return hex.EncodeToString(b)
}

func battleSeed(id string) int64 {
	var h uint64 = 1469598103934665603
	for i := 0; i < len(id); i++ {
		h ^= uint64(id[i])
		h *= 1099511628211
	}
	return int64(h & 0x7fffffffffffffff)
}

// battleSequence builds the immutable puzzle list both seats receive. It is
// sorted first so map/iteration order can never influence the match.
func battleSequence(seed int64) []string {
	ids := make([]string, 0, len(ai.Puzzles))
	for _, p := range ai.Puzzles {
		if _, ok := ai.PuzzleByID(p.ID); ok {
			ids = append(ids, p.ID)
		}
	}
	sort.Strings(ids)
	r := newSeededRand(seed)
	for i := len(ids) - 1; i > 0; i-- {
		j := int(r.Int63n(int64(i + 1)))
		ids[i], ids[j] = ids[j], ids[i]
	}
	if len(ids) > BattleMaxPuzzles {
		ids = ids[:BattleMaxPuzzles]
	}
	return ids
}

// small deterministic xorshift avoids importing math/rand state into shared
// production RNGs while remaining reproducible for tests.
type seededRand struct{ state uint64 }

func newSeededRand(seed int64) *seededRand {
	s := uint64(seed) // #nosec G115 -- callers pass battleSeed() output masked to <2^63, conversion is identity
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &seededRand{state: s}
}

func (r *seededRand) Int63n(n int64) int64 {
	if n <= 0 {
		return 0
	}
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return int64(x % uint64(n)) // #nosec G115 -- remainder is < n <= MaxInt64 by the guard above, conversion cannot overflow
}

func (m *BattleManager) Create(variant string, duration int) (id string, hostToken string, battle *PuzzleBattle) {
	if duration <= 0 || duration > 600 {
		duration = BattleDefaultDuration
	}
	if variant == "" || !chess.IsVariantValid(variant) {
		variant = string(chess.VariantStandard)
	} else {
		variant = chess.NormalizeVariant(variant)
	}
	id = randomToken(12)
	hostToken = randomToken(18)
	now := time.Now()
	b := &PuzzleBattle{
		ID: id, Host: &battleSeat{ID: "host-" + id[:8], Token: hostToken, Name: "Ev Sahibi"},
		Sequence: battleSequence(battleSeed(id)), Status: "waiting", Duration: duration,
		CreatedAt: now, LastActivity: now, Variant: variant,
	}
	m.mu.Lock()
	for len(m.battles) >= BattleMaxActive {
		oldestID := ""
		var oldest time.Time
		for bid, existing := range m.battles {
			at := existing.CreatedAt
			if oldestID == "" || at.Before(oldest) {
				oldestID, oldest = bid, at
			}
		}
		if oldestID == "" {
			break
		}
		delete(m.battles, oldestID)
	}
	m.battles[id] = b
	m.mu.Unlock()
	return id, hostToken, b
}

func (m *BattleManager) Join(id, name string) (*PuzzleBattle, *battleSeat, error) {
	b, ok := m.Get(id)
	if !ok {
		return nil, nil, errors.New("battle not found")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.Guest != nil {
		return nil, nil, errors.New("battle is full")
	}
	if b.Status == "finished" {
		return nil, nil, errors.New("battle is finished")
	}
	if strings.TrimSpace(name) == "" {
		name = "Rakip"
	}
	guest := &battleSeat{ID: "guest-" + id[:8], Token: randomToken(18), Name: strings.TrimSpace(name)}
	b.Guest = guest
	b.LastActivity = time.Now()
	return b, guest, nil
}

func (m *BattleManager) Start(id, token string) error {
	b, ok := m.Get(id)
	if !ok {
		return errors.New("battle not found")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if battleSeatByToken(b, token) == nil {
		return errors.New("seat token required")
	}
	if b.Guest == nil {
		return errors.New("waiting for opponent")
	}
	if b.Status != "waiting" {
		return errors.New("battle already started")
	}
	b.Status = "playing"
	b.StartedAt = time.Now()
	b.EndsAt = b.StartedAt.Add(time.Duration(b.Duration) * time.Second)
	b.LastActivity = time.Now()
	return nil
}

func battleSeatByToken(b *PuzzleBattle, token string) *battleSeat {
	if b.Host != nil && b.Host.Token == token {
		return b.Host
	}
	if b.Guest != nil && b.Guest.Token == token {
		return b.Guest
	}
	return nil
}

func (m *BattleManager) Answer(id, token, puzzleID, fen, from, to, promo string) (BattleAnswerResult, error) {
	b, ok := m.Get(id)
	if !ok {
		return BattleAnswerResult{}, errors.New("battle not found")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	seat := battleSeatByToken(b, token)
	if seat == nil {
		return BattleAnswerResult{}, errors.New("seat token required")
	}
	if b.Status != "playing" {
		return BattleAnswerResult{}, errors.New("battle is not playing")
	}
	if time.Now().After(b.EndsAt) {
		b.Status = "finished"
		b.FinishedAt = time.Now()
		return BattleAnswerResult{}, errors.New("battle time is over")
	}
	if seat.Index >= len(b.Sequence) {
		return BattleAnswerResult{}, errors.New("no puzzles left")
	}
	wantID := b.Sequence[seat.Index]
	if puzzleID != wantID {
		return BattleAnswerResult{}, errors.New("stale puzzle")
	}
	p, ok := ai.PuzzleByID(wantID)
	if !ok {
		return BattleAnswerResult{}, errors.New("unknown puzzle")
	}
	ply, err := ai.PuzzlePly(p, strings.TrimSpace(fen))
	if err != nil || ply >= len(p.Solution) {
		return BattleAnswerResult{}, errors.New("stale puzzle state")
	}
	expected := p.Solution[ply]
	correct := len(expected) >= 4 &&
		strings.EqualFold(from, expected[:2]) && strings.EqualFold(to, expected[2:4]) &&
		(len(expected) < 5 || strings.EqualFold(promo, expected[4:5]))
	out := BattleAnswerResult{OK: true, Correct: correct, PuzzleID: wantID}
	if correct {
		seat.Score += 100
		seat.Streak++
		seat.Correct++
		seat.Index++
		out.Score = seat.Score
		out.Streak = seat.Streak
		out.NextPuzzle = nextBattlePuzzle(b, seat)
	} else {
		seat.Strikes++
		seat.Streak = 0
		seat.Wrong++
		out.Strikes = seat.Strikes
		if seat.Strikes >= BattleStrikeLimit {
			seat.Strikes = 0
			seat.Index++
			out.NextPuzzle = nextBattlePuzzle(b, seat)
		}
	}
	b.LastActivity = time.Now()
	if b.Host.Index >= len(b.Sequence) && b.Guest.Index >= len(b.Sequence) {
		b.Status = "finished"
		b.FinishedAt = time.Now()
	}
	out.State = battleSnapshotLocked(b, seat)
	return out, nil
}

func nextBattlePuzzle(b *PuzzleBattle, seat *battleSeat) *BattlePuzzle {
	if seat.Index >= len(b.Sequence) {
		return nil
	}
	p, ok := ai.PuzzleByID(b.Sequence[seat.Index])
	if !ok {
		return nil
	}
	return &BattlePuzzle{ID: p.ID, FEN: p.FEN, Theme: p.Theme, Rating: p.Rating}
}

type BattlePuzzle struct {
	ID     string `json:"id"`
	FEN    string `json:"fen"`
	Theme  string `json:"theme"`
	Rating int    `json:"rating"`
}

type BattleSeatState struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Score   int    `json:"score"`
	Strikes int    `json:"strikes"`
	Streak  int    `json:"streak"`
	Correct int    `json:"correct"`
	Wrong   int    `json:"wrong"`
	Index   int    `json:"index"`
}

type BattleState struct {
	OK          bool             `json:"ok"`
	BattleID    string           `json:"battleId"`
	Status      string           `json:"status"`
	DurationSec int              `json:"durationSec"`
	RemainingMs int64            `json:"remainingMs"`
	SequenceLen int              `json:"sequenceLen"`
	You         *BattleSeatState `json:"you,omitempty"`
	Opponent    *BattleSeatState `json:"opponent,omitempty"`
	Host        *BattleSeatState `json:"host,omitempty"`
	Guest       *BattleSeatState `json:"guest,omitempty"`
	Puzzle      *BattlePuzzle    `json:"puzzle,omitempty"`
	Winner      string           `json:"winner,omitempty"`
	Summary     string           `json:"summary,omitempty"`
}

type BattleAnswerResult struct {
	OK         bool          `json:"ok"`
	Correct    bool          `json:"correct"`
	PuzzleID   string        `json:"puzzleId,omitempty"`
	Score      int           `json:"score,omitempty"`
	Strikes    int           `json:"strikes,omitempty"`
	Streak     int           `json:"streak,omitempty"`
	NextPuzzle *BattlePuzzle `json:"nextPuzzle,omitempty"`
	State      *BattleState  `json:"state,omitempty"`
}

func battleSeatState(s *battleSeat) *BattleSeatState {
	if s == nil {
		return nil
	}
	return &BattleSeatState{ID: s.ID, Name: s.Name, Score: s.Score, Strikes: s.Strikes,
		Streak: s.Streak, Correct: s.Correct, Wrong: s.Wrong, Index: s.Index}
}

func battleSnapshotLocked(b *PuzzleBattle, viewer *battleSeat) *BattleState {
	if b.Status == "playing" && !b.EndsAt.IsZero() && time.Now().After(b.EndsAt) {
		b.Status = "finished"
		b.FinishedAt = time.Now()
	}
	remaining := int64(0)
	if b.Status == "playing" {
		remaining = time.Until(b.EndsAt).Milliseconds()
		if remaining < 0 {
			remaining = 0
		}
	}
	st := &BattleState{OK: true, BattleID: b.ID, Status: b.Status, DurationSec: b.Duration,
		RemainingMs: remaining, SequenceLen: len(b.Sequence),
		Host: battleSeatState(b.Host), Guest: battleSeatState(b.Guest)}
	if viewer != nil {
		st.You = battleSeatState(viewer)
		if viewer == b.Host {
			st.Opponent = battleSeatState(b.Guest)
		} else {
			st.Opponent = battleSeatState(b.Host)
		}
		st.Puzzle = nextBattlePuzzle(b, viewer)
	}
	if b.Status == "finished" {
		switch {
		case b.Host != nil && b.Guest != nil && b.Host.Score > b.Guest.Score:
			st.Winner = "host"
		case b.Host != nil && b.Guest != nil && b.Guest.Score > b.Host.Score:
			st.Winner = "guest"
		default:
			st.Winner = "draw"
		}
		st.Summary = "Maç tamamlandı · " + battleItoa(b.Host.Score) + " - " + battleItoa(b.Guest.Score)
	}
	return st
}

func battleItoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	buf := [20]byte{}
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// Snapshot returns a viewer-specific battle projection.
func (m *BattleManager) Snapshot(id, token string) (*BattleState, error) {
	b, ok := m.Get(id)
	if !ok {
		return nil, errors.New("battle not found")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return battleSnapshotLocked(b, battleSeatByToken(b, token)), nil
}

// Publish sends the public battle projection to SSE subscribers and mirrors it
// through the configured realtime transport.
func (m *BattleManager) Publish(b *PuzzleBattle, note string) {
	if m.manager == nil || b == nil {
		return
	}
	b.mu.Lock()
	st := battleSnapshotLocked(b, nil)
	st.Summary = note
	b.mu.Unlock()
	payload := map[string]any{"battleId": b.ID, "note": note, "state": st}
	m.manager.transport.Publish(b.ID, realtime.NewEvent("battle_state", b.ID, payload))
}

// AnswerDTO is the wire request for POST /api/battle/answer.
type BattleAnswerRequest struct {
	BattleID string `json:"battleId"`
	Token    string `json:"seatToken"`
	PuzzleID string `json:"puzzleId"`
	FEN      string `json:"fen"`
	From     string `json:"from"`
	To       string `json:"to"`
	Promo    string `json:"promo,omitempty"`
}

// randomBattleID exists to keep the crypto/rand import independent from the
// rest of the server token helpers in tests.
func randomBattleID() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1<<62))
	if err != nil {
		return randomToken(12)
	}
	return hex.EncodeToString([]byte(n.String()))
}
