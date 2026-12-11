package ai

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func runUCIScript(t *testing.T, script string) ([]string, int) {
	t.Helper()
	var out, errOut bytes.Buffer
	status := RunUCI(strings.NewReader(script), &out, &errOut)
	raw := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	lines := make([]string, 0, len(raw))
	for _, line := range raw {
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines, status
}

func findLine(lines []string, prefix string) int {
	for i, line := range lines {
		if strings.HasPrefix(line, prefix) {
			return i
		}
	}
	return -1
}

func countPrefix(lines []string, prefix string) int {
	n := 0
	for _, line := range lines {
		if strings.HasPrefix(line, prefix) {
			n++
		}
	}
	return n
}

func TestUCIHandshakeAndDepthSearch(t *testing.T) {
	lines, status := runUCIScript(t, "uci\nisready\nposition startpos\ngo depth 2\nquit\n")
	if status != 0 {
		t.Fatalf("RunUCI status = %d", status)
	}
	if len(lines) == 0 {
		t.Fatal("no protocol output")
	}
	if lines[0] != "id name go-satranc "+Version {
		t.Fatalf("first line = %q", lines[0])
	}
	if lines[1] != "id author go-satranc" {
		t.Fatalf("second line = %q", lines[1])
	}
	uciok := findLine(lines, "uciok")
	readyok := findLine(lines, "readyok")
	if uciok < 0 || readyok < 0 || readyok < uciok {
		t.Fatalf("handshake order wrong: uciok=%d readyok=%d\n%s", uciok, readyok, strings.Join(lines, "\n"))
	}
	if findLine(lines, "info depth") < 0 {
		t.Fatalf("no info depth line:\n%s", strings.Join(lines, "\n"))
	}
	if got := countPrefix(lines, "bestmove "); got != 1 {
		t.Fatalf("bestmove count = %d:\n%s", got, strings.Join(lines, "\n"))
	}
	var best string
	for _, line := range lines {
		if strings.HasPrefix(line, "bestmove ") {
			best = strings.Fields(line)[1]
		}
	}
	if best == "0000" {
		t.Fatal("startpos must produce a legal move")
	}
	e := newUCIEngine(io.Discard, io.Discard)
	start := chess.NewGame()
	if _, ok := e.parseUCIMove(&start, best); !ok {
		t.Fatalf("bestmove %q is not legal at the start position", best)
	}
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "id "), strings.HasPrefix(line, "option "),
			strings.HasPrefix(line, "info "), strings.HasPrefix(line, "bestmove "),
			line == "uciok", line == "readyok":
		default:
			t.Fatalf("non-protocol stdout line: %q", line)
		}
	}
}

func TestUCIPositionRejectsIllegalMoveWithoutCorruptingPrefix(t *testing.T) {
	e := newUCIEngine(io.Discard, io.Discard)
	e.handle("position startpos moves e2e4 e7e5")
	prefix := e.pos.FEN()
	e.handle("position startpos moves e2e4 e7e5 e1e3 g1f3")
	if e.pos.FEN() != prefix {
		t.Fatalf("illegal move corrupted the retained position:\n got %s\nwant %s", e.pos.FEN(), prefix)
	}
	if e.history[e.pos.Hash] == 0 {
		t.Fatal("repetition history was not rebuilt for the valid prefix")
	}
	var out bytes.Buffer
	e2 := newUCIEngine(&out, io.Discard)
	e2.handle("position startpos moves e2e4 e7e5 e1e3")
	if !strings.Contains(out.String(), "illegal move at ply 3") {
		t.Fatalf("missing illegal-move diagnostic:\n%s", out.String())
	}
}

func TestUCINodeLimitProducesLegalFallback(t *testing.T) {
	lines, status := runUCIScript(t, "position startpos\ngo nodes 1\nquit\n")
	if status != 0 {
		t.Fatalf("status = %d", status)
	}
	best := ""
	for _, line := range lines {
		if strings.HasPrefix(line, "bestmove ") {
			best = strings.Fields(line)[1]
		}
	}
	if best == "" || best == "0000" {
		t.Fatalf("nodes-limited search returned %q:\n%s", best, strings.Join(lines, "\n"))
	}
	e := newUCIEngine(io.Discard, io.Discard)
	start := chess.NewGame()
	if _, ok := e.parseUCIMove(&start, best); !ok {
		t.Fatalf("fallback %q is illegal", best)
	}
}

func TestUCIReadyDuringInfiniteSearch(t *testing.T) {
	lines, status := runUCIScript(t, "position startpos\ngo infinite\nisready\nstop\nquit\n")
	if status != 0 {
		t.Fatalf("status = %d", status)
	}
	if findLine(lines, "readyok") < 0 {
		t.Fatalf("isready was not answered during search:\n%s", strings.Join(lines, "\n"))
	}
	if got := countPrefix(lines, "bestmove "); got != 1 {
		t.Fatalf("bestmove count = %d", got)
	}
}

func TestUCIInfiniteStopEmitsOneBestmove(t *testing.T) {
	lines, status := runUCIScript(t, "position startpos\ngo infinite\nstop\nquit\n")
	if status != 0 {
		t.Fatalf("status = %d", status)
	}
	if got := countPrefix(lines, "bestmove "); got != 1 {
		t.Fatalf("bestmove count = %d:\n%s", got, strings.Join(lines, "\n"))
	}
}

func TestUCIQuitDuringSearchDoesNotHang(t *testing.T) {
	done := make(chan int, 1)
	go func() {
		var out, errOut bytes.Buffer
		done <- RunUCI(strings.NewReader("position startpos\ngo infinite\nquit\n"), &out, &errOut)
	}()
	select {
	case status := <-done:
		if status != 0 {
			t.Fatalf("status = %d", status)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RunUCI did not return after quit during an infinite search")
	}
}

func TestUCISetOptionClampingAndSafety(t *testing.T) {
	t.Cleanup(func() { SetBookEnabled(true) })
	script := strings.Join([]string{
		"setoption name Hash value 999999",
		"setoption name Threads value 99",
		"setoption name OwnBook value false",
		"setoption name UCI_Variant value not-a-variant",
		"setoption name UCI_Variant value antichess",
		"setoption name UCI_Chess960 value true",
		"isready",
		"quit",
	}, "\n") + "\n"
	lines, status := runUCIScript(t, script)
	if status != 0 {
		t.Fatalf("status = %d", status)
	}
	if findLine(lines, "readyok") < 0 {
		t.Fatalf("isready did not answer after options:\n%s", strings.Join(lines, "\n"))
	}
	if findLine(lines, "info string unknown variant") < 0 {
		t.Fatalf("unknown variant was not reported:\n%s", strings.Join(lines, "\n"))
	}
	if findLine(lines, "info string Threads clamped") < 0 {
		t.Fatalf("threads clamp was not reported:\n%s", strings.Join(lines, "\n"))
	}
}

func TestUCIVariantResetAndUCIState(t *testing.T) {
	t.Cleanup(func() { SetBookEnabled(true) })
	e := newUCIEngine(io.Discard, io.Discard)
	e.handle("setoption name UCI_Variant value antichess")
	if e.variant != string(chess.VariantAntichess) || !e.pos.IsAntichess() {
		t.Fatalf("variant not applied: %q %q", e.variant, e.pos.Variant)
	}
	if e.pos.Castling != 0 {
		t.Fatal("Antichess start granted castling rights")
	}
	e.handle("setoption name UCI_Variant value kingofthehill")
	if !e.pos.IsKOTH() {
		t.Fatalf("KOTH reset failed: %q", e.pos.Variant)
	}
	e.handle("ucinewgame")
	if !e.pos.IsKOTH() || e.history[e.pos.Hash] != 1 {
		t.Fatal("ucinewgame did not preserve the selected variant/reset history")
	}
}

func TestUCIMoveParsingVariants(t *testing.T) {
	e := newUCIEngine(io.Discard, io.Discard)

	standard, err := chess.FromFEN("r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"e1g1", "e1c1"} {
		mv, ok := e.parseUCIMove(&standard, token)
		if !ok || (!mv.Flags.Has(chess.FlagCastleK) && !mv.Flags.Has(chess.FlagCastleQ)) {
			t.Fatalf("standard castling %s not parsed: %v %v", token, mv, ok)
		}
	}

	// Chess960 king-to-rook notation is accepted only when enabled. The
	// position uses the Shredder castling encoding and has no pieces between
	// the king and either rook.
	f960, err := chess.FromFEN("r3k2r/8/8/8/8/8/8/R3K2R w HAha - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	e.chess960 = false
	if _, ok := e.parseUCIMove(&f960, "e1h1"); ok {
		t.Fatal("king-to-rook castling accepted without UCI_Chess960")
	}
	e.chess960 = true
	for token, want := range map[string]chess.MoveFlag{"e1h1": chess.FlagCastleK, "e1a1": chess.FlagCastleQ} {
		mv, ok := e.parseUCIMove(&f960, token)
		if !ok || !mv.Flags.Has(want) {
			t.Fatalf("Chess960 castling %s not parsed: %v %v", token, mv, ok)
		}
	}

	promo, err := chess.FromFEN("7k/P7/8/8/8/8/8/7K w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	mv, ok := e.parseUCIMove(&promo, "a7a8q")
	if !ok || mv.Promo != chess.Queen {
		t.Fatalf("queen promotion not parsed: %v %v", mv, ok)
	}

	anti := chess.NewAntichessGame()
	anti.Board[chess.ParseSquare("a7")] = chess.WP
	anti.Board[chess.ParseSquare("a2")] = chess.Empty
	anti.Board[chess.ParseSquare("a8")] = chess.Empty
	anti.Board[chess.ParseSquare("b8")] = chess.Empty
	anti.Hash = anti.ComputeHash()
	mv, ok = e.parseUCIMove(&anti, "a7a8k")
	if !ok || mv.Promo != chess.King {
		t.Fatalf("Antichess king promotion not parsed: %v %v", mv, ok)
	}

	house := chess.NewCrazyhouseGame()
	house.AddPocket(chess.White, chess.Knight, 1)
	house.Hash = house.ComputeHash()
	mv, ok = e.parseUCIMove(&house, "N@f3")
	if !ok || !mv.IsDrop() || mv.To != chess.ParseSquare("f3") {
		t.Fatalf("Crazyhouse drop not parsed: %v %v", mv, ok)
	}
}

func TestUCIPositionAppliesAllMoveForms(t *testing.T) {
	e := newUCIEngine(io.Discard, io.Discard)

	e.handlePosition(strings.Fields("position startpos moves e2e4 e7e5 g1f3 b8c6 f1c4 f8c5 e1g1"))
	if e.pos.Board[chess.ParseSquare("g1")] != chess.WK {
		t.Fatalf("standard castling was not applied: %s", e.pos.FEN())
	}

	e.chess960 = true
	e.handlePosition(strings.Fields("position fen r3k2r/8/8/8/8/8/8/R3K2R w HAha - 0 1 moves e1h1"))
	if e.pos.Board[chess.ParseSquare("g1")] != chess.WK || e.pos.Board[chess.ParseSquare("f1")] != chess.WR {
		t.Fatalf("Chess960 king-to-rook castling was not applied: %s", e.pos.FEN())
	}
	e.chess960 = false

	e.handlePosition(strings.Fields("position fen 7k/P7/8/8/8/8/8/7K w - - 0 1 moves a7a8q"))
	if e.pos.Board[chess.ParseSquare("a8")] != chess.WQ {
		t.Fatalf("promotion was not applied: %s", e.pos.FEN())
	}

	houseFEN := "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR[P] w KQkq - 0 1"
	e.handlePosition(strings.Fields("position fen " + houseFEN + " moves P@e4"))
	if e.pos.Board[chess.ParseSquare("e4")] != chess.WP {
		t.Fatalf("Crazyhouse drop was not applied: %s", e.pos.FEN())
	}

	e.handlePosition(strings.Fields("position fen 4k3/P7/8/8/8/8/8/4K3 w - - 0 1 +antichess moves a7a8k"))
	if e.pos.Board[chess.ParseSquare("a8")] != chess.WK {
		t.Fatalf("Antichess king promotion was not applied: %s", e.pos.FEN())
	}
}

func TestUCIBookAndVariantSearch(t *testing.T) {
	// Time-controlled games use the embedded Polyglot book and still return a
	// legal move; depth searches bypass it.
	SetBookSeed(11)
	SetBookEnabled(true)
	t.Cleanup(func() { SetBookEnabled(true) })
	lines, status := runUCIScript(t, "position startpos\ngo wtime 1000 btime 1000 winc 0 binc 0\nquit\n")
	if status != 0 {
		t.Fatalf("status = %d", status)
	}
	if got := countPrefix(lines, "bestmove "); got != 1 {
		t.Fatalf("book search bestmove count = %d:\n%s", got, strings.Join(lines, "\n"))
	}
	for _, line := range lines {
		if strings.HasPrefix(line, "bestmove ") {
			best := strings.Fields(line)[1]
			if best == "0000" {
				t.Fatal("book search returned no move")
			}
		}
	}
}
