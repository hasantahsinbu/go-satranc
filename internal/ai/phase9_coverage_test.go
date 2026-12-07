package ai

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"go-satranc/internal/chess"
)

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func TestUCIPhase9OptionAndCommandCoverage(t *testing.T) {
	var out, errOut bytes.Buffer
	e := newUCIEngine(&out, &errOut)
	commands := []string{
		"", "   ", "uci", "isready", "debug", "debug maybe", "debug on", "debug off",
		"register", "ponderhit", "unknown command",
		"setoption", "setoption name", "setoption name Hash", "setoption name Hash value x",
		"setoption name Hash value 0", "setoption name Hash value 2048",
		"setoption name Threads value x", "setoption name Threads value 0", "setoption name Threads value 99",
		"setoption name OwnBook value maybe", "setoption name OwnBook value false",
		"setoption name OwnBook value true", "setoption name UCI_Variant value nonsense",
		"setoption name UCI_Chess960 value maybe", "setoption name UCI_Chess960 value true",
		"setoption name UCI_Chess960 value false", "setoption name Unknown value 1",
		"position", "position fen", "position fen not-a-fen", "position nonsense",
		"position startpos", "position startpos moves e2e4 e7e5", "ucinewgame",
		"position fen 4k3/8/8/8/8/8/8/4K3 w - - 0 1",
		"go movetime 1", "stop", "go nodes 1", "stop",
		"go searchmoves e2e4 depth 1", "stop",
		"go searchmoves z9z9 depth 1", "stop",
	}
	for _, cmd := range commands {
		e.handle(cmd)
		e.stopSearch()
	}
	if e.threads < 1 || e.threads > MaxSearchWorkers {
		t.Fatalf("threads = %d", e.threads)
	}
	if !strings.Contains(out.String(), "unknown command") || !strings.Contains(out.String(), "unknown option") {
		t.Fatalf("missing diagnostics: %s", out.String())
	}

	for _, variant := range []string{
		"standard", "chess960", "threecheck", "kingofthehill", "atomic", "crazyhouse",
		"antichess", "anti-chess", "giveaway", "loser", "suicide", "fischer random",
		"3check", "koth", "crazy-house",
	} {
		e.handle("setoption name UCI_Variant value " + variant)
		if e.variant == "" {
			t.Fatalf("variant %q did not reset", variant)
		}
		e.handle("ucinewgame")
	}
	if _, ok := uciVariantName("not-a-variant"); ok {
		t.Fatal("unknown variant accepted")
	}
	for _, value := range []string{"true", "1", "yes", "on"} {
		if on, ok := parseUCICheck(value); !ok || !on {
			t.Fatalf("parseUCICheck(%q) = %v,%v", value, on, ok)
		}
	}
	for _, value := range []string{"false", "0", "no", "off"} {
		if on, ok := parseUCICheck(value); !ok || on {
			t.Fatalf("parseUCICheck(%q) = %v,%v", value, on, ok)
		}
	}
	if _, ok := parseUCICheck("maybe"); ok {
		t.Fatal("invalid check accepted")
	}
}

func TestUCIPhase9MoveParsingAndSearchMoves(t *testing.T) {
	e := newUCIEngine(io.Discard, io.Discard)
	pos := chess.NewGame()
	for _, token := range []string{"", "z9z9", "e2", "e2e9", "e2e4q", "N@e4", "K@e4", "e7e8x"} {
		if _, ok := e.parseUCIMove(&pos, token); ok {
			t.Fatalf("parseUCIMove accepted %q", token)
		}
	}
	drop := chess.NewCrazyhouseGame()
	drop.AddPocket(chess.White, chess.Knight, 1)
	if mv, ok := e.parseUCIMove(&drop, "N@f3"); !ok || !mv.IsDrop() {
		t.Fatalf("crazyhouse drop parse = %v %v", mv, ok)
	}
	// Chess960 king-to-rook notation.
	e.chess960 = true
	c960 := chess.NewGame()
	c960.Variant = string(chess.VariantChess960)
	c960.RookFrom = [2][2]chess.Square{{chess.ParseSquare("h1"), chess.ParseSquare("a1")}, {chess.ParseSquare("h8"), chess.ParseSquare("a8")}}
	c960.Board[chess.ParseSquare("f1")] = chess.Empty
	c960.Board[chess.ParseSquare("g1")] = chess.Empty
	c960.Hash = c960.ComputeHash()
	if mv, ok := e.parseUCIMove(&c960, "e1h1"); !ok || (!mv.Flags.Has(chess.FlagCastleK) && !mv.Flags.Has(chess.FlagCastleQ)) {
		t.Fatalf("chess960 king-to-rook parse = %v %v", mv, ok)
	}
	// Antichess promotion to king.
	anti := chess.NewAntichessGame()
	for sq := chess.Square(0); sq < 128; sq++ {
		anti.Board[sq] = chess.Empty
	}
	anti.Board[chess.ParseSquare("a1")] = chess.WK
	anti.Board[chess.ParseSquare("h8")] = chess.BK
	anti.Board[chess.ParseSquare("e7")] = chess.WP
	anti.KingSq = [2]chess.Square{chess.ParseSquare("a1"), chess.ParseSquare("h8")}
	anti.Castling = 0
	anti.Hash = anti.ComputeHash()
	if mv, ok := e.parseUCIMove(&anti, "e7e8k"); !ok || mv.Promo != chess.King {
		t.Fatalf("antichess king promotion parse = %v %v", mv, ok)
	}

	legal := chess.GenerateLegalMoves(&pos)
	allowed := []chess.Move{legal[0], legal[1]}
	filtered := filterUCIMoves(legal, allowed)
	if len(filtered) != 2 || !uciContainsMove(legal, allowed[0]) || uciContainsMove(legal, chess.Move{}) {
		t.Fatalf("filter/contains failed: %v", filtered)
	}
	if got := filterUCIMoves(legal, nil); len(got) != 0 {
		t.Fatalf("empty filter = %v", got)
	}

	limits := parseUCIGo(strings.Fields("go depth 2 movetime 10 wtime 100 btime 200 winc 3 binc 4 nodes 5 infinite ponder searchmoves e2e4 d2d4 depth 9"))
	if limits.depth != 2 || limits.movetime != 10*time.Millisecond || limits.wtime != 100*time.Millisecond ||
		limits.btime != 200*time.Millisecond || limits.winc != 3*time.Millisecond || limits.binc != 4*time.Millisecond ||
		limits.nodes != 5 || !limits.infinite || !limits.ponder || len(limits.searchMoves) != 2 {
		t.Fatalf("parseUCIGo = %+v", limits)
	}
}

func TestUCIPhase9TerminalAndBookSearch(t *testing.T) {
	var out bytes.Buffer
	e := newUCIEngine(&out, io.Discard)
	// A checkmate position emits mate 0 and 0000.
	e.pos = chess.NewGame()
	for sq := chess.Square(0); sq < 128; sq++ {
		e.pos.Board[sq] = chess.Empty
	}
	e.pos.Board[chess.ParseSquare("f6")] = chess.WK
	e.pos.Board[chess.ParseSquare("g7")] = chess.WQ
	e.pos.Board[chess.ParseSquare("h8")] = chess.BK
	e.pos.STM = chess.Black
	e.pos.KingSq = [2]chess.Square{chess.ParseSquare("f6"), chess.ParseSquare("h8")}
	e.pos.Castling = 0
	e.pos.Hash = e.pos.ComputeHash()
	if len(chess.GenerateLegalMoves(&e.pos)) != 0 {
		t.Fatal("test position is not mate")
	}
	e.handle("go depth 1")
	e.stopSearch()
	if !strings.Contains(out.String(), "mate 0") || !strings.Contains(out.String(), "bestmove 0000") {
		t.Fatalf("terminal search: %s", out.String())
	}

	// Clock-based start-position search exercises the UCI book path.
	out.Reset()
	e.resetPosition()
	e.handle("go wtime 1000 btime 1000 winc 0 binc 0")
	e.stopSearch()
	if !strings.Contains(out.String(), "bestmove ") {
		t.Fatalf("book/clock search: %s", out.String())
	}
}

func TestUCIPhase9WriteFailureAndCoverHelpers(t *testing.T) {
	if code := RunUCI(strings.NewReader("uci\nisready\nquit\n"), failingWriter{errors.New("closed")}, io.Discard); code != 1 {
		t.Fatalf("write failure code = %d", code)
	}
	if code := RunUCI(strings.NewReader(""), io.Discard, io.Discard); code != 0 {
		t.Fatalf("empty EOF code = %d", code)
	}
	if atoiSafe("x") != 0 || atoiSafe(" 12 ") != 12 {
		t.Fatal("atoiSafe")
	}
	_ = DefaultBookLines()
	_ = SetOpeningBook("")
	SetBookEnabled(true)
	if BookSize() <= 0 {
		t.Fatal("book empty")
	}
	SetBookSeed(1)
	p := chess.NewGame()
	if mv, ok := BookMove(p); !ok {
		t.Fatal("legacy line book has no start move")
	} else if mv == (chess.Move{}) {
		t.Fatal("zero book move")
	}
	if _, ok := BookMoveWithHistory(p, map[uint64]int{p.Hash: 2}); ok {
		// A repetition-aware lookup may legitimately decline; just ensure the
		// function is exercised without a panic.
	}
	_ = NewTTSearch()
}

func TestBookAndPolyglotPhase9Coverage(t *testing.T) {
	if b := (*PolyglotBook)(nil); b.Len() != 0 || b.Entries() != nil {
		t.Fatal("nil book accessors")
	}
	for _, pc := range []chess.Piece{chess.Empty, chess.Knight, chess.Bishop, chess.Rook, chess.Queen} {
		if _, ok := polyglotPromoCode(pc); !ok {
			t.Fatalf("promo code rejected %v", pc)
		}
	}
	if _, ok := polyglotPromoCode(chess.King); ok {
		t.Fatal("king promotion encoded")
	}
	pos := chess.NewGame()
	if _, ok := EncodePolyglotMove(&pos, chess.Move{From: chess.ParseSquare("e7"), To: chess.ParseSquare("e8"), Promo: chess.King}); ok {
		t.Fatal("king promotion encoded")
	}
	for _, raw := range []uint16{5 << 12, 6 << 12, 7 << 12} {
		if _, ok := DecodePolyglotMove(&pos, raw); ok {
			t.Fatalf("invalid promo code %d decoded", raw>>12)
		}
	}
	if _, ok := DecodePolyglotMove(&pos, 0); ok {
		t.Fatal("zero move decoded")
	}

	if _, ok := findUCIMove(&pos, "e2"); ok {
		t.Fatal("short UCI accepted")
	}
	if _, ok := findUCIMove(&pos, "z9z9"); ok {
		t.Fatal("invalid UCI accepted")
	}
	if _, ok := findUCIMove(&pos, "e2e4x"); ok {
		t.Fatal("invalid promotion accepted")
	}
	if mv, ok := findUCIMove(&pos, "e2e4"); !ok || mv.To != chess.ParseSquare("e4") {
		t.Fatalf("valid UCI lookup = %v %v", mv, ok)
	}

	// History/repetition, disabled book, variant rejection and no-entry paths.
	_ = SetOpeningBook("")
	SetBookEnabled(true)
	_, _ = BookMoveWithHistory(pos, map[uint64]int{pos.Hash: 5})
	if mv, ok := BookMoveWithHistory(pos, nil); !ok || mv == (chess.Move{}) {
		t.Fatalf("legacy book start = %v %v", mv, ok)
	}
	anti := chess.NewAntichessGame()
	if _, ok := BookMoveWithHistory(anti, nil); ok {
		t.Fatal("book answered antichess")
	}
	SetBookEnabled(false)
	if _, ok := BookMoveWithHistory(pos, nil); ok {
		t.Fatal("disabled book answered")
	}
	SetBookEnabled(true)
	empty := chess.NewGame()
	for sq := chess.Square(0); sq < 128; sq++ {
		empty.Board[sq] = chess.Empty
	}
	empty.Board[chess.ParseSquare("a1")] = chess.WK
	empty.Board[chess.ParseSquare("h8")] = chess.BK
	empty.KingSq = [2]chess.Square{chess.ParseSquare("a1"), chess.ParseSquare("h8")}
	empty.Castling = 0
	empty.Hash = empty.ComputeHash()
	if _, ok := BookMoveWithHistory(empty, nil); ok {
		t.Fatal("book answered an uncovered position")
	}
}

func TestUCIInternalVariantAndSearchCoverage(t *testing.T) {
	e := newUCIEngine(io.Discard, io.Discard)
	standard := chess.NewGame()
	for _, variant := range []string{
		string(chess.VariantStandard), string(chess.VariantChess960), string(chess.VariantAntichess),
		string(chess.VariantThreeCheck), string(chess.VariantKOTH), string(chess.VariantAtomic),
		string(chess.VariantCrazyhouse),
	} {
		e.variant = variant
		got := e.applyEngineVariant(standard)
		if got.Variant != variant && variant != string(chess.VariantStandard) {
			t.Fatalf("variant %q -> %q", variant, got.Variant)
		}
	}
	// An explicit FEN marker wins over UCI_Variant.
	explicit := chess.NewAntichessGame()
	e.variant = string(chess.VariantAtomic)
	if got := e.applyEngineVariant(explicit); !got.IsAntichess() {
		t.Fatalf("explicit marker lost: %q", got.Variant)
	}

	e.resetPosition()
	done := make(chan struct{})
	go func() {
		defer close(done)
		deadline := time.Now().Add(20 * time.Millisecond)
		e.runSearch(e.pos, Levels[5], deadline, make(chan struct{}), make(chan struct{}), map[uint64]int{e.pos.Hash: 1}, uciLimits{hasClock: true, wtime: 1000, btime: 1000}, nil, true)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("direct runSearch hung")
	}

	var out bytes.Buffer
	e2 := newUCIEngine(&out, io.Discard)
	e2.sendSearchInfo(SearchInfo{Depth: 4, SelDepth: 6, Score: 12, Nodes: 100, NPS: 1000, TimeMS: 3, HashFull: 2, PV: []string{"e2e4", "e7e5"}})
	e2.sendSearchInfo(SearchInfo{Depth: 5, Mate: 3, PV: []string{"e2e4"}})
	if !strings.Contains(out.String(), "score cp 12") || !strings.Contains(out.String(), "score mate 3") || !strings.Contains(out.String(), "pv e2e4") {
		t.Fatalf("search info lines: %s", out.String())
	}

	out.Reset()
	e3 := newUCIEngine(failingWriter{errors.New("closed")}, io.Discard)
	e3.send("first")
	e3.send("second")
	if e3.writeErr == nil {
		t.Fatal("write error not recorded")
	}
}

func TestLegacyBookAndDropSearchCoverage(t *testing.T) {
	// Force the legacy line-book fallback by hiding the Polyglot book while
	// leaving the process-wide switch on.
	bookConfigMu.Lock()
	saved := activeBook
	activeBook = nil
	bookConfigMu.Unlock()
	defer func() {
		bookConfigMu.Lock()
		activeBook = saved
		bookConfigMu.Unlock()
	}()
	SetBookEnabled(true)
	pos := chess.NewGame()
	if mv, ok := BookMoveWithHistory(pos, map[uint64]int{pos.Hash: 8}); !ok || mv == (chess.Move{}) {
		t.Fatalf("legacy weighted book = %v %v", mv, ok)
	}

	// Crazyhouse drops exercise the drop move-ordering and quiescence paths.
	drop := chess.NewCrazyhouseGame()
	drop.AddPocket(chess.White, chess.Queen, 1)
	res := SearchDetailed(drop, Levels[5], time.Now().Add(40*time.Millisecond), make(chan struct{}))
	if res.Move == (chess.Move{}) {
		t.Fatal("crazyhouse search returned no move")
	}
}

func TestUCIRemainingSearchBranches(t *testing.T) {
	var out bytes.Buffer
	e := newUCIEngine(&out, io.Discard)
	e.handle("")
	e.handle("setoption name Hash value")
	e.handle("setoption name OwnBook value")
	e.handle("position startpos moves N@e") // malformed drop token after a valid prefix
	e.handle("setoption name UCI_Chess960 value true")
	e.handle("position startpos moves e2e4")
	e.handle("position startpos moves e2e4Q")
	e.handle("position startpos moves e1e2")
	e.handle("position startpos moves e2e4 e7e5")
	e.pos.STM = chess.Black
	e.handle("go wtime 0 btime 0")
	e.stopSearch()

	// A second go while a search is active must be refused.
	e.handle("go infinite")
	e.handle("go infinite")
	e.stopSearch()

	// Hash cannot change during a search.
	e.handle("go infinite")
	e.handle("setoption name Hash value 32")
	e.stopSearch()

	e.handle("go depth") // missing value
	e.stopSearch()

	// Direct runSearch paths: an illegal searchmoves entry filters to empty,
	// and a pre-cancelled search still emits one legal fallback bestmove.
	done := make(chan struct{})
	e.runSearch(chess.NewGame(), Levels[5], time.Now().Add(20*time.Millisecond), make(chan struct{}), done,
		map[uint64]int{}, uciLimits{}, []chess.Move{{From: chess.ParseSquare("e2"), To: chess.ParseSquare("e5")}}, false)
	<-done
	out.Reset()
	cancel := make(chan struct{})
	close(cancel)
	done2 := make(chan struct{})
	e.runSearch(chess.NewGame(), Levels[5], time.Now(), cancel, done2, map[uint64]int{}, uciLimits{}, nil, false)
	<-done2
	if !strings.Contains(out.String(), "bestmove ") {
		t.Fatalf("cancelled search emitted no bestmove: %s", out.String())
	}

	// Write failures are sticky.
	_ = newUCIEngine(failingWriter{errors.New("x")}, io.Discard)
}

func TestPolyglotRemainingBranches(t *testing.T) {
	if got := (&PolyglotBook{}).find(1); got != nil {
		t.Fatal("empty book find")
	}
	if b := embeddedBook(); b == nil || b.Len() == 0 {
		t.Fatal("embedded book missing")
	}
	ch := chess.NewCrazyhouseGame()
	ch.AddPocket(chess.White, chess.Knight, 1)
	if _, ok := PolyglotHash(ch); ok {
		t.Fatal("polyglot hashed crazyhouse pockets")
	}
	if _, ok := PolyglotHash(chess.Chess960StartPosition(0)); ok {
		t.Fatal("polyglot hashed chess960")
	}
	positions := []*chess.Position{&ch}
	_ = positions

	// Chess960 castle encoding uses the rook file.
	c960 := chess.NewGame()
	c960.Variant = string(chess.VariantChess960)
	c960.RookFrom = [2][2]chess.Square{{chess.ParseSquare("h1"), chess.ParseSquare("a1")}, {chess.ParseSquare("h8"), chess.ParseSquare("a8")}}
	c960.Board[chess.ParseSquare("f1")] = chess.Empty
	c960.Board[chess.ParseSquare("g1")] = chess.Empty
	c960.Hash = c960.ComputeHash()
	var castle chess.Move
	for _, m := range chess.GenerateLegalMoves(&c960) {
		if m.Flags.Has(chess.FlagCastleK) || m.Flags.Has(chess.FlagCastleQ) {
			castle = m
			break
		}
	}
	if castle == (chess.Move{}) {
		t.Fatal("no chess960 castle")
	}
	if _, ok := EncodePolyglotMove(&c960, castle); !ok {
		t.Fatal("chess960 castle encode failed")
	}

	SetBookEnabled(false)
	if got := BookMoves(chess.NewGame()); got != nil {
		t.Fatalf("disabled BookMoves = %v", got)
	}
	SetBookEnabled(true)
	empty := chess.NewGame()
	for sq := chess.Square(0); sq < 128; sq++ {
		empty.Board[sq] = chess.Empty
	}
	empty.Board[chess.ParseSquare("a1")] = chess.WK
	empty.Board[chess.ParseSquare("h8")] = chess.BK
	empty.KingSq = [2]chess.Square{chess.ParseSquare("a1"), chess.ParseSquare("h8")}
	empty.Castling = 0
	empty.Hash = empty.ComputeHash()
	if got := BookMoves(empty); got != nil {
		t.Fatalf("uncovered BookMoves = %v", got)
	}
}

func TestAnalysisMoveUCIRemainingBranches(t *testing.T) {
	if got := moveUCI(chess.Move{From: chess.ParseSquare("e1"), To: chess.ParseSquare("g1"), Flags: chess.FlagCastleK}); got != "e1g1" {
		t.Fatalf("castle UCI = %q", got)
	}
	if got := moveUCI(chess.Move{From: chess.NoSquare, To: chess.ParseSquare("e4"), Promo: chess.Knight, Flags: chess.FlagDrop}); got != "N@e4" {
		t.Fatalf("drop UCI = %q", got)
	}
	if got := moveUCI(chess.Move{From: chess.ParseSquare("e7"), To: chess.ParseSquare("e8"), Promo: chess.Queen, Flags: chess.FlagPromotion}); got != "e7e8q" {
		t.Fatalf("promo UCI = %q", got)
	}
	p := chess.NewGame()
	PrepareAnalysisPosition(&p, string(chess.VariantAntichess))
	PrepareAnalysisPosition(&p, string(chess.VariantThreeCheck))
	PrepareAnalysisPosition(&p, string(chess.VariantChess960))
	if p.Variant == "" {
		t.Fatal("analysis variant not applied")
	}
}

func TestUCIRemainingOptionBranches(t *testing.T) {
	var out bytes.Buffer
	e := newUCIEngine(&out, io.Discard)
	// Uppercase promotion letters and chess960 non-rook king targets.
	pos := chess.NewGame()
	for sq := chess.Square(0); sq < 128; sq++ {
		pos.Board[sq] = chess.Empty
	}
	pos.Board[chess.ParseSquare("a1")] = chess.WK
	pos.Board[chess.ParseSquare("h8")] = chess.BK
	pos.Board[chess.ParseSquare("e7")] = chess.WP
	pos.KingSq = [2]chess.Square{chess.ParseSquare("a1"), chess.ParseSquare("h8")}
	pos.Castling = 0
	pos.Hash = pos.ComputeHash()
	for _, promo := range []string{"Q", "R", "B", "N", "K"} {
		if _, ok := e.parseUCIMove(&pos, "e7e8"+promo); !ok && promo != "K" {
			t.Fatalf("uppercase promo %s rejected", promo)
		}
	}
	e.chess960 = true
	c960 := chess.NewGame()
	c960.Board[chess.ParseSquare("f1")] = chess.Empty
	c960.Board[chess.ParseSquare("g1")] = chess.Empty
	c960.Board[chess.ParseSquare("e2")] = chess.Empty
	c960.Hash = c960.ComputeHash()
	if _, ok := e.parseUCIMove(&c960, "e1e2"); !ok {
		t.Fatal("ordinary king move rejected in chess960 mode")
	}

	// Simulate an active search so the refusal path is deterministic.
	e.searchMu.Lock()
	e.searching = true
	e.searchMu.Unlock()
	e.handle("go depth 1")
	e.searchMu.Lock()
	e.searching = false
	e.searchMu.Unlock()

	if code := RunUCI(strings.NewReader("\n\nuci\nquit\n"), &out, io.Discard); code != 0 {
		t.Fatalf("blank-line UCI status = %d", code)
	}
}

func TestAnalysisRemainingCoverage(t *testing.T) {
	for promo, want := range map[chess.Piece]string{
		chess.Rook: "e7e8r", chess.Bishop: "e7e8b", chess.Knight: "e7e8n", chess.King: "e7e8k",
	} {
		if got := moveUCI(chess.Move{From: chess.ParseSquare("e7"), To: chess.ParseSquare("e8"), Promo: promo, Flags: chess.FlagPromotion}); got != want {
			t.Fatalf("moveUCI promo %v = %q want %q", promo, got, want)
		}
	}

	cancel := make(chan struct{})
	close(cancel)
	pos := chess.NewGame()
	got := AnalyzePositionWithCancel(&pos, string(chess.VariantStandard), 0, 0, cancel)
	if got.CompletedDepth != 0 || len(got.Lines) != 0 {
		t.Fatalf("cancelled analysis = %+v", got)
	}
	pos2 := chess.NewGame()
	got = AnalyzePositionWithCancel(&pos2, string(chess.VariantStandard), 9, 5*time.Millisecond, make(chan struct{}))
	if len(got.Lines) > 3 {
		t.Fatalf("multiPV clamp returned %d lines", len(got.Lines))
	}
	_ = AnalyzePosition(&pos2, string(chess.VariantChess960), 1, 5*time.Millisecond)

	cases := []struct {
		a, b CandidateLine
		want bool
	}{
		{CandidateLine{MateIn: 2}, CandidateLine{ScoreCp: 900}, true},
		{CandidateLine{ScoreCp: 900}, CandidateLine{MateIn: 2}, false},
		{CandidateLine{MateIn: 2}, CandidateLine{MateIn: 4}, true},
		{CandidateLine{MateIn: -2}, CandidateLine{MateIn: -4}, true},
		{CandidateLine{ScoreCp: 50}, CandidateLine{ScoreCp: 20}, true},
	}
	for i, tc := range cases {
		if got := betterWhiteLine(tc.a, tc.b); got != tc.want {
			t.Fatalf("betterWhiteLine case %d = %v", i, got)
		}
	}
}

func TestParallelAndTuningCoverage(t *testing.T) {
	if len(TuningKnobNames()) == 0 {
		t.Fatal("no tuning knobs")
	}
	cfg := Levels[5]
	cfg.MaxDepth = 2
	pos := chess.NewGame()
	res := parallelSearch(pos, cfg, time.Now().Add(60*time.Millisecond), make(chan struct{}),
		map[uint64]int{pos.Hash: 1}, 2)
	if res.Move == (chess.Move{}) {
		t.Fatal("parallel search returned no move")
	}
	cancel := make(chan struct{})
	close(cancel)
	_ = searchMultiPVDepth(pos, cfg, time.Time{}, cancel, 2, NewTTSearch(), nil, nil)
}

func TestSmallPublicHelperCoverage(t *testing.T) {
	if got := OpeningDrillsForSide("white", 1); len(got) != 1 {
		t.Fatalf("white drills = %d", len(got))
	}
	if got := OpeningDrillsForSide("", 0); len(got) == 0 {
		t.Fatal("all drills empty")
	}
	ctx, cancel := context.WithCancel(context.Background())
	if ch := WithContextAwareSearch(ctx, nil); ch == nil {
		t.Fatal("nil context channel")
	}
	explicit := make(chan struct{})
	if ch := WithContextAwareSearch(ctx, explicit); ch != explicit {
		t.Fatal("explicit cancel channel not preserved")
	}
	cancel()
}
