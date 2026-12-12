package ai

// MINIPRO-10: UCI engine hardening through a scripted fake GUI.
//
// The project does not spawn an external engine process (there is no
// os/exec anywhere in non-test code): go-satranc *is* the UCI engine
// (RunUCI, driven by `--uci` and tested end-to-end in the root package).
// These tests therefore play the GUI side over io.Pipe: commands are
// written interactively and replies are read line by line, exactly like
// a UCI frontend (Stockfish-style GUIs) would. A piped script that does
// not wait for bestmove is a different, racy usage: the next
// stop/quit/position cancels the search and the engine answers with its
// legal fallback move (verified by the depth-0 fallback in runSearch).

import (
	"bufio"
	"io"
	"strconv"
	"strings"
	"testing"
	"time"

	"go-satranc/internal/chess"
)

// fakeGUIClient drives RunUCI over pipes. Lines from the engine arrive
// on a channel; every wait is bounded by a watchdog, never by sleeping
// to guess completion.
type fakeGUIClient struct {
	t       *testing.T
	stdinW  io.WriteCloser
	stdoutR io.ReadCloser
	lines   chan string
	status  chan int
}

func newFakeGUIClient(t *testing.T) *fakeGUIClient {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	c := &fakeGUIClient{
		t:       t,
		stdinW:  inW,
		stdoutR: outR,
		lines:   make(chan string, 512),
		status:  make(chan int, 1),
	}
	go func() {
		code := RunUCI(inR, outW, io.Discard)
		_ = outW.Close()
		c.status <- code
	}()
	go func() {
		defer close(c.lines)
		sc := bufio.NewScanner(outR)
		sc.Buffer(make([]byte, 0, 4096), 1<<20)
		for sc.Scan() {
			c.lines <- sc.Text()
		}
	}()
	t.Cleanup(func() {
		_ = inW.Close()
		_ = outR.Close()
	})
	return c
}

func (c *fakeGUIClient) send(line string) {
	c.t.Helper()
	if _, err := io.WriteString(c.stdinW, line+"\n"); err != nil {
		c.t.Fatalf("fake GUI send %q: %v", line, err)
	}
}

// waitFor collects engine lines until pred matches; returns all lines
// seen (including the matching one).
func (c *fakeGUIClient) waitFor(what string, pred func(string) bool) []string {
	c.t.Helper()
	var seen []string
	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()
	for {
		select {
		case line, ok := <-c.lines:
			if !ok {
				c.t.Fatalf("engine stdout closed while waiting for %s; seen=%q", what, seen)
			}
			seen = append(seen, line)
			if pred(line) {
				return seen
			}
		case <-timer.C:
			c.t.Fatalf("timeout waiting for %s; seen=%q", what, seen)
		}
	}
}

func (c *fakeGUIClient) expect(want string) []string {
	return c.waitFor(want, func(line string) bool { return line == want })
}

func (c *fakeGUIClient) waitBestmove() []string {
	return c.waitFor("bestmove", func(line string) bool { return strings.HasPrefix(line, "bestmove ") })
}

func (c *fakeGUIClient) finish(what string) int {
	c.t.Helper()
	select {
	case code := <-c.status:
		return code
	case <-time.After(10 * time.Second):
		c.t.Fatalf("engine did not exit (%s)", what)
		return -1
	}
}

func bestmoveOf(lines []string) string {
	for _, line := range lines {
		if strings.HasPrefix(line, "bestmove ") {
			f := strings.Fields(line)
			if len(f) >= 2 {
				return f[1]
			}
		}
	}
	return ""
}

func countBestmoves(lines []string) int {
	n := 0
	for _, line := range lines {
		if strings.HasPrefix(line, "bestmove ") {
			n++
		}
	}
	return n
}

// parseInfoLine is the fake GUI's strict reader for `info` lines: the
// fields a UCI frontend needs (depth, score cp/mate, pv, multipv) must
// be present and well-typed. ok=false for non-search-info lines.
type parsedInfo struct {
	fields    map[string]string
	scoreKind string
	scoreVal  int
	pv        []string
}

func parseInfoLine(line string) (parsedInfo, bool) {
	f := strings.Fields(line)
	if len(f) < 2 || f[0] != "info" || f[1] == "string" {
		return parsedInfo{}, false
	}
	out := parsedInfo{fields: map[string]string{}}
	for i := 1; i < len(f); i++ {
		switch f[i] {
		case "score":
			if i+2 >= len(f) {
				return out, false
			}
			out.scoreKind = f[i+1]
			v, err := strconv.Atoi(f[i+2])
			if err != nil {
				return out, false
			}
			out.scoreVal = v
			i += 2
		case "pv":
			out.pv = append(out.pv, f[i+1:]...)
			i = len(f)
		case "depth", "seldepth", "nodes", "nps", "time", "hashfull", "multipv":
			if i+1 >= len(f) {
				return out, false
			}
			if _, err := strconv.Atoi(f[i+1]); err != nil {
				return out, false
			}
			out.fields[f[i]] = f[i+1]
			i++
		default:
			// Unknown info tokens are tolerated by real GUIs; skip value.
			if i+1 < len(f) {
				i++
			}
		}
	}
	return out, true
}

func requireLegalPV(t *testing.T, e *uciEngine, pos chess.Position, pv []string) {
	t.Helper()
	if len(pv) == 0 {
		t.Fatal("info pv is empty")
	}
	cur := pos.Clone()
	for i, tok := range pv {
		mv, ok := e.parseUCIMove(&cur, tok)
		if !ok {
			t.Fatalf("pv[%d]=%q is not legal in %s (pv=%v)", i, tok, cur.FEN(), pv)
		}
		chess.MakeMove(&cur, mv)
	}
}

// TestMinipro10UCIInteractiveDepthSearch plays a GUI: handshake, then a
// depth-limited search whose info lines must parse (depth/score/pv/
// multipv) and whose bestmove and PV must both be legal.
func TestMinipro10UCIInteractiveDepthSearch(t *testing.T) {
	SetBookEnabled(false)
	t.Cleanup(func() { SetBookEnabled(true) })
	c := newFakeGUIClient(t)

	c.send("uci")
	handshake := c.expect("uciok")
	for _, want := range []string{"id name go-satranc ", "option name Hash ", "option name UCI_Variant "} {
		found := false
		for _, line := range handshake {
			if strings.HasPrefix(line, want) {
				found = true
			}
		}
		if !found {
			t.Fatalf("handshake missing %q in %q", want, handshake)
		}
	}
	c.send("isready")
	c.expect("readyok")

	c.send("position startpos moves e2e4 e7e5 g1f3 b8c6 f1c4 f8c5")
	c.send("go depth 3")
	lines := c.waitBestmove()
	if got := countBestmoves(lines); got != 1 {
		t.Fatalf("bestmove count = %d, want exactly 1: %q", got, lines)
	}
	best := bestmoveOf(lines)
	if best == "" || best == "0000" {
		t.Fatalf("depth search returned %q", best)
	}

	e := newUCIEngine(io.Discard, io.Discard)
	pos := chess.NewGame()
	for _, tok := range []string{"e2e4", "e7e5", "g1f3", "b8c6", "f1c4", "f8c5"} {
		mv, ok := e.parseUCIMove(&pos, tok)
		if !ok {
			t.Fatalf("setup move %q not legal in %s", tok, pos.FEN())
		}
		chess.MakeMove(&pos, mv)
	}
	if _, ok := e.parseUCIMove(&pos, best); !ok {
		t.Fatalf("bestmove %q illegal in %s", best, pos.FEN())
	}

	sawInfo := false
	for _, line := range lines {
		info, ok := parseInfoLine(line)
		if !ok {
			continue
		}
		sawInfo = true
		if info.fields["multipv"] != "1" {
			t.Fatalf("info line without multipv 1: %q", line)
		}
		if info.scoreKind != "cp" && info.scoreKind != "mate" {
			t.Fatalf("info line without cp/mate score: %q", line)
		}
		if d, err := strconv.Atoi(info.fields["depth"]); err != nil || d < 1 {
			t.Fatalf("search info depth missing/not positive in %q", line)
		}
		requireLegalPV(t, e, pos, info.pv)
	}
	if !sawInfo {
		t.Fatalf("no parseable search info lines in %q", lines)
	}

	c.send("quit")
	if code := c.finish("quit after depth search"); code != 0 {
		t.Fatalf("RunUCI status = %d, want 0", code)
	}
}

// TestMinipro10UCIMateScoreAndTerminalBestmove: a mate-in-1 must be
// reported as score mate 1 with the mating move, and terminal
// positions (checkmate/stalemate) must answer `bestmove 0000` — this
// engine's spelling of UCI's null move; the literal `(none)` spelling
// is MEVCUT DEĞİL (see report).
func TestMinipro10UCIMateScoreAndTerminalBestmove(t *testing.T) {
	SetBookEnabled(false)
	t.Cleanup(func() { SetBookEnabled(true) })
	c := newFakeGUIClient(t)
	c.send("isready")
	c.expect("readyok")

	// Ra8# is the unique mate in 1.
	c.send("position fen 6k1/5ppp/8/8/8/8/8/R6K w - - 0 1")
	c.send("go depth 3")
	lines := c.waitBestmove()
	if got := bestmoveOf(lines); got != "a1a8" {
		t.Fatalf("mate-in-1 bestmove = %q, want a1a8 (lines %q)", got, lines)
	}
	mateSeen := false
	for _, line := range lines {
		if info, ok := parseInfoLine(line); ok && info.scoreKind == "mate" && info.scoreVal == 1 {
			mateSeen = true
		}
	}
	if !mateSeen {
		t.Fatalf("no `score mate 1` info line for mate-in-1: %q", lines)
	}

	terminals := []struct{ name, fen string }{
		{"checkmate", "rnb1kbnr/pppp1ppp/8/4p3/6Pq/5P2/PPPPP2P/RNBQKBNR w KQkq - 1 3"},
		{"stalemate", "7k/5Q2/6K1/8/8/8/8/8 b - - 0 1"},
	}
	for _, tc := range terminals {
		c.send("position fen " + tc.fen)
		c.send("go depth 1")
		got := c.waitBestmove()
		if bm := bestmoveOf(got); bm != "0000" {
			t.Fatalf("%s: bestmove = %q, want 0000 (lines %q)", tc.name, bm, got)
		}
		if n := countBestmoves(got); n != 1 {
			t.Fatalf("%s: bestmove count = %d", tc.name, n)
		}
	}

	c.send("quit")
	if code := c.finish("quit after terminals"); code != 0 {
		t.Fatalf("RunUCI status = %d, want 0", code)
	}
}

// TestMinipro10UCIMalformedInputsRecover: garbage and malformed
// command lines must neither crash nor wedge the engine; after each
// one the engine still answers isready, and a later well-formed search
// still produces exactly one legal bestmove.
func TestMinipro10UCIMalformedInputsRecover(t *testing.T) {
	SetBookEnabled(false)
	t.Cleanup(func() { SetBookEnabled(true) })
	c := newFakeGUIClient(t)

	malformed := []string{
		"",
		"   ",
		"blargh nonsense tokens",
		"position",
		"position fen",
		"position fen garbage moves e2e4",
		"position startpos moves e2e9 zz9",
		"setoption name Hash value banana",
		"setoption name Threads value -5",
		"setoption name NoSuchOption value 3",
		"debug maybe",
		"go nodes -3 depth banana",
		"stop",
	}
	for _, line := range malformed {
		c.send(line)
		// `go nodes -3 depth banana` starts an unlimited search
		// (documented atoiSafe quirk); the following isready is
		// answered during it, and the next iteration's blank-line
		// isready... simpler: always stop after a go-ish line.
		if strings.HasPrefix(line, "go ") {
			c.send("isready")
			c.expect("readyok")
			c.send("stop")
			c.waitBestmove()
			continue
		}
		c.send("isready")
		c.expect("readyok")
	}

	// Engine is still healthy: a clean depth search works.
	c.send("position startpos")
	c.send("go depth 2")
	lines := c.waitBestmove()
	if n := countBestmoves(lines); n != 1 {
		t.Fatalf("post-malformed bestmove count = %d: %q", n, lines)
	}
	best := bestmoveOf(lines)
	e := newUCIEngine(io.Discard, io.Discard)
	start := chess.NewGame()
	if _, ok := e.parseUCIMove(&start, best); !ok {
		t.Fatalf("post-malformed bestmove %q illegal at startpos", best)
	}

	c.send("quit")
	if code := c.finish("quit after malformed inputs"); code != 0 {
		t.Fatalf("RunUCI status = %d, want 0", code)
	}
}

// TestMinipro10UCIEOFDuringInfiniteSearch: closing stdin (EOF) without
// quit/stop must cancel the running search, emit its single bestmove
// and let RunUCI return — no wedged goroutine, no zombie search.
func TestMinipro10UCIEOFDuringInfiniteSearch(t *testing.T) {
	SetBookEnabled(false)
	t.Cleanup(func() { SetBookEnabled(true) })
	c := newFakeGUIClient(t)

	c.send("position startpos")
	c.send("go infinite")
	c.send("isready")
	c.expect("readyok") // proves the go command was dispatched

	if err := c.stdinW.Close(); err != nil {
		t.Fatal(err)
	}
	if code := c.finish("EOF during infinite search"); code != 0 {
		t.Fatalf("RunUCI status = %d, want 0", code)
	}
	// Drain remaining lines until the stdout pipe closes.
	var rest []string
	for line := range c.lines {
		rest = append(rest, line)
	}
	if n := countBestmoves(rest); n != 1 {
		t.Fatalf("EOF shutdown emitted %d bestmoves, want exactly 1: %q", n, rest)
	}
}

// TestMinipro10UCIDoubleGoSerializes: a second `go` while a search is
// running stops the first (exactly one bestmove for it) and starts the
// new search — searches never overlap.
func TestMinipro10UCIDoubleGoSerializes(t *testing.T) {
	SetBookEnabled(false)
	t.Cleanup(func() { SetBookEnabled(true) })
	c := newFakeGUIClient(t)

	c.send("position startpos")
	c.send("go infinite")
	c.send("isready")
	c.expect("readyok")

	c.send("go depth 1")
	first := c.waitBestmove()
	if n := countBestmoves(first); n != 1 {
		t.Fatalf("first (superseded) search bestmoves = %d: %q", n, first)
	}
	second := c.waitBestmove()
	if n := countBestmoves(second); n != 1 {
		t.Fatalf("second search bestmoves = %d: %q", n, second)
	}
	e := newUCIEngine(io.Discard, io.Discard)
	start := chess.NewGame()
	for i, lines := range [][]string{first, second} {
		best := bestmoveOf(lines)
		if _, ok := e.parseUCIMove(&start, best); !ok {
			t.Fatalf("go #%d bestmove %q illegal", i+1, best)
		}
	}

	c.send("quit")
	if code := c.finish("quit after double go"); code != 0 {
		t.Fatalf("RunUCI status = %d, want 0", code)
	}
}
