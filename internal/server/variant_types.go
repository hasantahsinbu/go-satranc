package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess/custom"
	"go-satranc/internal/storage"
)

// VariantRepository is the durable subset the variant service needs. FileStore
// satisfies it; tests may inject a smaller implementation.
type VariantRepository interface {
	PutVariant(storage.VariantRecord) error
	GetVariant(id string) (storage.VariantRecord, bool, error)
	ListVariants(ownerID string, publicOnly bool, limit int) ([]storage.VariantRecord, error)
	DeleteVariant(id string) error
	FindVariantByShareCode(code string) (storage.VariantRecord, bool, error)
}

type variantMemoryStore struct {
	mu   sync.RWMutex
	byID map[string]storage.VariantRecord
}

var fallbackVariants = &variantMemoryStore{byID: make(map[string]storage.VariantRecord)}

func (s *variantMemoryStore) PutVariant(v storage.VariantRecord) error {
	s.mu.Lock()
	s.byID[v.ID] = v
	s.mu.Unlock()
	return nil
}

func (s *variantMemoryStore) GetVariant(id string) (storage.VariantRecord, bool, error) {
	s.mu.RLock()
	v, ok := s.byID[id]
	s.mu.RUnlock()
	return v, ok, nil
}

func (s *variantMemoryStore) ListVariants(ownerID string, publicOnly bool, limit int) ([]storage.VariantRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []storage.VariantRecord{}
	for _, v := range s.byID {
		if publicOnly && !v.Public {
			continue
		}
		if ownerID != "" && v.OwnerID != ownerID && !v.Public {
			continue
		}
		out = append(out, v)
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s *variantMemoryStore) DeleteVariant(id string) error {
	s.mu.Lock()
	delete(s.byID, id)
	s.mu.Unlock()
	return nil
}

func (s *variantMemoryStore) FindVariantByShareCode(code string) (storage.VariantRecord, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, v := range s.byID {
		if v.ShareCode == code && code != "" {
			return v, true, nil
		}
	}
	return storage.VariantRecord{}, false, nil
}

func variantRepo(mgr *Manager) VariantRepository {
	if mgr != nil {
		if store := mgr.Store(); store != nil {
			if repo, ok := store.(VariantRepository); ok {
				return repo
			}
		}
	}
	return fallbackVariants
}

func variantOwnerID(mgr *Manager, r *http.Request) (string, bool) {
	if mgr == nil || mgr.Sessions() == nil {
		return "", true
	}
	token := gameRequestToken(r, "")
	if token == "" {
		return "", false
	}
	id := IdentityFromToken(mgr.Sessions(), token)
	return id, id != ""
}

var errVariantNotFound = errors.New("variant not found")

func newVariantID() string {
	token, err := newSessionToken()
	if err != nil {
		return ""
	}
	if len(token) > 24 {
		token = token[:24]
	}
	return "v" + token
}

type variantValidateBody struct {
	Spec json.RawMessage `json:"spec"`
}

type variantCreateBody struct {
	Spec   json.RawMessage `json:"spec"`
	Public bool            `json:"public"`
}

type variantEncodeBody struct {
	Spec json.RawMessage `json:"spec"`
}

type variantDecodeBody struct {
	Code string `json:"code"`
}

type variantGameNewBody struct {
	VariantID   string `json:"variantId"`
	ShareCode   string `json:"shareCode"`
	Side        string `json:"side"`
	Difficulty  string `json:"difficulty"`
	TimeControl string `json:"timeControl"`
}

type variantGameMoveBody struct {
	GameID string `json:"gameId"`
	From   string `json:"from"`
	To     string `json:"to"`
	Promo  string `json:"promo"`
}

type variantGame struct {
	mu         sync.Mutex
	id         string
	owner      string
	variantID  string
	title      string
	spec       *custom.VariantSpec
	rules      *custom.Rules
	pos        custom.Position
	player     custom.Color
	difficulty string
	history    []string
	sans       []string
	status     string
	reason     string
	winner     custom.Color
	lastMove   string
	updatedAt  time.Time
}

var variantGames = struct {
	sync.Mutex
	byID  map[string]*variantGame
	order []string
}{byID: make(map[string]*variantGame)}

func storeVariantGame(g *variantGame) {
	variantGames.Lock()
	if _, exists := variantGames.byID[g.id]; !exists {
		// Evict in insertion order. Reading another game's mutable updatedAt
		// here would race with its handler, which holds only g.mu.
		for len(variantGames.order) >= 512 {
			oldest := variantGames.order[0]
			variantGames.order = variantGames.order[1:]
			delete(variantGames.byID, oldest)
		}
		variantGames.order = append(variantGames.order, g.id)
	}
	variantGames.byID[g.id] = g
	variantGames.Unlock()
}

func loadVariantGame(id string) (*variantGame, bool) {
	variantGames.Lock()
	g, ok := variantGames.byID[id]
	variantGames.Unlock()
	return g, ok
}

// CustomGameState is the dimension-aware wire state for a custom game.
type CustomGameState struct {
	OK           bool     `json:"ok"`
	GameID       string   `json:"gameId"`
	VariantID    string   `json:"variantId"`
	Title        string   `json:"title,omitempty"`
	FEN          string   `json:"fen"`
	Width        int      `json:"width"`
	Height       int      `json:"height"`
	Board        []int16  `json:"board"`
	Turn         string   `json:"turn"`
	Status       string   `json:"status"`
	LegalMoves   []string `json:"legalMoves"`
	LastMove     string   `json:"lastMove,omitempty"`
	PGN          string   `json:"pgn,omitempty"`
	ResultReason string   `json:"resultReason,omitempty"`
	Result       string   `json:"result,omitempty"`
	PlayerColor  string   `json:"playerColor,omitempty"`
	Error        string   `json:"error,omitempty"`
}

func customTurn(c custom.Color) string {
	if c == custom.White {
		return "white"
	}
	return "black"
}

func customMoveUCI(m custom.Move, width int) string {
	s := custom.SquareName(m.From, width) + custom.SquareName(m.To, width)
	if m.Flags.Has(custom.FlagPromotion) && m.Promo != custom.Empty {
		s += strings.ToLower(custom.CodeForKind(m.Promo))
	}
	return s
}

func customStateLocked(g *variantGame) CustomGameState {
	st := CustomGameState{OK: true, GameID: g.id, VariantID: g.variantID, Title: g.title,
		FEN: g.pos.FEN(), Width: g.pos.Board.Width, Height: g.pos.Board.Height,
		Turn: customTurn(g.pos.STM), Status: g.status, LastMove: g.lastMove,
		ResultReason: g.reason, Result: customResultLocked(g), PlayerColor: customTurn(g.player), PGN: strings.Join(g.sans, " ")}
	area := g.pos.Board.Width * g.pos.Board.Height
	st.Board = make([]int16, area)
	for i := 0; i < area; i++ {
		st.Board[i] = int16(g.pos.Board.Squares[i])
	}
	for _, m := range custom.GenerateLegalMoves(&g.pos, g.rules) {
		st.LegalMoves = append(st.LegalMoves, customMoveUCI(m, g.pos.Board.Width))
	}
	return st
}

func customRepetitionLocked(g *variantGame) int {
	current := g.pos.FEN()
	count := 0
	if g.spec != nil && g.spec.StartFEN == current {
		count++
	}
	for _, fen := range g.history {
		if fen == current {
			count++
		}
	}
	if count < 1 {
		count = 1
	}
	if count > 3 {
		return 3
	}
	return count
}

func customResultLocked(g *variantGame) string {
	if g.status != "finished" {
		return "*"
	}
	if g.winner == custom.White {
		return "1-0"
	}
	if g.winner == custom.Black {
		return "0-1"
	}
	return "1/2-1/2"
}

func customApplyStatusLocked(g *variantGame) {
	out := custom.Status(&g.pos, g.rules, customRepetitionLocked(g))
	if !out.Over {
		g.status = "playing"
		return
	}
	g.status = "finished"
	g.reason = out.Reason
	g.winner = out.Winner
}

func customAIMoveLocked(g *variantGame) {
	if g.status != "playing" || g.pos.STM == g.player {
		return
	}
	m, ok := ai.CustomBestMove(g.pos, g.rules, g.difficulty)
	if !ok {
		return
	}
	san := custom.SAN(&g.pos, g.rules, m)
	custom.MakeMove(&g.pos, m, g.rules)
	g.sans = append(g.sans, san)
	g.lastMove = customMoveUCI(m, g.pos.Board.Width)
	g.history = append(g.history, g.pos.FEN())
	customApplyStatusLocked(g)
}
