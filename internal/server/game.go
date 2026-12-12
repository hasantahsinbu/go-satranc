package server

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

// Settings captures the choices made on the new-game form.
type Settings struct {
	TimeControl      string
	BaseSeconds      int
	IncrementSeconds int
	DelaySeconds     int
	DelayType        string // fischer (default) | bronstein
	Side             string
	Difficulty       string
	Persona          string
	FEN              string
	Variant          string
	// Unrated marks casual/friend tables whose result must never touch the
	// Glicko pools or weekly league. Single-player games already use a
	// separate unrated path.
	Unrated bool
}

// Game holds all state for one session. All fields are protected by mu.
type Game struct {
	mu              sync.Mutex
	ID              string
	Settings        Settings
	pos             chess.Position
	initialFEN      string
	history         []chess.Move
	undos           []chess.Undo
	san             []string
	hashes          map[uint64]int
	claimableReason string
	clock           Clock
	// clockSource is the injectable authoritative time source for this
	// game's clock (see ClockSource). Nil means the real clock.
	clockSource    ClockSource
	playerColor    chess.Color
	level          ai.Level
	opening        ai.EcoOpening
	result         chess.Result
	gen            uint64
	evalCache      map[uint64]ai.Evaluation
	multiplayer    bool
	LastActivityAt time.Time
	aiCancel       context.CancelFunc
	deepEval       ai.Evaluation
	deepEvalHash   uint64
	deepEvalDepth  int
	deepBestMove   chess.Move
	// Displayed (smoothed) evaluation for the live bar. It is recomputed at
	// most once per position hash (and once per deeper result for that
	// hash), so repeated polls of the same state are perfectly stable.
	smoothEval    ai.Evaluation
	smoothHash    uint64
	smoothDepth   int
	smoothReady   bool
	evalGen       uint64
	evalPending   bool
	evalCancel    context.CancelFunc
	berserkWhite  bool
	berserkBlack  bool
	berserkBonusW int
	berserkBonusB int
	tournamentID  string
	bestOf        int
	seriesWhite   int
	seriesBlack   int
	seriesDraws   int
	seriesGame    int
	store         storage.Store
	createdAt     time.Time
	ownerID       string
	whiteID       string
	blackID       string
	moveTimes     []int64
	tabBlurs      int
	hiddenMs      int64
	focusReturns  int
}

type gameSnapshot struct {
	Settings        Settings
	InitialFEN      string
	Moves           []chess.Move
	SAN             []string
	Result          chess.Result
	PlayerColor     chess.Color
	Clock           Clock
	ClaimableReason string
	CreatedAt       time.Time
	OwnerID         string
	WhiteID         string
	BlackID         string
	MoveTimesMs     []int64
	TabBlurs        int
	HiddenMs        int64
	FocusReturns    int
	Multiplayer     bool
	BerserkWhite    bool
	BerserkBlack    bool
	BerserkBonusW   int
	BerserkBonusB   int
	TournamentID    string
	BestOf          int
	SeriesWhite     int
	SeriesBlack     int
	SeriesDraws     int
	SeriesGame      int
}

func (g *Game) snapshotLocked() ([]byte, error) {
	return json.Marshal(gameSnapshot{
		Settings: g.Settings, InitialFEN: g.initialFEN,
		Moves: append([]chess.Move(nil), g.history...), SAN: append([]string(nil), g.san...),
		Result: g.result, PlayerColor: g.playerColor, Clock: g.clock,
		ClaimableReason: g.claimableReason, CreatedAt: g.createdAt,
		OwnerID: g.ownerID, WhiteID: g.whiteID, BlackID: g.blackID, Multiplayer: g.multiplayer,
		MoveTimesMs: append([]int64(nil), g.moveTimes...), TabBlurs: g.tabBlurs,
		HiddenMs: g.hiddenMs, FocusReturns: g.focusReturns,
		BerserkWhite: g.berserkWhite, BerserkBlack: g.berserkBlack,
		BerserkBonusW: g.berserkBonusW, BerserkBonusB: g.berserkBonusB,
		TournamentID: g.tournamentID, BestOf: g.bestOf,
		SeriesWhite: g.seriesWhite, SeriesBlack: g.seriesBlack, SeriesDraws: g.seriesDraws, SeriesGame: g.seriesGame,
	})
}

func (g *Game) persistLocked() error {
	if g.store == nil {
		return nil
	}
	snap, err := g.snapshotLocked()
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	created := g.createdAt
	if created.IsZero() {
		created = now
		g.createdAt = created
	}
	rec := storage.GameRecord{
		// Normalise so standard games record "standard", not "" (the zero
		// Position.Variant); every consumer buckets by this string
		// (MINIPRO-7).
		ID: g.ID, Variant: chess.NormalizeVariant(g.pos.Variant), WhiteID: g.whiteID, BlackID: g.blackID,
		Result: chess.ResultString(g.result), PGN: g.pgnLocked(), SnapshotJSON: string(snap),
		CreatedAt: created, UpdatedAt: now,
	}
	if err := g.store.PutGame(rec); err != nil {
		return err
	}
	return g.store.AppendGameEvent(storage.GameEvent{
		GameID: g.ID, Type: "state", Payload: string(snap), CreatedAt: now,
	})
}

// persistTransitionLocked makes every acknowledged transition recoverable,
// not just moves. Persistence failures are logged without changing the result
// already serialized under the game lock.
func (g *Game) persistTransitionLocked() {
	if err := g.persistLocked(); err != nil {
		log.Printf("persist game %s: %v", g.ID, err)
	}
}

func (g *Game) setOwnerLocked(owner string) {
	g.ownerID = owner
	if g.multiplayer {
		return
	}
	g.whiteID, g.blackID = "", ""
	if g.playerColor == chess.White {
		g.whiteID = owner
	} else {
		g.blackID = owner
	}
}

func positionFromSettings(s Settings) chess.Position {
	v := chess.NormalizeVariant(s.Variant)
	if s.FEN != "" {
		if pos, err := chess.FromFEN(s.FEN); err == nil {
			if v != string(chess.VariantStandard) && pos.Variant != v {
				pos.Variant = v
				pos.Hash = pos.ComputeHash()
			}
			return pos
		}
	}
	if v == string(chess.VariantChess960) {
		return chess.Chess960StartPosition(int(time.Now().UnixNano() % 960))
	}
	if v == string(chess.VariantThreeCheck) {
		return chess.NewThreeCheckGame()
	}
	if v == string(chess.VariantKOTH) {
		return chess.NewKOTHGame()
	}
	if v == string(chess.VariantAtomic) {
		return chess.NewAtomicGame()
	}
	if v == string(chess.VariantCrazyhouse) {
		return chess.NewCrazyhouseGame()
	}
	if v == string(chess.VariantAntichess) {
		return chess.NewAntichessGame()
	}
	return chess.NewGame()
}

func resolveTimeSettings(s Settings) Settings {
	if s.BaseSeconds == 0 && s.IncrementSeconds == 0 {
		if base, inc, ok := presetSeconds(s.TimeControl); ok {
			s.BaseSeconds, s.IncrementSeconds = base, inc
		}
	}
	return s
}

func newGame(id string, s Settings) *Game {
	s = resolveTimeSettings(s)
	if s.Persona == "" {
		s.Persona = ai.PersonaBalanced
	}
	pos := positionFromSettings(s)
	player := chess.White
	switch s.Side {
	case "black":
		player = chess.Black
	case "random":
		if time.Now().UnixNano()&1 == 1 {
			player = chess.Black
		}
	}
	now := time.Now()
	g := &Game{
		ID:             id,
		Settings:       s,
		pos:            pos,
		initialFEN:     pos.FEN(),
		hashes:         map[uint64]int{pos.Hash: 1},
		clock:          newClockWithDelay(s.BaseSeconds, s.IncrementSeconds, s.DelaySeconds, s.DelayType),
		playerColor:    player,
		level:          engineProfile(s.Difficulty, s.Persona, id),
		evalCache:      make(map[uint64]ai.Evaluation),
		LastActivityAt: now,
		createdAt:      now,
	}
	g.clockSource = realClockSource{}
	g.clock.LastTick = g.now()
	g.clock.Active = pos.STM
	return g
}

// newMultiplayerGame builds a game where both sides are human. The host takes
// the requested side and the guest automatically receives the opposite colour.
func newMultiplayerGame(id string, s Settings, hostColor chess.Color) *Game {
	s = resolveTimeSettings(s)
	g := newGame(id, s)
	g.playerColor = hostColor
	g.multiplayer = true
	g.clock = newClockWithDelay(s.BaseSeconds, s.IncrementSeconds, s.DelaySeconds, s.DelayType)
	g.clock.LastTick = g.now()
	g.clock.Active = g.pos.STM
	g.clock.Running = false // clocks only start once both players are seated
	return g
}

// requestAnalysisLocked starts a fresh deep evaluation of the current
// position. Any in-flight search is cancelled first so stale results cannot
// overwrite the evaluation bar. The caller must hold g.mu.
func (g *Game) requestAnalysisLocked() {
	g.evalGen++
	if g.evalCancel != nil {
		g.evalCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	g.evalCancel = cancel
	g.evalPending = true
	gen := g.evalGen
	pos := g.pos.Clone()
	fen := g.pos.FEN()
	// The deep search never runs while the caller holds g.mu.
	go defaultEvaluator.Submit(evalJob{
		game:   g,
		gen:    gen,
		pos:    pos,
		fen:    fen,
		ctx:    ctx,
		cancel: cancel,
	})
}

func (g *Game) pauseClock() {
	g.freezeClocks()
}

func (g *Game) resumeClock() {
	g.clock.LastTick = g.now()
	g.clock.Running = g.clock.Base > 0 && !g.result.Over
}

// reset reinitializes the game, optionally with new settings.
func (g *Game) reset(s Settings) {
	s = resolveTimeSettings(s)
	if s.TimeControl == "" {
		s.TimeControl = g.Settings.TimeControl
	}
	if s.BaseSeconds == 0 && s.IncrementSeconds == 0 {
		s.BaseSeconds, s.IncrementSeconds = g.Settings.BaseSeconds, g.Settings.IncrementSeconds
	}
	if s.Difficulty == "" {
		s.Difficulty = g.Settings.Difficulty
	}
	if s.Persona == "" {
		s.Persona = g.Settings.Persona
	}
	if s.Side == "" {
		s.Side = g.Settings.Side
	}
	if s.FEN == "" {
		s.FEN = g.Settings.FEN
	}
	if s.Variant == "" {
		s.Variant = g.Settings.Variant
	}
	// The live Position is authoritative for the variant. A room reset may
	// receive settings copied before the variant was propagated, and silently
	// falling back to standard chess would change the rules mid-room.
	if s.Variant == "" && g.pos.Variant != "" {
		s.Variant = g.pos.Variant
	}
	g.gen++
	if g.aiCancel != nil {
		g.aiCancel()
		g.aiCancel = nil
	}
	if g.evalCancel != nil {
		g.evalCancel()
		g.evalCancel = nil
	}
	g.evalGen++
	g.evalPending = false
	g.deepEval = ai.Evaluation{}
	g.deepEvalHash = 0
	g.deepEvalDepth = 0
	g.smoothEval = ai.Evaluation{}
	g.smoothHash = 0
	g.smoothDepth = 0
	g.smoothReady = false
	ng := newGame(g.ID, s)
	g.Settings = ng.Settings
	g.pos = ng.pos
	g.initialFEN = ng.initialFEN
	g.history = ng.history
	g.undos = ng.undos
	g.san = ng.san
	g.hashes = ng.hashes
	g.clock = ng.clock
	g.playerColor = ng.playerColor
	g.level = ng.level
	g.opening = ai.EcoOpening{}
	g.result = ng.result
	g.claimableReason = ""
	// Keep the receiver's injected clock source (tests/rematch share it);
	// only the fresh clock state is adopted, re-based on that source.
	g.clock.LastTick = g.now()
	g.LastActivityAt = g.now()
	g.setOwnerLocked(g.ownerID)
	g.evalCache = ng.evalCache
	g.berserkWhite = false
	g.berserkBlack = false
	g.berserkBonusW = 0
	g.berserkBonusB = 0
}

func (g *Game) seriesStateLocked() *SeriesState {
	if g.bestOf <= 1 {
		return nil
	}
	target := g.bestOf/2 + 1
	return &SeriesState{
		BestOf: g.bestOf, Target: target,
		WhiteWins: g.seriesWhite, BlackWins: g.seriesBlack, Draws: g.seriesDraws,
		Game: g.seriesGame,
	}
}

// Berserk halves the caller's clock and removes their increment. It is valid
// only before the player's second move in a tournament game that allows it.
// The caller must hold g.mu.
func (g *Game) Berserk(color chess.Color) error {
	if g.result.Over {
		return errors.New("game is over")
	}
	if color != chess.White && color != chess.Black {
		return errors.New("invalid colour")
	}
	if (color == chess.White && g.berserkWhite) || (color == chess.Black && g.berserkBlack) {
		return errors.New("berserk already used")
	}
	moves := 0
	startBlack := false
	if start, err := chess.FromFEN(g.initialFEN); err == nil {
		startBlack = start.STM == chess.Black
	}
	for i := range g.history {
		mover := chess.White
		if (i%2 == 0) == startBlack {
			mover = chess.Black
		}
		if mover == color {
			moves++
		}
	}
	if moves >= 2 {
		return errors.New("berserk is only available before your second move")
	}
	if g.clock.Base <= 0 {
		return errors.New("berserk requires a timed game")
	}
	idx := colorIndex(color)
	// Halve only the caller's clock and remove their increment; the opponent's
	// time and increment are untouched. Base stays the nominal display base.
	g.clock.Remaining[idx] /= 2
	g.clock.Increments[idx] = 0
	if color == chess.White {
		g.berserkWhite = true
		g.berserkBonusW = 1
	} else {
		g.berserkBlack = true
		g.berserkBonusB = 1
	}
	return nil
}

func (g *Game) checkGameEnd() {
	if g.result.Over {
		return
	}
	if winner := chess.ThreeCheckResult(&g.pos); winner != 0 {
		g.finish(chess.Win(winner, "three checks"))
		return
	}
	if chess.AtomicDraw(&g.pos) {
		g.finish(chess.Draw("atomic double explosion"))
		return
	}
	if winner := chess.AtomicWinner(&g.pos); winner != 0 {
		g.finish(chess.Win(winner, "king exploded"))
		return
	}
	if g.pos.IsKOTH() {
		if winner := g.pos.KOTHWinner(); winner != 0 {
			g.finish(chess.Win(winner, "king of the hill"))
			return
		}
	}
	if g.pos.IsAntichess() {
		if winner := chess.AntichessWinner(&g.pos); winner != 0 {
			g.finish(chess.Win(winner, "antichess material"))
			return
		}
		if g.pos.NoLegalMoves() {
			// Under the requested Antichess rule the side to move wins when it
			// has no legal move; this is never checkmate or a draw.
			g.finish(chess.Win(g.pos.STM, "antichess stalemate"))
			return
		}
	} else if g.pos.NoLegalMoves() {
		if chess.InCheck(&g.pos) {
			g.finish(chess.Win(g.pos.STM.Opponent(), "checkmate"))
		} else {
			g.finish(chess.Draw("stalemate"))
		}
		return
	}
	if g.pos.Halfmove >= chess.SeventyFiveMovePlies {
		g.finish(chess.Draw("seventy-five-move rule"))
		return
	}
	occurrences := g.hashes[g.pos.Hash]
	if chess.AutomaticFivefold(occurrences) {
		g.finish(chess.Draw("fivefold repetition"))
		return
	}
	g.claimableReason = ""
	if chess.ClaimableThreefold(occurrences) {
		g.claimableReason = "threefold repetition"
	}
	if chess.ClaimableFiftyMove(&g.pos) {
		g.claimableReason = "fifty-move rule"
	}
	if g.pos.IsStandardChess() && chess.InsufficientMaterial(&g.pos) {
		g.finish(chess.Draw("insufficient material"))
	}
}

const maxEvalCacheEntries = 256

// cacheEvaluation bounds the per-game evaluation cache. Beyond the cap the
// cache is reset; stale entries are only a performance optimisation.
func cacheEvaluation(g *Game, hash uint64, ev ai.Evaluation) {
	if len(g.evalCache) >= maxEvalCacheEntries {
		clear(g.evalCache)
	}
	g.evalCache[hash] = ev
}

// ClaimDraw finishes the game when the requested claimable draw is available.
func (g *Game) ClaimDraw(reason string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.claimDrawLocked(reason)
}

// ClaimDrawForColor additionally binds a multiplayer claim to the player whose
// turn it is, preventing the opponent from racing a claim on their behalf.
func (g *Game) ClaimDrawForColor(reason string, color chess.Color) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.pos.STM != color {
		return false
	}
	return g.claimDrawLocked(reason)
}

// smoothEvaluationLocked blends repeated raw evaluations of successive
// positions into the stable value shown on the live bar. The caller must
// hold g.mu. Mate scores are shown immediately and never blended.
func (g *Game) smoothEvaluationLocked(raw ai.Evaluation, depth int) ai.Evaluation {
	hash := g.pos.Hash
	if !g.smoothReady {
		g.smoothEval, g.smoothHash, g.smoothDepth, g.smoothReady = raw, hash, depth, true
		return g.smoothEval
	}
	if hash != g.smoothHash {
		if raw.Mate != 0 || g.smoothEval.Mate != 0 {
			g.smoothEval, g.smoothHash, g.smoothDepth = raw, hash, depth
			return g.smoothEval
		}
		g.smoothEval = ai.Evaluation{Centipawns: ai.SmoothCentipawns(g.smoothEval.Centipawns, raw.Centipawns, depth > 0)}
		g.smoothHash, g.smoothDepth = hash, depth
		return g.smoothEval
	}
	if depth > g.smoothDepth && depth > 0 {
		if raw.Mate != 0 || g.smoothEval.Mate != 0 {
			g.smoothEval, g.smoothDepth = raw, depth
			return g.smoothEval
		}
		g.smoothEval = ai.Evaluation{Centipawns: ai.SmoothCentipawns(g.smoothEval.Centipawns, raw.Centipawns, true)}
		g.smoothDepth = depth
	}
	return g.smoothEval
}

func (g *Game) cancelEnginesLocked() {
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
}

// ResignByPlayer ends a single-player game as a resignation by the human.
func (g *Game) ResignByPlayer() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.result.Over || g.multiplayer {
		return false
	}
	g.finish(chess.Win(g.playerColor.Opponent(), "resignation"))
	if g.result.Reason != "resignation" {
		return false // a flag fall during freezing took precedence
	}
	g.cancelEnginesLocked()
	g.persistTransitionLocked()
	return true
}

// OfferDrawToAI deterministically evaluates a draw offer against the bot:
// the bot accepts exactly when the current White-perspective evaluation,
// from its own side, is at most +100cp (it is not clearly winning). No
// randomness or wall-clock search is involved, so the same position always
// gets the same answer. ok=false means the offer itself was not possible
// (game over or multiplayer).
func (g *Game) OfferDrawToAI() (accepted, ok bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.result.Over || g.multiplayer {
		return false, false
	}
	ev := ai.EvaluatePosition(&g.pos)
	if g.deepEvalHash == g.pos.Hash {
		ev = g.deepEval
	}
	aiColor := g.playerColor.Opponent()
	aiCp := ev.Centipawns
	if ev.Mate != 0 {
		aiMates := (ev.Mate > 0) == (aiColor == chess.White)
		if aiMates {
			aiCp = 100000
		} else {
			aiCp = -100000
		}
	} else if aiColor == chess.Black {
		aiCp = -ev.Centipawns
	}
	if aiCp > 100 {
		return false, true
	}
	g.finish(chess.Draw("draw agreed"))
	if g.result.Reason != "draw agreed" {
		return false, true
	}
	g.cancelEnginesLocked()
	g.persistTransitionLocked()
	return true, true
}

func (g *Game) claimDrawLocked(reason string) bool {
	if g.result.Over || g.claimableReason == "" || !strings.EqualFold(reason, g.claimableReason) {
		return false
	}
	g.finish(chess.Draw(g.claimableReason))
	g.persistTransitionLocked()
	return g.result.Over && g.result.Winner == 0 && g.result.Reason == g.claimableReason
}

// applyMove commits a move and starts the engine reply if it is its turn.
// The caller must hold g.mu.
func (g *Game) applyMove(m chess.Move) bool {
	if g.result.Over {
		return false
	}
	now := g.now()
	g.LastActivityAt = now
	spent := now.Sub(g.clock.LastTick)
	g.syncClock(now)
	if g.result.Over {
		return false
	}
	if spent < 0 {
		spent = 0
	}
	g.moveTimes = append(g.moveTimes, spent.Milliseconds())

	san := chess.MoveToSAN(&g.pos, m)
	g.undos = append(g.undos, chess.MakeMove(&g.pos, m))
	g.history = append(g.history, m)
	g.san = append(g.san, san)
	g.hashes[g.pos.Hash]++
	g.switchClockAt(spent, now)
	g.checkGameEnd()
	if !g.multiplayer {
		g.maybeStartAI()
	}
	if !g.result.Over {
		g.requestAnalysisLocked()
	}
	g.persistTransitionLocked()
	return true
}

// legalAIMove verifies that mv is legal in pos and falls back to a safe legal
// move when the engine returns nothing usable. The bot must never stall.
func legalAIMove(pos *chess.Position, mv chess.Move) (chess.Move, bool) {
	if mv != (chess.Move{}) {
		for _, legal := range chess.GenerateLegalMoves(pos) {
			if legal == mv {
				return mv, true
			}
		}
		log.Printf("ai: illegal engine move %s%s in %s; falling back", chess.SquareName(mv.From), chess.SquareName(mv.To), pos.FEN())
	}
	moves := chess.GenerateLegalMoves(pos)
	if len(moves) == 0 {
		return chess.Move{}, false
	}
	return moves[0], true
}

// bookAllowed enforces the level's opening-book plies. A negative BookPlies
// disables the book entirely (level 1); zero keeps the legacy unlimited
// behaviour for named profiles; a positive value caps the book to that many
// plies so weaker levels must find their own moves sooner.
func bookAllowed(level ai.Level, ply int) bool {
	if level.BookPlies < 0 {
		return false
	}
	return level.BookPlies == 0 || ply < level.BookPlies
}

// maybeStartAI plays a book move instantly or spawns the engine search on a
// cloned position. The caller must hold g.mu.
func (g *Game) maybeStartAI() {
	if g.result.Over || g.pos.STM == g.playerColor {
		return
	}
	posCopy := g.pos.Clone()
	level := g.level
	history := make(map[uint64]int, len(g.hashes))
	for hash, count := range g.hashes {
		history[hash] = count
	}
	if g.Settings.Persona != ai.PersonaHumanClub && bookAllowed(level, len(g.san)) {
		if mv, info, ok := ai.OpeningMove(posCopy, len(g.san)); ok {
			if valid, legal := legalAIMove(&posCopy, mv); legal {
				g.opening = info
				g.applyMove(valid)
				cacheEvaluation(g, g.pos.Hash, ai.EvaluatePosition(&g.pos))
				return
			}
		}
		if mv, ok := personalityBookMove(level, &posCopy, history); ok {
			if valid, legal := legalAIMove(&posCopy, mv); legal {
				g.applyMove(valid)
				cacheEvaluation(g, g.pos.Hash, ai.EvaluatePosition(&g.pos))
				return
			}
		}
	}
	if g.aiCancel != nil {
		g.aiCancel() // cancel any previous search before starting a new one
		g.aiCancel = nil
		// Invalidate the previous callback. Cancellation alone is not enough:
		// a search that already passed its stale check could still apply a move
		// after a newer search was requested.
		g.gen++
	}
	gen := g.gen
	// Allocate from the engine side's authoritative clock. An expired clock
	// gets no search: play an immediate legal move instead of flagging.
	ci := colorIndex(g.clock.Active)
	budget := ai.TimeBudgetForClock(g.clock.Remaining[ci], g.clock.Increments[ci], level)
	budget = personalityBudget(budget, level)
	if !g.clock.Running || g.clock.Base == 0 {
		// Unlimited/casual games have no authoritative remaining time.
		budget = level.TimeBudget
	}
	ctx, cancel := context.WithCancel(context.Background())
	g.aiCancel = cancel
	delay := time.Duration(0)
	if g.Settings.Persona == ai.PersonaHumanClub {
		remaining := g.clock.Remaining[ci]
		if !g.clock.Running || g.clock.Base == 0 {
			remaining = 2 * time.Second
		}
		seed := uint64(personaSeed(g.ID)) + uint64(len(g.san)+1)*0x9e3779b1 // #nosec G115 -- personaSeed is masked to <2^63 and >=1; seed only drives a delay PRNG
		delay = ai.HumanClubDelay(seed, remaining)
	}
	go func() {
		if delay > 0 {
			timer := time.NewTimer(delay)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
		}
		// Delay and search are separately bounded by fractions of the engine
		// clock. Recheck identity and flag fall before spending search effort.
		g.mu.Lock()
		g.syncClock(g.now())
		stale := g.result.Over || g.gen != gen || g.pos.Hash != posCopy.Hash
		g.mu.Unlock()
		if stale || ctx.Err() != nil {
			return
		}
		deadline := time.Now().Add(budget)
		res := ai.SearchDetailedWithHistory(posCopy, level, deadline, ctx.Done(), history)
		g.mu.Lock()
		defer g.mu.Unlock()
		// Cancellation only suppresses the move when a newer game/search owns
		// this slot. A deadline cancellation still plays the best move found so
		// far (or a legal fallback), so the bot never drops its turn.
		if g.result.Over || g.gen != gen || g.pos.Hash != posCopy.Hash {
			return
		}
		eval := ai.FromScore(res.Score, posCopy.STM)
		cacheEvaluation(g, posCopy.Hash, eval)
		mv, legal := legalAIMove(&posCopy, res.Move)
		if !legal {
			log.Printf("ai: no legal reply in %s", posCopy.FEN())
			return
		}
		g.applyMove(mv)
		// applyMove already queues a fresh evaluation for the new position;
		// storing the pre-move score here would mislabel the eval bar.
	}()
}

// rebuildHashLedger recomputes the repetition ledger from the initial FEN and
// the remaining move history. It is used after a takeback so draw claims cannot
// reuse hashes from undone positions.
func (g *Game) rebuildHashLedger() {
	p, err := chess.FromFEN(g.initialFEN)
	if err != nil {
		return
	}
	g.hashes = map[uint64]int{p.Hash: 1}
	for _, m := range g.history {
		u := chess.MakeMove(&p, m)
		g.hashes[p.Hash]++
		_ = u
	}
}

// takebackLocked undoes the last completed move pair (or a single ply when
// only one has been played) and clears any terminal result. The caller holds
// g.mu and must have confirmed both players consented.
func (g *Game) takebackLocked() bool {
	if len(g.history) == 0 {
		return false
	}
	plies := 2
	if len(g.history) == 1 {
		plies = 1
	}
	for i := 0; i < plies; i++ {
		last := len(g.history) - 1
		chess.UnmakeMove(&g.pos, g.history[last], g.undos[last])
		g.history = g.history[:last]
		g.undos = g.undos[:last]
		g.san = g.san[:last]
		// Per-move thinking times describe played plies; leaving the
		// undone plies' samples behind would desynchronise fair-play
		// timing analysis from the move list (MINIPRO-3).
		if len(g.moveTimes) > 0 {
			g.moveTimes = g.moveTimes[:len(g.moveTimes)-1]
		}
	}
	g.rebuildHashLedger()
	g.result = chess.Result{}
	// Recompute claimable draws for the restored position (same order as
	// checkGameEnd: fifty-move overwrites threefold when both hold). The
	// restored position can itself be a third occurrence, and clearing the
	// claim here would silently forfeit a valid claim.
	g.claimableReason = ""
	if occurrences := g.hashes[g.pos.Hash]; chess.ClaimableThreefold(occurrences) {
		g.claimableReason = "threefold repetition"
	}
	if chess.ClaimableFiftyMove(&g.pos) {
		g.claimableReason = "fifty-move rule"
	}
	g.clock.Active = g.pos.STM
	g.clock.LastTick = g.now()
	return true
}

// stateReadOnlyLocked projects state without charging clocks or touching
// activity. GET handlers must not mutate authoritative game state.
func (g *Game) stateReadOnlyLocked(viewer chess.Color) GameState {
	activity, clock := g.LastActivityAt, g.clock
	st := g.stateForLocked(viewer)
	g.LastActivityAt, g.clock = activity, clock
	return st
}

// stateLocked builds the JSON state for the game's human player.
// The caller must hold g.mu.
func (g *Game) stateLocked() GameState {
	return g.stateForLocked(g.playerColor)
}

// stateForLocked builds a viewer-specific JSON state. In multiplayer games
// each player only receives legal moves for their own side.
// The caller must hold g.mu.
func (g *Game) stateForLocked(viewer chess.Color) GameState {
	now := g.now()
	g.LastActivityAt = now
	g.syncClock(now)
	st := GameState{
		GameID:       g.ID,
		FEN:          g.pos.FEN(),
		Variant:      g.pos.Variant,
		WhiteChecks:  g.pos.WhiteChecks,
		BlackChecks:  g.pos.BlackChecks,
		Turn:         colorName(g.pos.STM),
		PlayerColor:  colorName(viewer),
		Difficulty:   g.Settings.Difficulty,
		TimeControl:  g.Settings.TimeControl,
		Persona:      g.Settings.Persona,
		PersonaName:  personaName(g.Settings.Persona),
		InCheck:      chess.InCheck(&g.pos),
		Moves:        append([]string(nil), g.san...),
		BerserkWhite: g.berserkWhite,
		BerserkBlack: g.berserkBlack,
		Series:       g.seriesStateLocked(),
	}
	if st.Moves == nil {
		st.Moves = []string{}
	}
	if g.pos.Variant == "" || g.pos.Variant == string(chess.VariantStandard) {
		opening := g.opening
		if found, ok := ai.LookupOpening(st.FEN); ok {
			opening = found
		}
		st.EcoCode, st.OpeningName = opening.Code, opening.Name
	}
	flat := g.pos.FlatBoard()
	for i, pc := range flat {
		st.Board[i] = int8(pc)
	}
	if g.pos.IsCrazyhouse() {
		st.Pockets = &PocketState{
			White: g.pos.PocketPieces(chess.White),
			Black: g.pos.PocketPieces(chess.Black),
		}
	}
	if len(g.history) > 0 {
		last := g.history[len(g.history)-1]
		st.LastMove = moveJSONFor(last, g.san[len(g.san)-1])
	}
	switch {
	case !g.result.Over:
		st.Status = "playing"
	case g.result.Winner == chess.White:
		st.Status = "white_won"
	case g.result.Winner == chess.Black:
		st.Status = "black_won"
	default:
		st.Status = "draw"
	}
	st.ResultReason = g.result.Reason
	ev, ok := g.evalCache[g.pos.Hash]
	if !ok {
		ev = ai.EvaluatePosition(&g.pos)
		cacheEvaluation(g, g.pos.Hash, ev)
	}
	depth := 0
	if g.deepEvalHash == g.pos.Hash {
		ev = g.deepEval
		depth = g.deepEvalDepth
	}
	shown := g.smoothEvaluationLocked(ev, depth)
	st.Evaluation = EvaluationJSON{
		Centipawns: shown.Centipawns,
		Mate:       shown.Mate,
		Depth:      depth,
		Pending:    g.evalPending,
	}
	if g.deepEvalHash == g.pos.Hash && g.deepBestMove != (chess.Move{}) {
		clone := g.pos.Clone()
		san := chess.MoveToSAN(&clone, g.deepBestMove)
		st.Evaluation.BestMove = moveJSONFor(g.deepBestMove, san)
	}
	if initial, err := chess.FromFEN(g.initialFEN); err == nil {
		mat := chess.MaterialOf(&g.pos, &initial)
		st.Material = MaterialJSON{
			Advantage:     mat.Advantage,
			CapturedWhite: mat.CapturedWhite,
			CapturedBlack: mat.CapturedBlack,
		}
	}
	st.Clocks = ClockState{
		White:     g.clock.Remaining[0].Milliseconds(),
		Black:     g.clock.Remaining[1].Milliseconds(),
		Active:    colorName(g.clock.Active),
		ServerNow: now.UnixNano(),
		Unlimited: g.clock.Base == 0 && g.clock.Increments[0] == 0 && g.clock.Increments[1] == 0,
		Running:   g.clock.Running,
	}
	if !g.result.Over && g.pos.STM == viewer {
		for _, m := range chess.GenerateLegalMoves(&g.pos) {
			move := MoveJSON{To: squareString(m.To), SAN: chess.MoveToSAN(&g.pos, m)}
			if m.IsDrop() {
				move.Drop = chess.PieceLetter(m.Promo)
			} else {
				move.From = squareString(m.From)
			}
			st.LegalMoves = append(st.LegalMoves, move)
		}
	}
	if st.LegalMoves == nil {
		st.LegalMoves = []MoveJSON{}
	}
	st.PGN = g.pgnLocked()
	return st
}

func (g *Game) pgnLocked() string {
	var white, black string
	if g.multiplayer {
		white, black = "Host", "Guest"
		if g.playerColor == chess.Black {
			white, black = "Guest", "Host"
		}
	} else if g.playerColor == chess.White {
		white, black = "Human", "Engine ("+g.level.Name+")"
	} else {
		white, black = "Engine ("+g.level.Name+")", "Human"
	}
	start, blackFirst := 1, false
	if pos, err := chess.FromFEN(g.initialFEN); err == nil {
		start = pos.Fullmove
		blackFirst = pos.STM == chess.Black
	}
	variant := g.pos.Variant
	standard := chess.NewGame()
	fen := ""
	if variant != "" && variant != string(chess.VariantStandard) {
		fen = g.initialFEN
	} else if g.initialFEN != standard.FEN() {
		fen = g.initialFEN
	}
	opening := g.opening
	if found, ok := ai.LookupOpening(g.pos.FEN()); ok {
		opening = found
	} else if opening.Code == "" {
		if found, foundInitial := ai.LookupOpening(g.initialFEN); foundInitial {
			opening = found
		}
	}
	date := g.createdAt
	if date.IsZero() {
		date = time.Now()
	}
	termination := ""
	if g.result.Over {
		termination = g.result.Reason
	}
	return chess.ExportPGN(chess.PGNInfo{
		Date:        date.Format("2006.01.02"),
		White:       white,
		Black:       black,
		Result:      chess.ResultString(g.result),
		Moves:       g.san,
		StartMove:   start,
		StartBlack:  blackFirst,
		Variant:     variant,
		FEN:         fen,
		ECO:         opening.Code,
		Opening:     opening.Name,
		Termination: termination,
		TimeControl: g.Settings.TimeControl,
	})
}

func squareString(s chess.Square) string { return chess.SquareName(s) }

// moveJSONFor is the single projection for last/evaluation moves. Pocket drops
// have no origin square, so they carry an empty from and a drop piece letter;
// emitting squareString(NoSquare) would leak the off-board "h0".
func moveJSONFor(m chess.Move, san string) *MoveJSON {
	out := &MoveJSON{To: squareString(m.To), SAN: san}
	if m.IsDrop() {
		out.Drop = chess.PieceLetter(m.Promo)
	} else {
		out.From = squareString(m.From)
	}
	return out
}

// findLegalMove matches a from/to/promotion triple against the legal moves in
// the current position. It is shared by the AI and multiplayer move handlers
// so both paths enforce identical, engine-authoritative validation.
func (g *Game) findLegalMove(from, to chess.Square, promo chess.Piece) *chess.Move {
	for _, m := range chess.GenerateLegalMoves(&g.pos) {
		if m.From != from || m.To != to {
			continue
		}
		if m.Flags.Has(chess.FlagPromotion) {
			if m.Promo == promo {
				mm := m
				return &mm
			}
		} else if promo == chess.Empty {
			mm := m
			return &mm
		}
	}
	return nil
}

// findLegalDrop matches a Crazyhouse drop by piece kind and destination.
func (g *Game) findLegalDrop(to chess.Square, piece chess.Piece) *chess.Move {
	if !g.pos.IsCrazyhouse() || piece == chess.Empty {
		return nil
	}
	for _, m := range chess.GenerateLegalMoves(&g.pos) {
		if m.IsDrop() && m.To == to && m.Promo == piece {
			mm := m
			return &mm
		}
	}
	return nil
}

func promotionPiece(name string) chess.Piece {
	switch strings.ToLower(name) {
	case "q":
		return chess.Queen
	case "r":
		return chess.Rook
	case "b":
		return chess.Bishop
	case "n":
		return chess.Knight
	}
	return chess.Empty
}
