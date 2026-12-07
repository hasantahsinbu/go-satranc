package ai

import (
	"bufio"
	"fmt"
	"io"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/chess"
)

// Version is the engine/application version advertised over UCI.
const Version = "9.0"

const uciInfiniteHorizon = 24 * time.Hour
const uciBookPlies = 10

type uciSearchKind int

const (
	uciSearchIdle uciSearchKind = iota
	uciSearchDepth
	uciSearchNodes
	uciSearchClock
	uciSearchInfinite
)

type uciEngine struct {
	out *bufio.Writer

	writeMu  sync.Mutex
	writeErr error

	debug    bool
	threads  int
	ownBook  bool
	variant  string
	chess960 bool

	pos     chess.Position
	history map[uint64]int

	searchMu     sync.Mutex
	searching    bool
	searchCancel chan struct{}
	searchDone   chan struct{}
	cancelClosed bool
}

func newUCIEngine(stdout, stderr io.Writer) *uciEngine {
	e := &uciEngine{
		out:      bufio.NewWriter(stdout),
		threads:  1,
		ownBook:  true,
		variant:  string(chess.VariantStandard),
		chess960: false,
		history:  make(map[uint64]int),
	}
	e.resetPosition()
	return e
}

func (e *uciEngine) send(line string) {
	e.writeMu.Lock()
	defer e.writeMu.Unlock()
	if e.writeErr != nil {
		return
	}
	if _, err := fmt.Fprintln(e.out, line); err != nil {
		e.writeErr = err
		return
	}
	if err := e.out.Flush(); err != nil {
		e.writeErr = err
	}
}

func (e *uciEngine) infoString(msg string) {
	e.send("info string " + msg)
}

func (e *uciEngine) debugString(msg string) {
	if e.debug {
		e.infoString(msg)
	}
}

func (e *uciEngine) variantStart() chess.Position {
	switch e.variant {
	case string(chess.VariantChess960):
		return chess.Chess960StartPosition(518)
	case string(chess.VariantThreeCheck):
		return chess.NewThreeCheckGame()
	case string(chess.VariantKOTH):
		return chess.NewKOTHGame()
	case string(chess.VariantAtomic):
		return chess.NewAtomicGame()
	case string(chess.VariantCrazyhouse):
		return chess.NewCrazyhouseGame()
	case string(chess.VariantAntichess):
		return chess.NewAntichessGame()
	default:
		return chess.NewGame()
	}
}

func (e *uciEngine) resetPosition() {
	e.pos = e.variantStart()
	e.history = map[uint64]int{e.pos.Hash: 1}
}

func uciVariantName(name string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "standard", "normal":
		return string(chess.VariantStandard), true
	case "chess960", "fischerandom", "fischer-random", "fischer random":
		return string(chess.VariantChess960), true
	case "threecheck", "three-check", "three_check", "3check", "3-check":
		return string(chess.VariantThreeCheck), true
	case "kingofthehill", "king-of-the-hill", "king_of_the_hill", "king of the hill", "koth":
		return string(chess.VariantKOTH), true
	case "atomic":
		return string(chess.VariantAtomic), true
	case "crazyhouse", "crazy-house", "crazy_house":
		return string(chess.VariantCrazyhouse), true
	case "antichess", "anti-chess", "anti_chess", "anti", "giveaway", "give-away",
		"give_away", "loser", "losing", "suicide":
		return string(chess.VariantAntichess), true
	}
	return "", false
}

// RunUCI runs a standalone UCI engine over stdin/stdout until quit or EOF.
// Only protocol lines are written to stdout; diagnostics go to stderr.
func RunUCI(stdin io.Reader, stdout, stderr io.Writer) int {
	e := newUCIEngine(stdout, stderr)
	scanner := bufio.NewScanner(stdin)
	scanner.Buffer(make([]byte, 0, 4096), 1<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if e.handle(line) {
			break
		}
	}
	e.shutdown()
	e.writeMu.Lock()
	err := e.writeErr
	if err == nil {
		err = e.out.Flush()
	}
	e.writeMu.Unlock()
	if err != nil {
		return 1
	}
	return 0
}

// handle processes one command. It returns true when the engine must quit.
func (e *uciEngine) handle(line string) bool {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return false
	}
	cmd := strings.ToLower(fields[0])
	switch cmd {
	case "uci":
		e.send("id name go-satranc " + Version)
		e.send("id author go-satranc")
		e.send("option name Hash type spin default 16 min 1 max 1024")
		e.send("option name Threads type spin default 1 min 1 max 4")
		e.send("option name OwnBook type check default true")
		e.send("option name UCI_Chess960 type check default false")
		e.send("option name UCI_Variant type combo default standard var standard var chess960 var threecheck var kingofthehill var atomic var crazyhouse var antichess")
		e.send("uciok")
	case "isready":
		e.send("readyok")
	case "debug":
		if len(fields) < 2 {
			e.infoString("debug expects on or off")
			return false
		}
		switch strings.ToLower(fields[1]) {
		case "on":
			e.debug = true
			e.debugString("debug on")
		case "off":
			e.debug = false
		default:
			e.infoString("unknown debug value: " + fields[1])
		}
	case "setoption":
		e.handleSetOption(line)
	case "ucinewgame":
		e.stopSearch()
		ClearTT()
		e.resetPosition()
		e.debugString("new game")
	case "position":
		e.handlePosition(fields)
	case "go":
		e.handleGo(fields)
	case "stop":
		e.stopSearch()
	case "quit":
		e.shutdown()
		return true
	case "register", "ponderhit":
		// Accepted for compatibility; pondering is not used.
	default:
		e.infoString("unknown command: " + cmd)
	}
	return false
}

// handleSetOption parses "setoption name <Name> [value <Value>]".
func (e *uciEngine) handleSetOption(line string) {
	fields := strings.Fields(line)
	nameIdx, valueIdx := -1, len(fields)
	for i := 1; i < len(fields); i++ {
		switch strings.ToLower(fields[i]) {
		case "name":
			if nameIdx < 0 {
				nameIdx = i + 1
			}
		case "value":
			if nameIdx >= 0 {
				valueIdx = i
				i = len(fields)
			}
		}
	}
	if nameIdx < 0 || nameIdx > len(fields) {
		e.infoString("setoption requires a name")
		return
	}
	if valueIdx > len(fields) {
		valueIdx = len(fields)
	}
	if valueIdx < nameIdx {
		valueIdx = nameIdx
	}
	name := strings.ToLower(strings.Join(fields[nameIdx:valueIdx], " "))
	value := strings.Join(fields[valueIdx:], " ")
	if valueIdx < len(fields) && strings.EqualFold(fields[valueIdx], "value") {
		value = strings.Join(fields[valueIdx+1:], " ")
	}

	switch name {
	case "hash":
		mb, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			e.infoString("invalid Hash value: " + value)
			return
		}
		if mb < 1 {
			mb = 1
		}
		if mb > 1024 {
			mb = 1024
		}
		e.searchMu.Lock()
		busy := e.searching
		e.searchMu.Unlock()
		if busy {
			e.infoString("cannot change Hash during search")
			return
		}
		if err := ConfigureTTMemoryMB(mb); err != nil {
			e.infoString("cannot set Hash: " + err.Error())
			return
		}
		if mb != atoiSafe(value) {
			e.infoString(fmt.Sprintf("Hash clamped to %d MB", mb))
		}
	case "threads":
		n, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			e.infoString("invalid Threads value: " + value)
			return
		}
		if n < 1 {
			n = 1
		}
		if n > MaxSearchWorkers {
			n = MaxSearchWorkers
		}
		if cores := runtime.NumCPU(); cores > 0 && n > cores {
			n = cores
		}
		e.threads = n
		if n != atoiSafe(value) {
			e.infoString(fmt.Sprintf("Threads clamped to %d", n))
		}
	case "ownbook":
		on, ok := parseUCICheck(value)
		if !ok {
			e.infoString("invalid OwnBook value: " + value)
			return
		}
		e.ownBook = on
		SetBookEnabled(on && e.variant == string(chess.VariantStandard))
	case "uci_variant":
		variant, ok := uciVariantName(value)
		if !ok {
			e.infoString("unknown variant: " + value)
			return
		}
		e.stopSearch()
		e.variant = variant
		e.resetPosition()
		SetBookEnabled(e.ownBook && variant == string(chess.VariantStandard))
		e.debugString("variant " + variant)
	case "uci_chess960":
		on, ok := parseUCICheck(value)
		if !ok {
			e.infoString("invalid UCI_Chess960 value: " + value)
			return
		}
		e.chess960 = on
	default:
		e.infoString("unknown option: " + name)
	}
}

func atoiSafe(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

func parseUCICheck(value string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true", "1", "yes", "on":
		return true, true
	case "false", "0", "no", "off":
		return false, true
	}
	return false, false
}

// handlePosition applies "position startpos|fen ... [moves ...]".
func (e *uciEngine) handlePosition(fields []string) {
	if len(fields) < 2 {
		e.infoString("position requires startpos or fen")
		return
	}
	pos := chess.Position{}
	var err error
	moveIdx := -1
	switch strings.ToLower(fields[1]) {
	case "startpos":
		pos = e.variantStart()
		for i := 2; i < len(fields); i++ {
			if strings.EqualFold(fields[i], "moves") {
				moveIdx = i + 1
				break
			}
		}
	case "fen":
		fenEnd := len(fields)
		for i := 2; i < len(fields); i++ {
			if strings.EqualFold(fields[i], "moves") {
				fenEnd = i
				moveIdx = i + 1
				break
			}
		}
		if fenEnd <= 2 {
			e.infoString("position fen requires a FEN")
			return
		}
		fen := strings.Join(fields[2:fenEnd], " ")
		pos, err = chess.FromFEN(fen)
		if err != nil {
			e.infoString("invalid position: " + err.Error())
			return
		}
		pos = e.applyEngineVariant(pos)
	default:
		e.infoString("position requires startpos or fen")
		return
	}
	history := map[uint64]int{pos.Hash: 1}
	if moveIdx >= 0 {
		for i := moveIdx; i < len(fields); i++ {
			mv, ok := e.parseUCIMove(&pos, fields[i])
			if !ok {
				e.infoString(fmt.Sprintf("illegal move at ply %d: %s", i-moveIdx+1, fields[i]))
				break
			}
			chess.MakeMove(&pos, mv)
			history[pos.Hash]++
		}
	}
	e.pos = pos
	e.history = history
}

// applyEngineVariant fills in a variant selected by UCI_Variant when the FEN
// itself does not carry a marker. Explicit FEN markers always win.
func (e *uciEngine) applyEngineVariant(pos chess.Position) chess.Position {
	if pos.Variant != "" && pos.Variant != string(chess.VariantStandard) {
		return pos
	}
	if e.variant == string(chess.VariantStandard) {
		return pos
	}
	pos.Variant = e.variant
	switch e.variant {
	case string(chess.VariantAntichess):
		pos.Castling = 0
		pos.RookFrom = [2][2]chess.Square{}
	case string(chess.VariantChess960):
		pos.DeriveChess960Rooks()
	}
	pos.Hash = pos.ComputeHash()
	return pos
}

// parseUCIMove resolves one UCI token against the legal moves of pos. It
// understands drops, promotions (including Antichess =K) and Chess960
// king-to-rook castling notation.
func (e *uciEngine) parseUCIMove(pos *chess.Position, token string) (chess.Move, bool) {
	token = strings.TrimSpace(token)
	if token == "" {
		return chess.Move{}, false
	}
	legal := chess.GenerateLegalMoves(pos)
	if at := strings.IndexByte(token, '@'); at > 0 {
		if len(token) != at+3 {
			return chess.Move{}, false
		}
		piece := chess.PieceFromLetter(token[:at])
		to := chess.ParseSquare(token[at+1:])
		if piece == chess.Empty || piece == chess.King || !to.Valid() {
			return chess.Move{}, false
		}
		for _, m := range legal {
			if m.IsDrop() && m.To == to && m.Promo == piece {
				return m, true
			}
		}
		return chess.Move{}, false
	}
	if len(token) != 4 && len(token) != 5 {
		return chess.Move{}, false
	}
	from := chess.ParseSquare(token[:2])
	to := chess.ParseSquare(token[2:4])
	if !from.Valid() || !to.Valid() {
		return chess.Move{}, false
	}
	var promo chess.Piece
	if len(token) == 5 {
		switch token[4] {
		case 'q', 'Q':
			promo = chess.Queen
		case 'r', 'R':
			promo = chess.Rook
		case 'b', 'B':
			promo = chess.Bishop
		case 'n', 'N':
			promo = chess.Knight
		case 'k', 'K':
			promo = chess.King
		default:
			return chess.Move{}, false
		}
	}
	// Chess960 king-to-rook notation names the rook square as the target.
	if e.chess960 && promo == chess.Empty {
		if moving := pos.Board[from]; moving == chess.Empty || chess.PieceType(moving) != chess.King {
			// Not a king move; fall through to the ordinary matcher.
		} else {
			if target := pos.Board[to]; target != chess.Empty && chess.PieceType(target) == chess.Rook &&
				pieceColorOf(target) == pos.STM {
				ci := colorIndex(pos.STM)
				for _, m := range legal {
					if !m.Flags.Has(chess.FlagCastleK) && !m.Flags.Has(chess.FlagCastleQ) {
						continue
					}
					if m.From != from {
						continue
					}
					side := 1
					rookFile := 0
					if m.Flags.Has(chess.FlagCastleK) {
						side = 0
						rookFile = 7
					}
					rook := chess.Square((int(from)>>4)*16 + rookFile)
					if pos.RookFrom[ci][side].Valid() {
						rook = pos.RookFrom[ci][side]
					}
					if rook == to {
						return m, true
					}
				}
			}
		}
	}
	for _, m := range legal {
		if m.From == from && m.To == to && m.Promo == promo {
			return m, true
		}
	}
	return chess.Move{}, false
}

type uciLimits struct {
	depth       int
	movetime    time.Duration
	wtime       time.Duration
	btime       time.Duration
	winc        time.Duration
	binc        time.Duration
	nodes       uint64
	infinite    bool
	ponder      bool
	searchMoves []string
	hasClock    bool
}

func (e *uciEngine) handleGo(fields []string) {
	limits := parseUCIGo(fields)
	e.stopSearch()

	cfg := Levels[9]
	cfg.Workers = e.threads
	cfg.ExactRootScores = false
	cfg.Randomness = 0
	cfg.NoiseCP = 0
	cfg.RandomLegalRate = 0
	cfg.SampleRate = 0
	cfg.SelectionMode = SelectBest
	cfg.Seed = 0
	cfg.MaxDepth = 64
	if limits.depth > 0 {
		cfg.MaxDepth = limits.depth
	}

	now := time.Now()
	deadline := now.Add(uciInfiniteHorizon)
	kind := uciSearchInfinite
	switch {
	case limits.movetime > 0:
		deadline = now.Add(limits.movetime)
		kind = uciSearchClock
	case limits.hasClock:
		remaining, increment := limits.wtime, limits.winc
		if e.pos.STM == chess.Black {
			remaining, increment = limits.btime, limits.binc
		}
		budget := TimeBudgetForClock(remaining, increment, cfg)
		if budget <= 0 {
			budget = cfg.TimeBudget
		}
		deadline = now.Add(budget)
		kind = uciSearchClock
	case limits.depth > 0:
		kind = uciSearchDepth
	case limits.nodes > 0:
		kind = uciSearchNodes
	}
	if limits.infinite || limits.ponder {
		deadline = now.Add(uciInfiniteHorizon)
		kind = uciSearchInfinite
	}

	var searchMoves []chess.Move
	for _, raw := range limits.searchMoves {
		mv, ok := e.parseUCIMove(&e.pos, raw)
		if !ok {
			e.infoString("illegal searchmoves entry: " + raw)
			continue
		}
		searchMoves = append(searchMoves, mv)
	}
	// Opening book is only used for game-style searches; explicit depth/node
	// analysis must actually search so UCI GUIs get depth-limited info lines.
	useBook := e.ownBook && e.variant == string(chess.VariantStandard) &&
		kind == uciSearchClock && limits.movetime == 0 && limits.hasClock

	e.searchMu.Lock()
	if e.searching {
		e.searchMu.Unlock()
		e.infoString("search already running")
		return
	}
	cancel := make(chan struct{})
	done := make(chan struct{})
	e.searching = true
	e.searchCancel = cancel
	e.searchDone = done
	e.cancelClosed = false
	pos := e.pos
	history := make(map[uint64]int, len(e.history))
	for k, v := range e.history {
		history[k] = v
	}
	e.searchMu.Unlock()

	go e.runSearch(pos, cfg, deadline, cancel, done, history, limits, searchMoves, useBook)
}

func parseUCIGo(fields []string) uciLimits {
	var l uciLimits
	for i := 1; i < len(fields); i++ {
		key := strings.ToLower(fields[i])
		next := func() (string, bool) {
			if i+1 >= len(fields) {
				return "", false
			}
			i++
			return fields[i], true
		}
		switch key {
		case "depth":
			if v, ok := next(); ok {
				l.depth = atoiSafe(v)
			}
		case "movetime":
			if v, ok := next(); ok {
				l.movetime = time.Duration(atoiSafe(v)) * time.Millisecond
			}
		case "wtime":
			if v, ok := next(); ok {
				l.wtime = time.Duration(atoiSafe(v)) * time.Millisecond
				l.hasClock = true
			}
		case "btime":
			if v, ok := next(); ok {
				l.btime = time.Duration(atoiSafe(v)) * time.Millisecond
				l.hasClock = true
			}
		case "winc":
			if v, ok := next(); ok {
				l.winc = time.Duration(atoiSafe(v)) * time.Millisecond
			}
		case "binc":
			if v, ok := next(); ok {
				l.binc = time.Duration(atoiSafe(v)) * time.Millisecond
			}
		case "nodes":
			if v, ok := next(); ok && atoiSafe(v) > 0 {
				l.nodes = uint64(atoiSafe(v))
			}
		case "infinite":
			l.infinite = true
		case "ponder":
			l.ponder = true
		case "searchmoves":
			for i+1 < len(fields) {
				n := strings.ToLower(fields[i+1])
				switch n {
				case "depth", "movetime", "wtime", "btime", "winc", "binc", "nodes", "infinite", "ponder", "searchmoves":
					i = len(fields)
					continue
				}
				i++
				l.searchMoves = append(l.searchMoves, fields[i])
			}
		}
	}
	return l
}

func (e *uciEngine) runSearch(pos chess.Position, cfg Level, deadline time.Time, cancel, done chan struct{},
	history map[uint64]int, limits uciLimits, searchMoves []chess.Move, useBook bool) {
	defer close(done)
	defer func() {
		e.searchMu.Lock()
		e.searching = false
		e.searchCancel = nil
		e.searchDone = nil
		e.searchMu.Unlock()
	}()

	moves := chess.GenerateLegalMoves(&pos)
	if len(moves) == 0 {
		e.send("info depth 0 score mate 0")
		e.send("bestmove 0000")
		return
	}
	if len(searchMoves) > 0 {
		moves = filterUCIMoves(moves, searchMoves)
		if len(moves) == 0 {
			e.infoString("searchmoves contains no legal move")
			moves = chess.GenerateLegalMoves(&pos)
		}
	}

	if useBook && pos.Fullmove <= uciBookPlies {
		if mv, ok := BookMoveWithHistory(pos, history); ok && uciContainsMove(moves, mv) {
			e.send(fmt.Sprintf("info depth 0 seldepth 0 score cp 0 nodes 0 nps 0 time 0 hashfull %d multipv 1 pv %s",
				ttHashFullPermill(), moveUCI(mv)))
			e.send("bestmove " + moveUCI(mv))
			return
		}
	}

	lastPV := []string(nil)
	reported := false
	opts := SearchOptions{
		MaxNodes: limits.nodes,
		Reporter: func(info SearchInfo) {
			reported = true
			if len(info.PV) > 0 {
				lastPV = append(lastPV[:0], info.PV...)
			}
			e.sendSearchInfo(info)
		},
	}
	res := SearchDetailedWithOptions(pos, cfg, deadline, cancel, history, opts)
	if res.Move == (chess.Move{}) {
		res.Move = legalFallback(pos)
	}
	if len(moves) > 0 && !uciContainsMove(moves, res.Move) {
		res.Move = moves[0]
	}
	if res.Move == (chess.Move{}) {
		e.send("info depth 0 score mate 0")
		e.send("bestmove 0000")
		return
	}
	if !reported {
		mate := mateInFromScore(res.Score)
		if mate != 0 {
			e.send(fmt.Sprintf("info depth %d score mate %d multipv 1 pv %s", res.Depth, mate, moveUCI(res.Move)))
		} else {
			e.send(fmt.Sprintf("info depth %d score cp %d nodes %d multipv 1 pv %s", res.Depth, res.Score, res.Nodes, moveUCI(res.Move)))
		}
	}
	// `go infinite`/`ponder` must wait for stop unless a proven mate/terminal
	// result ended the search early.
	if (limits.infinite || limits.ponder) && res.Score < mateThreshold && res.Score > -mateThreshold {
		select {
		case <-cancel:
		case <-time.After(uciInfiniteHorizon):
		}
	}
	ponder := ""
	if len(lastPV) >= 2 {
		after := pos.Clone()
		chess.MakeMove(&after, res.Move)
		if mv, ok := e.parseUCIMove(&after, lastPV[1]); ok {
			ponder = " ponder " + moveUCI(mv)
		}
	}
	e.send("bestmove " + moveUCI(res.Move) + ponder)
}

func (e *uciEngine) sendSearchInfo(info SearchInfo) {
	score := fmt.Sprintf("cp %d", info.Score)
	if info.Mate != 0 {
		score = fmt.Sprintf("mate %d", info.Mate)
	}
	line := fmt.Sprintf("info depth %d seldepth %d score %s nodes %d nps %d time %d hashfull %d multipv 1",
		info.Depth, info.SelDepth, score, info.Nodes, info.NPS, info.TimeMS, info.HashFull)
	if len(info.PV) > 0 {
		line += " pv " + strings.Join(info.PV, " ")
	}
	e.send(line)
}

func filterUCIMoves(legal, allowed []chess.Move) []chess.Move {
	set := make(map[chess.Move]bool, len(allowed))
	for _, m := range allowed {
		set[m] = true
	}
	out := make([]chess.Move, 0, len(allowed))
	for _, m := range legal {
		if set[m] {
			out = append(out, m)
		}
	}
	return out
}

func uciContainsMove(moves []chess.Move, mv chess.Move) bool {
	for _, m := range moves {
		if m == mv {
			return true
		}
	}
	return false
}

// stopSearch asks the active search to finish and waits for its single
// bestmove. A later stop/quit is a no-op.
func (e *uciEngine) stopSearch() {
	e.searchMu.Lock()
	if !e.searching || e.searchCancel == nil || e.cancelClosed {
		e.searchMu.Unlock()
		return
	}
	cancel := e.searchCancel
	done := e.searchDone
	e.cancelClosed = true
	close(cancel)
	e.searchMu.Unlock()
	<-done
}

func (e *uciEngine) shutdown() {
	e.searchMu.Lock()
	if !e.searching || e.searchCancel == nil || e.cancelClosed {
		e.searchMu.Unlock()
		return
	}
	cancel := e.searchCancel
	done := e.searchDone
	e.cancelClosed = true
	close(cancel)
	e.searchMu.Unlock()
	<-done
}
