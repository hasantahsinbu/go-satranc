package server

import (
	"errors"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/realtime"
)

const (
	SimulMaxActive = 64
	SimulMinBoards = 4
	SimulMaxBoards = 8
)

type SimulBoard struct {
	ID           string
	OpponentName string
	SeatToken    string
	Game         *Game
	HostColor    chess.Color
	Joined       bool
}

type Simul struct {
	mu           sync.Mutex
	ID           string
	HostToken    string
	HostName     string
	Boards       []*SimulBoard
	Status       string
	CreatedAt    time.Time
	LastActivity time.Time
	Variant      string
}

type SimulManager struct {
	mu     sync.RWMutex
	simuls map[string]*Simul
	mgr    *Manager
}

func NewSimulManager(m *Manager) *SimulManager {
	return &SimulManager{simuls: make(map[string]*Simul), mgr: m}
}

func (m *SimulManager) Count() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.simuls)
}

func (m *SimulManager) Get(id string) (*Simul, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.simuls[id]
	return s, ok
}

func (m *SimulManager) Create(hostName string, boards int, variant string, base, inc int) *Simul {
	if boards < SimulMinBoards {
		boards = SimulMinBoards
	}
	if boards > SimulMaxBoards {
		boards = SimulMaxBoards
	}
	if strings.TrimSpace(hostName) == "" {
		hostName = "Exhibitor"
	}
	if variant == "" || !chess.IsVariantValid(variant) {
		variant = string(chess.VariantStandard)
	} else {
		variant = chess.NormalizeVariant(variant)
	}
	id := randomToken(12)
	s := &Simul{ID: id, HostToken: randomToken(18), HostName: strings.TrimSpace(hostName),
		Status: "waiting", CreatedAt: time.Now(), LastActivity: time.Now(), Variant: variant}
	settings := Settings{TimeControl: "simul", BaseSeconds: base, IncrementSeconds: inc,
		Side: "white", Difficulty: "medium", Variant: variant}
	for i := 0; i < boards; i++ {
		gsettings := settings
		gsettings.Side = "white"
		if i%2 == 1 {
			gsettings.Side = "black"
		}
		g, gid := m.mgr.Create(gsettings)
		g.mu.Lock()
		g.multiplayer = true
		g.playerColor = chess.White
		if gsettings.Side == "black" {
			g.playerColor = chess.Black
		}
		g.whiteID = s.HostToken
		g.blackID = "board-" + gid
		g.persistTransitionLocked()
		g.mu.Unlock()
		hostColor := chess.White
		if gsettings.Side == "black" {
			hostColor = chess.Black
		}
		s.Boards = append(s.Boards, &SimulBoard{ID: gid, Game: g, HostColor: hostColor})
	}
	m.mu.Lock()
	for len(m.simuls) >= SimulMaxActive {
		oldestID := ""
		var oldest time.Time
		for sid, existing := range m.simuls {
			at := existing.CreatedAt
			if oldestID == "" || at.Before(oldest) {
				oldestID, oldest = sid, at
			}
		}
		if oldestID == "" {
			break
		}
		delete(m.simuls, oldestID)
	}
	m.simuls[id] = s
	m.mu.Unlock()
	return s
}

func (m *SimulManager) Join(id, name string) (*SimulBoard, error) {
	s, ok := m.Get(id)
	if !ok {
		return nil, errors.New("simul not found")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Status == "finished" {
		return nil, errors.New("simul is finished")
	}
	for _, b := range s.Boards {
		if !b.Joined {
			if strings.TrimSpace(name) == "" {
				name = "Opponent"
			}
			b.OpponentName = strings.TrimSpace(name)
			b.SeatToken = randomToken(18)
			b.Joined = true
			s.LastActivity = time.Now()
			return b, nil
		}
	}
	return nil, errors.New("all boards are full")
}

func (m *SimulManager) Start(id, token string) error {
	s, ok := m.Get(id)
	if !ok {
		return errors.New("simul not found")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.HostToken != token {
		return errors.New("host token required")
	}
	joined := 0
	for _, b := range s.Boards {
		if b.Joined {
			joined++
		}
	}
	if joined == 0 {
		return errors.New("waiting for opponents")
	}
	s.Status = "playing"
	s.LastActivity = time.Now()
	return nil
}

func simulSeat(s *Simul, token string) (host bool, board *SimulBoard) {
	if s.HostToken == token {
		return true, nil
	}
	for _, b := range s.Boards {
		if b.Joined && b.SeatToken == token {
			return false, b
		}
	}
	return false, nil
}

// Move applies one move on one board. The host may move on every board; each
// opponent may move only on their own board.
func (m *SimulManager) Move(id, boardID, token, fromName, toName, promoName, dropName string) error {
	s, ok := m.Get(id)
	if !ok {
		return errors.New("simul not found")
	}
	// Resolve the seat and board under s.mu (MINIPRO-4): simulSeat reads
	// Joined/SeatToken, which Join writes under the same lock. Reading
	// them unlocked raced concurrent joins. The board pointer and its
	// immutable HostColor are captured here; the game lock is taken
	// after s.mu is released so Snapshot's s.mu -> Game.mu nesting is
	// the only nested order and it is never inverted.
	s.mu.Lock()
	host, own := simulSeat(s, token)
	var board *SimulBoard
	if host {
		for _, b := range s.Boards {
			if b.ID == boardID {
				board = b
				break
			}
		}
	} else if own != nil && own.ID == boardID {
		board = own
	}
	status := s.Status
	var boardHostColor chess.Color
	if board != nil {
		boardHostColor = board.HostColor
	}
	s.mu.Unlock()
	if board == nil {
		return errors.New("board not found for this seat")
	}
	if status != "playing" {
		return errors.New("simul has not started")
	}
	g := board.Game
	g.mu.Lock()
	if g.result.Over {
		g.mu.Unlock()
		return errors.New("game is over")
	}
	want := boardHostColor
	if !host {
		want = boardHostColor.Opponent()
	}
	if g.pos.STM != want {
		g.mu.Unlock()
		return errors.New("not your turn on this board")
	}
	to := chess.ParseSquare(toName)
	from := chess.ParseSquare(fromName)
	if !to.Valid() || (dropName == "" && !from.Valid()) {
		g.mu.Unlock()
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
		return errors.New("illegal move")
	}
	if !g.applyMove(*mv) {
		// Rejected at apply time (flag fall while syncing the clock):
		// surface the error instead of reporting a played move.
		g.mu.Unlock()
		return errors.New("game is over")
	}
	g.mu.Unlock()
	s.mu.Lock()
	s.LastActivity = time.Now()
	s.mu.Unlock()
	m.Publish(s, "move")
	return nil
}

type SimulBoardView struct {
	ID           string     `json:"boardId"`
	OpponentName string     `json:"opponentName"`
	Joined       bool       `json:"joined"`
	HostColor    string     `json:"hostColor"`
	Active       bool       `json:"active"`
	FEN          string     `json:"fen"`
	Turn         string     `json:"turn"`
	Status       string     `json:"status"`
	MoveCount    int        `json:"moveCount"`
	LastMove     *MoveJSON  `json:"lastMove,omitempty"`
	Clocks       ClockState `json:"clocks"`
	Result       string     `json:"result,omitempty"`
}

type SimulState struct {
	OK        bool             `json:"ok"`
	SimulID   string           `json:"simulId"`
	Status    string           `json:"status"`
	HostName  string           `json:"hostName"`
	Variant   string           `json:"variant"`
	Boards    []SimulBoardView `json:"boards"`
	YourRole  string           `json:"yourRole"`
	ActiveCnt int              `json:"activeCount"`
}

func (m *SimulManager) Snapshot(id, token string) (*SimulState, error) {
	s, ok := m.Get(id)
	if !ok {
		return nil, errors.New("simul not found")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	host, own := simulSeat(s, token)
	st := &SimulState{OK: true, SimulID: s.ID, Status: s.Status, HostName: s.HostName,
		Variant: s.Variant, YourRole: "spectator"}
	if host {
		st.YourRole = "host"
	} else if own != nil {
		st.YourRole = "opponent"
	}
	for _, b := range s.Boards {
		if !host && (own == nil || b.ID != own.ID) {
			continue
		}
		g := b.Game
		g.mu.Lock()
		view := SimulBoardView{ID: b.ID, OpponentName: b.OpponentName, Joined: b.Joined,
			HostColor: colorName(b.HostColor), FEN: g.pos.FEN(), Turn: colorName(g.pos.STM),
			Status: "playing", MoveCount: len(g.san)}
		if g.result.Over {
			view.Status = "finished"
			view.Result = chess.ResultString(g.result)
		}
		view.Active = !g.result.Over && g.pos.STM == b.HostColor
		if view.Active {
			st.ActiveCnt++
		}
		if len(g.history) > 0 {
			last := g.history[len(g.history)-1]
			view.LastMove = &MoveJSON{From: squareString(last.From), To: squareString(last.To), SAN: g.san[len(g.san)-1]}
			if last.IsDrop() {
				view.LastMove.From = ""
				view.LastMove.Drop = chess.PieceLetter(last.Promo)
			}
		}
		view.Clocks = ClockState{White: g.clock.Remaining[0].Milliseconds(),
			Black: g.clock.Remaining[1].Milliseconds(), Active: colorName(g.clock.Active),
			ServerNow: time.Now().UnixNano(), Running: g.clock.Running}
		g.mu.Unlock()
		st.Boards = append(st.Boards, view)
	}
	return st, nil
}

func (m *SimulManager) Publish(s *Simul, note string) {
	if m.mgr == nil || s == nil {
		return
	}
	st, _ := m.Snapshot(s.ID, s.HostToken)
	if st == nil {
		return
	}
	m.mgr.transport.Publish(s.ID, realtime.NewEvent("simul_state", s.ID,
		map[string]any{"simulId": s.ID, "note": note, "state": st}))
}
