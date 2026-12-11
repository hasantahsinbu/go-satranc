package server

// MINIPRO-3: game lifecycle, results and the chess clock.
//
// All clock assertions in this file are deterministic: games get a
// fakeClockSource and time only moves when a test advances it. No test
// sleeps to let a clock run.

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"go-satranc/internal/chess"
)

// fakeClockSource is a manually advanced ClockSource. The mutex keeps
// Now/Advance race-free even if a background evaluator goroutine reads
// the clock while a test advances it (CI runs -race).
type fakeClockSource struct {
	mu sync.Mutex
	t  time.Time
}

func (f *fakeClockSource) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.t
}

func (f *fakeClockSource) Advance(d time.Duration) time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.t = f.t.Add(d)
	return f.t
}

func minipro3BaseTime() time.Time {
	return time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
}

// installMinipro3FakeClock puts g on fake time, rebased at fake's current
// instant with the side to move owning the running clock.
func installMinipro3FakeClock(g *Game, fake *fakeClockSource) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.clockSource = fake
	g.clock.LastTick = fake.Now()
	g.clock.Active = g.pos.STM
	if len(g.history) == 0 {
		// Rebase a fresh game/clock exactly on its base. Room-start
		// broadcasts use the real clock and can charge microseconds
		// before a test installs the fake; tests must start exact.
		g.clock.Remaining[0] = g.clock.Base
		g.clock.Remaining[1] = g.clock.Base
	}
}

// newMinipro3Game builds a multiplayer (no AI reply) game on fake time.
func newMinipro3Game(t *testing.T, s Settings) (*Game, *fakeClockSource) {
	t.Helper()
	if s.Side == "" {
		s.Side = "white"
	}
	g := newGame("minipro3-"+t.Name(), s)
	g.mu.Lock()
	g.multiplayer = true
	g.mu.Unlock()
	fake := &fakeClockSource{t: minipro3BaseTime()}
	installMinipro3FakeClock(g, fake)
	return g, fake
}

// playMinipro3 advances fake by think, then applies from->to under the
// game lock, requiring the move to be accepted.
func playMinipro3(t *testing.T, g *Game, fake *fakeClockSource, think time.Duration, from, to string) {
	t.Helper()
	fake.Advance(think)
	g.mu.Lock()
	defer g.mu.Unlock()
	mv, ok := findMove(g.pos, from, to)
	if !ok {
		t.Fatalf("move %s%s not legal in %s", from, to, g.pos.FEN())
	}
	if !g.applyMove(mv) {
		t.Fatalf("move %s%s rejected (result %+v)", from, to, g.result)
	}
}

// tryPlayMinipro3 is playMinipro3 for moves expected to be rejected at
// apply time (e.g. flag fall). It reports whether the move was applied.
func tryPlayMinipro3(t *testing.T, g *Game, fake *fakeClockSource, think time.Duration, from, to string) bool {
	t.Helper()
	fake.Advance(think)
	g.mu.Lock()
	defer g.mu.Unlock()
	mv, ok := findMove(g.pos, from, to)
	if !ok {
		t.Fatalf("move %s%s not legal in %s", from, to, g.pos.FEN())
	}
	return g.applyMove(mv)
}

func minipro3Result(g *Game) chess.Result {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.result
}

func minipro3Remaining(g *Game) [2]time.Duration {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.clock.Remaining
}

// newMinipro3Room builds and starts a two-seat room on fake time.
func newMinipro3Room(t *testing.T, s Settings) (*Manager, *Room, string, *Seat, *fakeClockSource) {
	t.Helper()
	if s.Side == "" {
		s.Side = "white"
	}
	mgr := NewManagerWithConfig("internal", "")
	room, hostID := mgr.Rooms().Create(s, chess.White)
	guest, err := mgr.Rooms().Join(room.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := mgr.Rooms().Start(room.ID, hostID); err != nil {
		t.Fatal(err)
	}
	fake := &fakeClockSource{t: minipro3BaseTime()}
	installMinipro3FakeClock(room.Game, fake)
	return mgr, room, hostID, guest, fake
}

// playRoomMinipro3 advances the room's fake clock and plays a room move.
func playRoomMinipro3(t *testing.T, mgr *RoomManager, room *Room, fake *fakeClockSource, think time.Duration, seatID, from, to string) {
	t.Helper()
	fake.Advance(think)
	if err := mgr.Move(room.ID, seatID, from, to, ""); err != nil {
		t.Fatalf("room move %s%s by %s: %v", from, to, seatID, err)
	}
}

func minipro3KnightShuffle(t *testing.T, play func(from, to string)) {
	t.Helper()
	cycle := [][2]string{{"g1", "f3"}, {"g8", "f6"}, {"f3", "g1"}, {"f6", "g8"}}
	for _, m := range cycle {
		play(m[0], m[1])
	}
}

// --- Presets and numeric time controls ------------------------------------

func TestMinipro3PresetsAndNumericControls(t *testing.T) {
	presets := []struct {
		name      string
		base, inc int
		ok        bool
	}{
		{"bullet1", 60, 0, true},
		{"1+0", 60, 0, true},
		{"blitz3", 180, 0, true},
		{"3+0", 180, 0, true},
		{"3+2", 180, 2, true},
		{"5+0", 300, 0, true},
		{"rapid10", 600, 0, true},
		{"10+0", 600, 0, true},
		{"15+10", 900, 10, true},
		{"30+0", 1800, 0, true},
		{"unlimited", 0, 0, true},
		{"casual", 0, 0, true},
		{"5+3", 0, 0, false}, // no such preset alias; send numeric seconds
		{"", 0, 0, false},
	}
	for _, tc := range presets {
		base, inc, ok := presetSeconds(tc.name)
		if base != tc.base || inc != tc.inc || ok != tc.ok {
			t.Errorf("presetSeconds(%q) = %d,%d,%v want %d,%d,%v", tc.name, base, inc, ok, tc.base, tc.inc, tc.ok)
		}
	}

	controls := []struct {
		name      string
		base, inc int
		running   bool
	}{
		{"1+0", 60, 0, true},
		{"3+2", 180, 2, true},
		{"5+0", 300, 0, true},
		{"10+0", 600, 0, true},
		{"15+10", 900, 10, true},
		{"30+0", 1800, 0, true},
		{"unlimited", 0, 0, false},
	}
	for _, tc := range controls {
		t.Run(tc.name, func(t *testing.T) {
			g, _ := newMinipro3Game(t, Settings{BaseSeconds: tc.base, IncrementSeconds: tc.inc})
			g.mu.Lock()
			defer g.mu.Unlock()
			wantBase := time.Duration(tc.base) * time.Second
			if g.clock.Base != wantBase || g.clock.Remaining[0] != wantBase || g.clock.Remaining[1] != wantBase {
				t.Fatalf("clock base/remaining = %v/%v want %v", g.clock.Base, g.clock.Remaining, wantBase)
			}
			if g.clock.Increments[0] != time.Duration(tc.inc)*time.Second || g.clock.Increments[1] != time.Duration(tc.inc)*time.Second {
				t.Fatalf("increments = %v want %ds", g.clock.Increments, tc.inc)
			}
			if g.clock.Running != tc.running {
				t.Fatalf("running = %v want %v", g.clock.Running, tc.running)
			}
			if g.clock.Active != chess.White {
				t.Fatalf("active = %v want white (starting side)", g.clock.Active)
			}
		})
	}

	t.Run("black-to-move FEN charges black first", func(t *testing.T) {
		g, fake := newMinipro3Game(t, Settings{
			FEN: "4k3/8/8/8/8/8/8/4K3 b - - 0 1", BaseSeconds: 60,
		})
		fake.Advance(10 * time.Second)
		g.mu.Lock()
		defer g.mu.Unlock()
		g.syncClock(fake.Now())
		if g.clock.Remaining[1] != 50*time.Second || g.clock.Remaining[0] != 60*time.Second {
			t.Fatalf("remaining = %v want [60s 50s]", g.clock.Remaining)
		}
		if g.clock.Active != chess.Black {
			t.Fatalf("active = %v want black", g.clock.Active)
		}
	})
}

func TestMinipro3ClockStartRules(t *testing.T) {
	t.Run("single-player clock runs from creation, before the first move", func(t *testing.T) {
		g, fake := newMinipro3Game(t, Settings{BaseSeconds: 60, Side: "white"})
		fake.Advance(10 * time.Second)
		g.mu.Lock()
		defer g.mu.Unlock()
		g.syncClock(fake.Now())
		if g.clock.Remaining[0] != 50*time.Second {
			t.Fatalf("white remaining before any move = %v want 50s (charged from creation)", g.clock.Remaining[0])
		}
		if len(g.history) != 0 {
			t.Fatalf("history = %d want 0", len(g.history))
		}
	})

	t.Run("multiplayer clock starts at match start, not at room creation", func(t *testing.T) {
		mgr := NewManagerWithConfig("internal", "")
		room, hostID := mgr.Rooms().Create(Settings{BaseSeconds: 60, Side: "white"}, chess.White)
		_, _ = mgr.Rooms().Join(room.ID, "")
		fake := &fakeClockSource{t: minipro3BaseTime()}
		installMinipro3FakeClock(room.Game, fake)
		room.Game.mu.Lock()
		runningBefore := room.Game.clock.Running
		room.Game.mu.Unlock()
		if runningBefore {
			t.Fatal("multiplayer clock running before start")
		}
		fake.Advance(time.Hour)
		mgr.Rooms().TickClocks(fake.Now())
		if got := minipro3Remaining(room.Game); got != [2]time.Duration{60 * time.Second, 60 * time.Second} {
			t.Fatalf("remaining before start = %v want untouched [60s 60s]", got)
		}
		if err := mgr.Rooms().Start(room.ID, hostID); err != nil {
			t.Fatal(err)
		}
		// Start resumed the clock on fake time; five more seconds charge White.
		fake.Advance(5 * time.Second)
		mgr.Rooms().TickClocks(fake.Now())
		if got := minipro3Remaining(room.Game)[0]; got != 55*time.Second {
			t.Fatalf("white remaining after start+5s = %v want 55s", got)
		}
	})

	t.Run("unknown delay mode normalizes to fischer (no US delay)", func(t *testing.T) {
		c := newClockWithDelay(180, 2, 3, "us-delay")
		if c.DelayMode != "fischer" {
			t.Fatalf("DelayMode = %q want fischer", c.DelayMode)
		}
		c2 := newClockWithDelay(180, 2, 3, "bronstein")
		if c2.DelayMode != "bronstein" {
			t.Fatalf("DelayMode = %q want bronstein", c2.DelayMode)
		}
	})
}

// --- Fischer increment and Bronstein delay ---------------------------------

func TestMinipro3FischerIncrementCreditedAfterMove(t *testing.T) {
	g, fake := newMinipro3Game(t, Settings{BaseSeconds: 10, IncrementSeconds: 2})
	playMinipro3(t, g, fake, 3*time.Second, "e2", "e4") // 10-3+2
	if got := minipro3Remaining(g); got != [2]time.Duration{9 * time.Second, 10 * time.Second} {
		t.Fatalf("after e4: %v want [9s 10s]", got)
	}
	playMinipro3(t, g, fake, time.Second, "e7", "e5") // 10-1+2
	if got := minipro3Remaining(g); got != [2]time.Duration{9 * time.Second, 11 * time.Second} {
		t.Fatalf("after e5: %v want [9s 11s]", got)
	}
	playMinipro3(t, g, fake, 500*time.Millisecond, "g1", "f3") // 9-0.5+2
	if got := minipro3Remaining(g); got != [2]time.Duration{10500 * time.Millisecond, 11 * time.Second} {
		t.Fatalf("after Nf3: %v want [10.5s 11s]", got)
	}
	playMinipro3(t, g, fake, 0, "b8", "c6") // instant move still earns full increment
	if got := minipro3Remaining(g); got != [2]time.Duration{10500 * time.Millisecond, 13 * time.Second} {
		t.Fatalf("after Nc6: %v want [10.5s 13s]", got)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.clock.Active != chess.White || g.pos.STM != chess.White {
		t.Fatalf("active/stm = %v/%v want white/white", g.clock.Active, g.pos.STM)
	}
	if !g.clock.LastTick.Equal(fake.Now()) {
		t.Fatalf("LastTick = %v want fake now %v", g.clock.LastTick, fake.Now())
	}
}

func TestMinipro3BronsteinDelayRefundsSpentUpToCap(t *testing.T) {
	for _, tc := range []struct {
		name     string
		think    time.Duration
		wantLeft time.Duration
	}{
		{"instant move refunds nothing", 0, 10 * time.Second},
		{"under delay fully refunded", time.Second, 10 * time.Second},
		{"exactly delay fully refunded", 3 * time.Second, 10 * time.Second},
		{"over delay capped at delay", 5 * time.Second, 8 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// IncrementSeconds=7 is set on purpose: Bronstein mode must
			// credit only the capped refund, never the Fischer increment.
			g, fake := newMinipro3Game(t, Settings{
				BaseSeconds: 10, IncrementSeconds: 7, DelaySeconds: 3, DelayType: "bronstein",
			})
			playMinipro3(t, g, fake, tc.think, "e2", "e4")
			if got := minipro3Remaining(g)[0]; got != tc.wantLeft {
				t.Fatalf("white remaining = %v want %v (think %v)", got, tc.wantLeft, tc.think)
			}
			if got := minipro3Remaining(g)[1]; got != 10*time.Second {
				t.Fatalf("black remaining = %v want untouched 10s", got)
			}
		})
	}
}

// --- Flag-fall boundaries ---------------------------------------------------

func TestMinipro3FlagFallBoundaries(t *testing.T) {
	setup := func(t *testing.T, remaining time.Duration, inc int) (*Game, *fakeClockSource) {
		t.Helper()
		g, fake := newMinipro3Game(t, Settings{BaseSeconds: 60, IncrementSeconds: inc})
		g.mu.Lock()
		g.clock.Remaining[0] = remaining
		g.mu.Unlock()
		return g, fake
	}

	t.Run("1ms left: move accepted", func(t *testing.T) {
		g, fake := setup(t, 5*time.Millisecond, 0)
		if !tryPlayMinipro3(t, g, fake, 4*time.Millisecond, "e2", "e4") {
			t.Fatal("move with 1ms to spare was rejected")
		}
		if got := minipro3Remaining(g)[0]; got != time.Millisecond {
			t.Fatalf("white remaining = %v want 1ms", got)
		}
		if r := minipro3Result(g); r.Over {
			t.Fatalf("game over after legal move: %+v", r)
		}
	})

	for _, tc := range []struct {
		name    string
		elapsed time.Duration
	}{
		{"exactly 0ms left: move rejected", 5 * time.Millisecond},
		{"past flag: move rejected and clamped", time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, fake := setup(t, 5*time.Millisecond, 0)
			if tryPlayMinipro3(t, g, fake, tc.elapsed, "e2", "e4") {
				t.Fatal("flagged move was applied")
			}
			r := minipro3Result(g)
			if !r.Over || r.Winner != chess.Black || r.Reason != "timeout" {
				t.Fatalf("result = %+v want black by timeout", r)
			}
			g.mu.Lock()
			defer g.mu.Unlock()
			if g.clock.Remaining[0] != 0 {
				t.Fatalf("white remaining = %v want clamped 0 (never negative)", g.clock.Remaining[0])
			}
			if len(g.history) != 0 {
				t.Fatalf("history len = %d want 0", len(g.history))
			}
			if g.clock.Running {
				t.Fatal("clock still running after flag fall")
			}
		})
	}

	t.Run("increment cannot rescue a flagged move", func(t *testing.T) {
		g, fake := setup(t, time.Second, 30)
		if tryPlayMinipro3(t, g, fake, 2*time.Second, "e2", "e4") {
			t.Fatal("move was applied despite flag fall (increment credited first)")
		}
		if r := minipro3Result(g); !r.Over || r.Reason != "timeout" {
			t.Fatalf("result = %+v want timeout", r)
		}
	})

	t.Run("repeated sync after flag does not double-charge", func(t *testing.T) {
		g, fake := setup(t, time.Second, 0)
		fake.Advance(2 * time.Second)
		g.mu.Lock()
		defer g.mu.Unlock()
		g.syncClock(fake.Now())
		g.syncClock(fake.Now())
		fake.Advance(time.Hour)
		g.syncClock(fake.Now())
		if g.clock.Remaining[0] != 0 || !g.result.Over {
			t.Fatalf("remaining=%v result=%+v", g.clock.Remaining[0], g.result)
		}
	})
}

func TestMinipro3MatingMoveVsFlagFall(t *testing.T) {
	const mateFEN = "6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1"
	setup := func(t *testing.T) (*Game, *fakeClockSource) {
		t.Helper()
		g, fake := newMinipro3Game(t, Settings{FEN: mateFEN, BaseSeconds: 60})
		g.mu.Lock()
		g.clock.Remaining[0] = 5 * time.Millisecond
		g.mu.Unlock()
		return g, fake
	}

	t.Run("mate arrives with 1ms spare: checkmate stands", func(t *testing.T) {
		g, fake := setup(t)
		if !tryPlayMinipro3(t, g, fake, 4*time.Millisecond, "a1", "a8") {
			t.Fatal("mating move rejected")
		}
		r := minipro3Result(g)
		if !r.Over || r.Winner != chess.White || r.Reason != "checkmate" {
			t.Fatalf("result = %+v want white checkmate", r)
		}
	})

	t.Run("mate arrives at 0ms: flag fall wins, move not applied", func(t *testing.T) {
		g, fake := setup(t)
		if tryPlayMinipro3(t, g, fake, 5*time.Millisecond, "a1", "a8") {
			t.Fatal("mating move applied after flag fall")
		}
		r := minipro3Result(g)
		// Black still has pawns, so a mating sequence exists: timeout win.
		if !r.Over || r.Winner != chess.Black || r.Reason != "timeout" {
			t.Fatalf("result = %+v want black timeout", r)
		}
		g.mu.Lock()
		defer g.mu.Unlock()
		if len(g.history) != 0 {
			t.Fatalf("history len = %d want 0", len(g.history))
		}
	})
}

// --- Timeout when the opponent cannot mate ---------------------------------

func TestMinipro3TimeoutCannotMateTable(t *testing.T) {
	// The flagging side is the side to move; its clock is drained by sync.
	// The opponent (non-flagging side) wins on time only if a mating
	// sequence exists with the material left on the board.
	tests := []struct {
		name string
		fen  string
		draw bool
	}{
		{"opponent bare king", "7k/8/8/8/8/8/8/KQ6 w - - 0 1", true},
		{"opponent king+bishop vs bare king", "7k/8/8/8/8/8/8/KB6 b - - 0 1", true},
		{"opponent king+knight vs bare king", "7k/8/8/8/8/8/8/KN6 b - - 0 1", true},
		{"opponent queen", "7k/8/8/8/8/8/8/KQ6 b - - 0 1", false},
		{"opponent two knights vs bare king", "7k/8/8/8/8/8/8/KNN5 b - - 0 1", false},
		{"opponent bishop+knight vs bare king", "7k/8/8/8/8/8/8/KBN5 b - - 0 1", false},
		{"bishop mates with opposing knight obstruction", "1b4k1/8/8/8/8/8/8/4K1N1 w - - 0 1", false},
		{"knight vs knight retains mating possibility", "7k/5n2/8/8/8/8/8/KN6 b - - 0 1", false},
		{"opponent two bishops opposite colours", "7k/8/8/8/8/8/8/2BBK3 b - - 0 1", false},
		{"opponent two bishops same colour vs bare king", "7k/8/8/8/8/8/8/2B1K1B1 b - - 0 1", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g, fake := newMinipro3Game(t, Settings{FEN: tc.fen, BaseSeconds: 60})
			g.mu.Lock()
			flagging := colorIndex(g.pos.STM)
			g.clock.Remaining[flagging] = time.Millisecond
			g.mu.Unlock()
			fake.Advance(2 * time.Millisecond)
			g.mu.Lock()
			g.syncClock(fake.Now())
			r, stm := g.result, g.pos.STM
			g.mu.Unlock()
			if !r.Over {
				t.Fatal("flag fall did not finish the game")
			}
			if tc.draw {
				if r.Winner != 0 || r.Reason != "insufficient material on time" {
					t.Fatalf("result = %+v want draw insufficient material on time", r)
				}
			} else if r.Winner != stm.Opponent() || r.Reason != "timeout" {
				t.Fatalf("result = %+v want %v by timeout", r, stm.Opponent())
			}
		})
	}
}

// --- Automatic endings and claimable draws ---------------------------------

func TestMinipro3AutomaticEndings(t *testing.T) {
	t.Run("fools mate exactly once", func(t *testing.T) {
		g, fake := newMinipro3Game(t, Settings{TimeControl: "unlimited"})
		playMinipro3(t, g, fake, 0, "f2", "f3")
		playMinipro3(t, g, fake, 0, "e7", "e5")
		playMinipro3(t, g, fake, 0, "g2", "g4")
		playMinipro3(t, g, fake, 0, "d8", "h4")
		r := minipro3Result(g)
		if !r.Over || r.Winner != chess.Black || r.Reason != "checkmate" {
			t.Fatalf("result = %+v want black checkmate", r)
		}
		// A second finish attempt and a later abort must not overwrite it.
		g.mu.Lock()
		g.finish(chess.Draw("draw agreed"))
		g.abort()
		r2 := g.result
		g.mu.Unlock()
		if r2 != r {
			t.Fatalf("terminal result overwritten: %+v -> %+v", r, r2)
		}
		// applyMove itself must refuse any further move once terminal,
		// regardless of the move's legality in the final position.
		g.mu.Lock()
		applied := g.applyMove(chess.Move{From: chess.ParseSquare("a2"), To: chess.ParseSquare("a3")})
		g.mu.Unlock()
		if applied {
			t.Fatal("move applied after checkmate")
		}
	})

	t.Run("stalemate", func(t *testing.T) {
		g, fake := newMinipro3Game(t, Settings{
			FEN: "k7/8/8/2Q5/8/8/8/K7 w - - 0 1", TimeControl: "unlimited",
		})
		playMinipro3(t, g, fake, 0, "c5", "b6")
		r := minipro3Result(g)
		if !r.Over || r.Winner != 0 || r.Reason != "stalemate" {
			t.Fatalf("result = %+v want draw stalemate", r)
		}
	})

	t.Run("insufficient material after move", func(t *testing.T) {
		g, fake := newMinipro3Game(t, Settings{
			FEN: "7k/8/8/8/8/8/8/KB6 w - - 0 1", TimeControl: "unlimited",
		})
		playMinipro3(t, g, fake, 0, "b1", "c2")
		r := minipro3Result(g)
		if !r.Over || r.Winner != 0 || r.Reason != "insufficient material" {
			t.Fatalf("result = %+v want draw insufficient material", r)
		}
	})

	t.Run("seventy-five-move automatic, mate on the 75th still wins", func(t *testing.T) {
		g, fake := newMinipro3Game(t, Settings{
			FEN:         "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 149 1",
			TimeControl: "unlimited",
		})
		playMinipro3(t, g, fake, 0, "g1", "f3")
		r := minipro3Result(g)
		if !r.Over || r.Winner != 0 || r.Reason != "seventy-five-move rule" {
			t.Fatalf("result = %+v want draw seventy-five-move rule", r)
		}

		g2, fake2 := newMinipro3Game(t, Settings{
			FEN: "6k1/5ppp/8/8/8/8/8/R5K1 w - - 149 1", TimeControl: "unlimited",
		})
		playMinipro3(t, g2, fake2, 0, "a1", "a8")
		r2 := minipro3Result(g2)
		if !r2.Over || r2.Winner != chess.White || r2.Reason != "checkmate" {
			t.Fatalf("mate at ply 150: result = %+v want white checkmate", r2)
		}
	})

	t.Run("fivefold automatic, threefold not", func(t *testing.T) {
		g, fake := newMinipro3Game(t, Settings{TimeControl: "unlimited"})
		ply := 0
		for cycle := 0; cycle < 4; cycle++ {
			minipro3KnightShuffle(t, func(from, to string) {
				playMinipro3(t, g, fake, 0, from, to)
				ply++
				if ply == 8 {
					if r := minipro3Result(g); r.Over {
						t.Fatalf("third occurrence auto-ended game: %+v", r)
					}
				}
				if ply < 16 {
					if r := minipro3Result(g); r.Over {
						t.Fatalf("game ended early at ply %d: %+v", ply, r)
					}
				}
			})
		}
		r := minipro3Result(g)
		if !r.Over || r.Winner != 0 || r.Reason != "fivefold repetition" {
			t.Fatalf("result = %+v want draw fivefold repetition", r)
		}
	})
}

func TestMinipro3ClaimableDraws(t *testing.T) {
	t.Run("threefold claim requires right reason and colour", func(t *testing.T) {
		g, fake := newMinipro3Game(t, Settings{TimeControl: "unlimited"})
		for i := 0; i < 2; i++ {
			minipro3KnightShuffle(t, func(from, to string) { playMinipro3(t, g, fake, 0, from, to) })
		}
		if r := minipro3Result(g); r.Over {
			t.Fatalf("threefold auto-ended: %+v", r)
		}
		if g.ClaimDrawForColor("threefold repetition", chess.Black) {
			t.Fatal("claim by non-side-to-move accepted")
		}
		if g.ClaimDraw("fifty-move rule") {
			t.Fatal("wrong-reason claim accepted")
		}
		if r := minipro3Result(g); r.Over {
			t.Fatalf("rejected claim ended game: %+v", r)
		}
		if !g.ClaimDrawForColor("threefold repetition", chess.White) {
			t.Fatal("valid threefold claim rejected")
		}
		r := minipro3Result(g)
		if !r.Over || r.Winner != 0 || r.Reason != "threefold repetition" {
			t.Fatalf("result = %+v want draw threefold repetition", r)
		}
		if g.ClaimDraw("threefold repetition") {
			t.Fatal("second claim after finish accepted")
		}
	})

	t.Run("fifty-move claimable only, not automatic", func(t *testing.T) {
		g, fake := newMinipro3Game(t, Settings{
			FEN:         "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 99 1",
			TimeControl: "unlimited",
		})
		playMinipro3(t, g, fake, 0, "g1", "f3") // halfmove clock reaches 100
		if r := minipro3Result(g); r.Over {
			t.Fatalf("fifty-move clock auto-ended: %+v", r)
		}
		if g.ClaimDraw("threefold repetition") {
			t.Fatal("wrong-reason claim accepted at halfmove 100")
		}
		if !g.ClaimDraw("fifty-move rule") {
			t.Fatal("valid fifty-move claim rejected")
		}
		if r := minipro3Result(g); !r.Over || r.Reason != "fifty-move rule" {
			t.Fatalf("result = %+v want draw fifty-move rule", r)
		}
	})
}

func TestMinipro3ResignAndDrawAgreedSinglePlayer(t *testing.T) {
	t.Run("resignation exactly once", func(t *testing.T) {
		g, _ := newMinipro3Game(t, Settings{BaseSeconds: 60})
		g.mu.Lock()
		g.multiplayer = false // ResignByPlayer is the single-player path
		g.mu.Unlock()
		if !g.ResignByPlayer() {
			t.Fatal("resignation rejected")
		}
		r := minipro3Result(g)
		if !r.Over || r.Winner != chess.Black || r.Reason != "resignation" {
			t.Fatalf("result = %+v want black by resignation", r)
		}
		if g.ResignByPlayer() {
			t.Fatal("second resignation accepted")
		}
	})

	t.Run("bot accepts draw when not winning, declines when winning", func(t *testing.T) {
		g, _ := newMinipro3Game(t, Settings{TimeControl: "unlimited", Side: "white"})
		g.mu.Lock()
		g.multiplayer = false
		g.mu.Unlock()
		accepted, possible := g.OfferDrawToAI()
		if !possible || !accepted {
			t.Fatalf("equal-position offer: accepted=%v possible=%v", accepted, possible)
		}
		if r := minipro3Result(g); !r.Over || r.Reason != "draw agreed" {
			t.Fatalf("result = %+v want draw agreed", r)
		}
		// Finished game: a further offer is not possible at all.
		if _, possible := g.OfferDrawToAI(); possible {
			t.Fatal("draw offer possible after game over")
		}

		// Human plays Black against White's queen: the bot (White) is
		// the winning side and must refuse.
		g2, _ := newMinipro3Game(t, Settings{
			FEN: "7k/8/8/8/8/8/8/KQ6 b - - 0 1", TimeControl: "unlimited", Side: "black",
		})
		g2.mu.Lock()
		g2.multiplayer = false
		g2.mu.Unlock()
		accepted, possible = g2.OfferDrawToAI()
		if !possible || accepted {
			t.Fatalf("winning-position offer: accepted=%v possible=%v want possible+declined", accepted, possible)
		}
		if r := minipro3Result(g2); r.Over {
			t.Fatalf("declined offer ended game: %+v", r)
		}
	})
}

// --- Room state machine ------------------------------------------------------

func TestMinipro3RoomMoveStateMachine(t *testing.T) {
	settings := Settings{BaseSeconds: 60, Side: "white"}

	t.Run("move before start rejected", func(t *testing.T) {
		mgr := NewManagerWithConfig("internal", "")
		room, hostID := mgr.Rooms().Create(settings, chess.White)
		_, _ = mgr.Rooms().Join(room.ID, "")
		if err := mgr.Rooms().Move(room.ID, hostID, "e2", "e4", ""); err == nil {
			t.Fatal("move before start accepted")
		}
	})

	t.Run("non-seated player cannot move", func(t *testing.T) {
		mgr, room, _, _, _ := newMinipro3Room(t, settings)
		if err := mgr.Rooms().Move(room.ID, "intruder", "e2", "e4", ""); err == nil {
			t.Fatal("non-seated move accepted")
		}
	})

	t.Run("out of turn and illegal moves rejected, legal accepted", func(t *testing.T) {
		mgr, room, hostID, guest, _ := newMinipro3Room(t, settings)
		if err := mgr.Rooms().Move(room.ID, guest.ID, "e7", "e5", ""); err == nil {
			t.Fatal("black moved on white's turn")
		}
		if err := mgr.Rooms().Move(room.ID, hostID, "e2", "e5", ""); err == nil {
			t.Fatal("illegal move e2e5 accepted")
		}
		if err := mgr.Rooms().Move(room.ID, hostID, "e7", "e5", ""); err == nil {
			t.Fatal("opponent's piece moved")
		}
		if err := mgr.Rooms().Move(room.ID, hostID, "e2", "e4", ""); err != nil {
			t.Fatalf("legal move rejected: %v", err)
		}
		if err := mgr.Rooms().Move(room.ID, hostID, "g1", "f3", ""); err == nil {
			t.Fatal("white moved twice in a row")
		}
	})

	t.Run("move after resign and after abort rejected", func(t *testing.T) {
		mgr, room, hostID, guest, _ := newMinipro3Room(t, settings)
		if err := mgr.Rooms().Action(room.ID, guest.ID, "resign"); err != nil {
			t.Fatal(err)
		}
		if err := mgr.Rooms().Move(room.ID, hostID, "e2", "e4", ""); err == nil {
			t.Fatal("move after resignation accepted")
		}
		if err := mgr.Rooms().Action(room.ID, hostID, "resign"); err == nil {
			t.Fatal("second resignation accepted")
		}

		mgr2, room2, host2, _, _ := newMinipro3Room(t, settings)
		if err := mgr2.Rooms().Action(room2.ID, host2, "abort"); err != nil {
			t.Fatal(err)
		}
		if err := mgr2.Rooms().Move(room2.ID, host2, "e2", "e4", ""); err == nil {
			t.Fatal("move after abort accepted")
		}
	})
}

func TestMinipro3DrawOfferRoomFlow(t *testing.T) {
	settings := Settings{TimeControl: "unlimited", Side: "white"}

	t.Run("offer before start and by stranger rejected", func(t *testing.T) {
		mgr := NewManagerWithConfig("internal", "")
		room, hostID := mgr.Rooms().Create(settings, chess.White)
		guest, _ := mgr.Rooms().Join(room.ID, "")
		if err := mgr.Rooms().Action(room.ID, guest.ID, "offerDraw"); err == nil {
			t.Fatal("draw offered before match start")
		}
		_ = mgr.Rooms().Start(room.ID, hostID)
		if err := mgr.Rooms().Action(room.ID, "intruder", "offerDraw"); err == nil {
			t.Fatal("non-seated draw offer accepted")
		}
	})

	t.Run("offer decline move-clears and accept flow", func(t *testing.T) {
		mgr, room, hostID, guest, _ := newMinipro3Room(t, settings)

		if err := mgr.Rooms().Action(room.ID, hostID, "acceptDraw"); err == nil {
			t.Fatal("accept with no offer accepted")
		}
		if err := mgr.Rooms().Action(room.ID, guest.ID, "offerDraw"); err != nil {
			t.Fatal(err)
		}
		st, _ := mgr.Rooms().Snapshot(room.ID, hostID)
		if st.DrawOfferedBy != "b" {
			t.Fatalf("drawOfferedBy = %q want b", st.DrawOfferedBy)
		}
		// Spam guard: the same player cannot re-offer while their offer stands.
		if err := mgr.Rooms().Action(room.ID, guest.ID, "offerDraw"); err == nil {
			t.Fatal("duplicate draw offer accepted (spam)")
		}
		// Own offer cannot be accepted by its maker.
		if err := mgr.Rooms().Action(room.ID, guest.ID, "acceptDraw"); err == nil {
			t.Fatal("offerer accepted own offer")
		}
		// Decline clears the offer without ending the game.
		if err := mgr.Rooms().Action(room.ID, hostID, "declineDraw"); err != nil {
			t.Fatal(err)
		}
		st, _ = mgr.Rooms().Snapshot(room.ID, hostID)
		if st.DrawOfferedBy != "" || st.Game.ResultReason == "draw agreed" {
			t.Fatalf("after decline: offer=%q reason=%q", st.DrawOfferedBy, st.Game.ResultReason)
		}
		if err := mgr.Rooms().Action(room.ID, hostID, "acceptDraw"); err == nil {
			t.Fatal("declined offer still acceptable")
		}

		// A move by the opponent implicitly declines a standing offer.
		if err := mgr.Rooms().Action(room.ID, guest.ID, "offerDraw"); err != nil {
			t.Fatal(err)
		}
		if err := mgr.Rooms().Move(room.ID, hostID, "e2", "e4", ""); err != nil {
			t.Fatal(err)
		}
		st, _ = mgr.Rooms().Snapshot(room.ID, hostID)
		if st.DrawOfferedBy != "" {
			t.Fatalf("offer survived opponent move: %q", st.DrawOfferedBy)
		}
		if err := mgr.Rooms().Action(room.ID, guest.ID, "acceptDraw"); err == nil {
			t.Fatal("offer from before a move still acceptable")
		}

		// Fresh offer on black's turn, accepted by white.
		if err := mgr.Rooms().Action(room.ID, guest.ID, "offerDraw"); err != nil {
			t.Fatal(err)
		}
		if err := mgr.Rooms().Action(room.ID, hostID, "acceptDraw"); err != nil {
			t.Fatal(err)
		}
		st, _ = mgr.Rooms().Snapshot(room.ID, hostID)
		if st.Status != "finished" || st.Game.ResultReason != "draw agreed" {
			t.Fatalf("after accept: status=%q reason=%q", st.Status, st.Game.ResultReason)
		}
		if err := mgr.Rooms().Action(room.ID, guest.ID, "offerDraw"); err == nil {
			t.Fatal("offer after finish accepted")
		}
		if err := mgr.Rooms().Action(room.ID, hostID, "acceptDraw"); err == nil {
			t.Fatal("second accept after finish accepted")
		}
	})
}

func TestMinipro3AcceptDrawAfterFlagFall(t *testing.T) {
	// White's clock expires before the accept is processed: the timeout
	// result must stand and the accept must not report a drawn game.
	mgr, room, hostID, guest, fake := newMinipro3Room(t, Settings{BaseSeconds: 60, Side: "white"})
	if err := mgr.Rooms().Action(room.ID, guest.ID, "offerDraw"); err != nil {
		t.Fatal(err)
	}
	room.Game.mu.Lock()
	room.Game.clock.Remaining[0] = time.Second
	room.Game.clock.LastTick = fake.Now()
	room.Game.mu.Unlock()
	fake.Advance(2 * time.Second)
	if err := mgr.Rooms().Action(room.ID, hostID, "acceptDraw"); err == nil {
		t.Fatal("acceptDraw reported success after flag fall")
	}
	r := minipro3Result(room.Game)
	if !r.Over || r.Winner != chess.Black || r.Reason != "timeout" {
		t.Fatalf("result = %+v want black timeout (flag fall beats draw accept)", r)
	}
}

// --- Abort -------------------------------------------------------------------

func TestMinipro3AbortFlows(t *testing.T) {
	t.Run("abort before start cancels the table", func(t *testing.T) {
		mgr := NewManagerWithConfig("internal", "")
		room, hostID := mgr.Rooms().Create(Settings{BaseSeconds: 60, Side: "white"}, chess.White)
		_, _ = mgr.Rooms().Join(room.ID, "")
		if err := mgr.Rooms().Action(room.ID, hostID, "abort"); err != nil {
			t.Fatal(err)
		}
		r := minipro3Result(room.Game)
		if !r.Over || r.Winner != 0 || r.Reason != "game aborted" {
			t.Fatalf("result = %+v want draw game aborted", r)
		}
	})

	t.Run("abort before any move and after moves both draw-abort", func(t *testing.T) {
		mgr, room, _, guest, _ := newMinipro3Room(t, Settings{BaseSeconds: 60, Side: "white"})
		if err := mgr.Rooms().Action(room.ID, guest.ID, "abort"); err != nil {
			t.Fatal(err)
		}
		r := minipro3Result(room.Game)
		if !r.Over || r.Reason != "game aborted" {
			t.Fatalf("pre-move abort: %+v", r)
		}
		room.Game.mu.Lock()
		running := room.Game.clock.Running
		room.Game.mu.Unlock()
		if running {
			t.Fatal("clock running after abort")
		}

		mgr2, room2, host2, _, _ := newMinipro3Room(t, Settings{BaseSeconds: 60, Side: "white"})
		if err := mgr2.Rooms().Move(room2.ID, host2, "e2", "e4", ""); err != nil {
			t.Fatal(err)
		}
		if err := mgr2.Rooms().Action(room2.ID, host2, "abort"); err != nil {
			t.Fatal(err)
		}
		r2 := minipro3Result(room2.Game)
		if !r2.Over || r2.Reason != "game aborted" {
			t.Fatalf("post-move abort: %+v", r2)
		}
		room2.Game.mu.Lock()
		hist := len(room2.Game.history)
		room2.Game.mu.Unlock()
		if hist != 1 {
			t.Fatalf("history len after abort = %d want 1 (preserved)", hist)
		}
	})

	t.Run("no first-move abort deadline: expiry is timeout, not abort", func(t *testing.T) {
		// Current code defines no "first move within X or the game is
		// aborted unrated" rule; White simply flags on time. This pins the
		// behaviour until such a rule is introduced (see report öneri).
		mgr, room, _, _, fake := newMinipro3Room(t, Settings{BaseSeconds: 10, Side: "white"})
		fake.Advance(11 * time.Second)
		mgr.Rooms().TickClocks(fake.Now())
		r := minipro3Result(room.Game)
		if !r.Over || r.Winner != chess.Black || r.Reason != "timeout" {
			t.Fatalf("result = %+v want black timeout (no first-move abort rule)", r)
		}
	})
}

// --- Takeback ------------------------------------------------------------------

func TestMinipro3TakebackFlow(t *testing.T) {
	t.Run("mutual consent, clock kept, moveTimes and hashes rewound", func(t *testing.T) {
		mgr, room, hostID, guest, fake := newMinipro3Room(t, Settings{
			BaseSeconds: 180, Side: "white",
		})
		playRoomMinipro3(t, mgr.Rooms(), room, fake, 2*time.Second, hostID, "e2", "e4")
		playRoomMinipro3(t, mgr.Rooms(), room, fake, 3*time.Second, guest.ID, "e7", "e5")
		playRoomMinipro3(t, mgr.Rooms(), room, fake, time.Second, hostID, "g1", "f3")
		playRoomMinipro3(t, mgr.Rooms(), room, fake, time.Second, guest.ID, "b8", "c6")

		// Standing draw offer must be cleared by the applied takeback.
		if err := mgr.Rooms().Action(room.ID, guest.ID, "offerDraw"); err != nil {
			t.Fatal(err)
		}
		applied, err := mgr.Rooms().RequestTakeback(room.ID, guest.ID, "")
		if err != nil || applied {
			t.Fatalf("single-sided takeback: applied=%v err=%v", applied, err)
		}
		room.Game.mu.Lock()
		if len(room.Game.history) != 4 || len(room.Game.moveTimes) != 4 {
			t.Fatalf("single request changed game: history=%d moveTimes=%d",
				len(room.Game.history), len(room.Game.moveTimes))
		}
		room.Game.mu.Unlock()

		applied, err = mgr.Rooms().RequestTakeback(room.ID, hostID, "")
		if err != nil || !applied {
			t.Fatalf("mutual takeback: applied=%v err=%v", applied, err)
		}

		room.Game.mu.Lock()
		defer room.Game.mu.Unlock()
		if len(room.Game.history) != 2 || len(room.Game.san) != 2 || len(room.Game.undos) != 2 {
			t.Fatalf("after takeback: history=%d san=%d undos=%d want 2/2/2",
				len(room.Game.history), len(room.Game.san), len(room.Game.undos))
		}
		if len(room.Game.moveTimes) != 2 {
			t.Fatalf("moveTimes len = %d want 2 (undone plies rewound)", len(room.Game.moveTimes))
		}
		if room.Game.moveTimes[0] != 2000 || room.Game.moveTimes[1] != 3000 {
			t.Fatalf("moveTimes = %v want [2000 3000]", room.Game.moveTimes)
		}
		// Clock time is NOT refunded: remaining stays as charged, and the
		// restored side to move owns the clock from now.
		if room.Game.clock.Remaining != [2]time.Duration{177 * time.Second, 176 * time.Second} {
			t.Fatalf("remaining = %v want [177s 176s] (no refund)", room.Game.clock.Remaining)
		}
		if room.Game.clock.Active != chess.White || room.Game.pos.STM != chess.White {
			t.Fatalf("active/stm = %v/%v want white", room.Game.clock.Active, room.Game.pos.STM)
		}
		if !room.Game.clock.Running {
			t.Fatal("clock not running after takeback")
		}
		if !room.Game.clock.LastTick.Equal(fake.Now()) {
			t.Fatalf("LastTick = %v want takeback instant %v", room.Game.clock.LastTick, fake.Now())
		}
		// Hash ledger must equal a from-scratch replay of remaining moves.
		replay, err := chess.FromFEN(room.Game.initialFEN)
		if err != nil {
			t.Fatal(err)
		}
		want := map[uint64]int{replay.Hash: 1}
		for _, m := range room.Game.history {
			chess.MakeMove(&replay, m)
			want[replay.Hash]++
		}
		if len(want) != len(room.Game.hashes) {
			t.Fatalf("hash ledger size = %d want %d", len(room.Game.hashes), len(want))
		}
		for h, c := range want {
			if room.Game.hashes[h] != c {
				t.Fatalf("hash %d count = %d want %d", h, room.Game.hashes[h], c)
			}
		}
		if room.Game.pos.FEN() != replay.FEN() {
			t.Fatalf("position = %s want %s", room.Game.pos.FEN(), replay.FEN())
		}
	})

	t.Run("claimable threefold restored by takeback remains claimable", func(t *testing.T) {
		mgr, room, hostID, guest, fake := newMinipro3Room(t, Settings{TimeControl: "unlimited", Side: "white"})
		// 10 plies: initial position occurs at plies 0/4/8 (claimable for
		// White after ply 8), and the ply-10 position is itself a third
		// occurrence. Taking back the last pair restores ply 8.
		seq := [][3]string{
			{hostID, "g1", "f3"}, {guest.ID, "g8", "f6"}, {hostID, "f3", "g1"}, {guest.ID, "f6", "g8"},
			{hostID, "g1", "f3"}, {guest.ID, "g8", "f6"}, {hostID, "f3", "g1"}, {guest.ID, "f6", "g8"},
			{hostID, "g1", "f3"}, {guest.ID, "g8", "f6"},
		}
		for _, m := range seq {
			playRoomMinipro3(t, mgr.Rooms(), room, fake, 0, m[0], m[1], m[2])
		}
		room.Game.mu.Lock()
		claimable := room.Game.claimableReason
		room.Game.mu.Unlock()
		if claimable != "threefold repetition" {
			t.Fatalf("pre-takeback claimable = %q want threefold repetition", claimable)
		}
		if _, err := mgr.Rooms().RequestTakeback(room.ID, guest.ID, ""); err != nil {
			t.Fatal(err)
		}
		applied, err := mgr.Rooms().RequestTakeback(room.ID, hostID, "")
		if err != nil || !applied {
			t.Fatalf("takeback: applied=%v err=%v", applied, err)
		}
		room.Game.mu.Lock()
		claimable = room.Game.claimableReason
		occ := room.Game.hashes[room.Game.pos.Hash]
		room.Game.mu.Unlock()
		if occ != 3 {
			t.Fatalf("restored position occurrences = %d want 3", occ)
		}
		if claimable != "threefold repetition" {
			t.Fatalf("post-takeback claimable = %q want threefold repetition", claimable)
		}
		if !room.Game.ClaimDrawForColor("threefold repetition", chess.White) {
			t.Fatal("claim at restored threefold position rejected")
		}
	})

	t.Run("no moves: mutual request is a harmless no-op", func(t *testing.T) {
		mgr, room, hostID, guest, _ := newMinipro3Room(t, Settings{BaseSeconds: 60, Side: "white"})
		if _, err := mgr.Rooms().RequestTakeback(room.ID, hostID, ""); err != nil {
			t.Fatal(err)
		}
		applied, err := mgr.Rooms().RequestTakeback(room.ID, guest.ID, "")
		if err != nil {
			t.Fatal(err)
		}
		if applied {
			t.Fatal("takeback applied with no history")
		}
	})

	t.Run("finished game cannot be taken back", func(t *testing.T) {
		mgr, room, hostID, guest, _ := newMinipro3Room(t, Settings{BaseSeconds: 60, Side: "white"})
		if err := mgr.Rooms().Move(room.ID, hostID, "e2", "e4", ""); err != nil {
			t.Fatal(err)
		}
		if err := mgr.Rooms().Action(room.ID, hostID, "abort"); err != nil {
			t.Fatal(err)
		}
		if _, err := mgr.Rooms().RequestTakeback(room.ID, guest.ID, ""); err == nil {
			t.Fatal("takeback on finished game accepted (guest)")
		}
		if _, err := mgr.Rooms().RequestTakeback(room.ID, hostID, ""); err == nil {
			t.Fatal("takeback on finished game accepted (host)")
		}
		if r := minipro3Result(room.Game); r.Reason != "game aborted" {
			t.Fatalf("result changed by rejected takeback: %+v", r)
		}
	})
}

// --- Server-side timeout enforcement -------------------------------------------

func TestMinipro3ServerSideTimeoutTick(t *testing.T) {
	t.Run("room tick flags without any client message, exactly once", func(t *testing.T) {
		mgr, room, _, _, fake := newMinipro3Room(t, Settings{BaseSeconds: 10, Side: "white"})
		var mu sync.Mutex
		notifications := 0
		mgr.Rooms().SetGameOverHook(func(_ *Room, _ chess.Result) {
			mu.Lock()
			notifications++
			mu.Unlock()
		})
		room.Game.mu.Lock()
		room.Game.clock.Remaining[0] = 2 * time.Second
		room.Game.mu.Unlock()

		mgr.Rooms().TickClocks(fake.Advance(time.Second))
		if r := minipro3Result(room.Game); r.Over {
			t.Fatalf("flagged early at 1s left: %+v", r)
		}
		if got := minipro3Remaining(room.Game)[0]; got != time.Second {
			t.Fatalf("white remaining = %v want 1s", got)
		}

		mgr.Rooms().TickClocks(fake.Advance(2 * time.Second))
		r := minipro3Result(room.Game)
		if !r.Over || r.Winner != chess.Black || r.Reason != "timeout" {
			t.Fatalf("result = %+v want black timeout", r)
		}
		room.mu.Lock()
		finished := !room.FinishedAt.IsZero()
		room.mu.Unlock()
		if !finished {
			t.Fatal("FinishedAt not set by tick")
		}

		// Further ticks are inert: no second notification, no overwrite.
		mgr.Rooms().TickClocks(fake.Advance(24 * time.Hour))
		mu.Lock()
		got := notifications
		mu.Unlock()
		if got != 1 {
			t.Fatalf("game-over notifications = %d want 1", got)
		}
		if r2 := minipro3Result(room.Game); r2 != r {
			t.Fatalf("result changed after extra ticks: %+v -> %+v", r, r2)
		}
		if rem := minipro3Remaining(room.Game); rem != [2]time.Duration{0, 10 * time.Second} {
			t.Fatalf("remaining after finish = %v want [0s 10s] frozen", rem)
		}
	})

	t.Run("manager tick flags single-player games too", func(t *testing.T) {
		mgr := NewManagerWithConfig("internal", "")
		g, _ := mgr.Create(Settings{BaseSeconds: 60, Side: "white"})
		fake := &fakeClockSource{t: minipro3BaseTime()}
		installMinipro3FakeClock(g, fake)
		mgr.TickClocks(fake.Advance(61 * time.Second))
		r := minipro3Result(g)
		if !r.Over || r.Winner != chess.Black || r.Reason != "timeout" {
			t.Fatalf("result = %+v want black timeout", r)
		}
	})

	t.Run("stale tick timestamp cannot rewind the clock", func(t *testing.T) {
		mgr, room, _, _, fake := newMinipro3Room(t, Settings{BaseSeconds: 60, Side: "white"})
		before := minipro3Remaining(room.Game)
		mgr.Rooms().TickClocks(fake.Now().Add(-time.Minute))
		if got := minipro3Remaining(room.Game); got != before {
			t.Fatalf("remaining changed by stale tick: %v -> %v", before, got)
		}
		room.Game.mu.Lock()
		lastTick := room.Game.clock.LastTick
		room.Game.mu.Unlock()
		if lastTick.Before(fake.Now()) {
			t.Fatalf("LastTick rewound to %v (fake now %v)", lastTick, fake.Now())
		}
	})
}

// --- Flagged moves must return an open error ------------------------------------

func TestMinipro3FlaggedMoveReturnsError(t *testing.T) {
	t.Run("room move at flag fall", func(t *testing.T) {
		mgr, room, hostID, _, fake := newMinipro3Room(t, Settings{BaseSeconds: 60, Side: "white"})
		fake.Advance(61 * time.Second)
		if err := mgr.Rooms().Move(room.ID, hostID, "e2", "e4", ""); err == nil {
			t.Fatal("flagged room move reported success")
		}
		r := minipro3Result(room.Game)
		if !r.Over || r.Winner != chess.Black || r.Reason != "timeout" {
			t.Fatalf("result = %+v want black timeout", r)
		}
		room.Game.mu.Lock()
		hist := len(room.Game.history)
		room.Game.mu.Unlock()
		if hist != 0 {
			t.Fatalf("history = %d want 0", hist)
		}
		room.mu.Lock()
		finished := !room.FinishedAt.IsZero()
		room.mu.Unlock()
		if !finished {
			t.Fatal("room not finalized after flagged move")
		}
	})

	t.Run("single-player HTTP move at flag fall", func(t *testing.T) {
		mgr := NewManagerWithConfig("internal", "")
		h := APIHandler(mgr)
		g, id := mgr.Create(Settings{BaseSeconds: 60, Side: "white"})
		fake := &fakeClockSource{t: minipro3BaseTime()}
		installMinipro3FakeClock(g, fake)
		fake.Advance(61 * time.Second)
		rec := postJSON(t, h, "/api/move", `{"gameId":"`+id+`","from":"e2","to":"e4"}`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("flagged HTTP move status = %d want 400 body=%s", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "game is over") {
			t.Fatalf("flagged HTTP move body = %s want game is over", rec.Body.String())
		}
		st := httptestState(t, h, id)
		if st.Status != "black_won" || st.ResultReason != "timeout" || len(st.Moves) != 0 {
			t.Fatalf("state after flagged move = %+v", st)
		}
	})

	t.Run("simul move at flag fall", func(t *testing.T) {
		mgr := NewManagerWithConfig("internal", "")
		s := mgr.Simuls().Create("Host", 2, "standard", 60, 0)
		board, err := mgr.Simuls().Join(s.ID, "Opponent")
		if err != nil {
			t.Fatal(err)
		}
		if err := mgr.Simuls().Start(s.ID, s.HostToken); err != nil {
			t.Fatal(err)
		}
		// Boards[0] is the host's White board and White moves first.
		hostBoard := s.Boards[0]
		fake := &fakeClockSource{t: minipro3BaseTime()}
		installMinipro3FakeClock(hostBoard.Game, fake)
		fake.Advance(61 * time.Second)
		if err := mgr.Simuls().Move(s.ID, hostBoard.ID, s.HostToken, "e2", "e4", "", ""); err == nil {
			t.Fatal("flagged simul move reported success")
		}
		_ = board
		r := minipro3Result(hostBoard.Game)
		if !r.Over || r.Winner != chess.Black || r.Reason != "timeout" {
			t.Fatalf("simul result = %+v want black timeout", r)
		}
	})
}

// --- Pause / resume / abandon ---------------------------------------------------

func TestMinipro3PauseResumeAndAbandon(t *testing.T) {
	t.Run("paused interval is never charged", func(t *testing.T) {
		mgr, room, _, _, fake := newMinipro3Room(t, Settings{BaseSeconds: 60, Side: "white"})
		_ = mgr
		// Rebase deterministically: room-start broadcasts may have
		// charged microseconds of real time before the fake was installed.
		room.Game.mu.Lock()
		room.Game.clock.Remaining[0] = 60 * time.Second
		room.Game.clock.LastTick = fake.Now()
		room.Game.mu.Unlock()
		fake.Advance(10 * time.Second)
		room.Game.mu.Lock()
		room.Game.pauseClock()
		room.Game.mu.Unlock()
		if got := minipro3Remaining(room.Game)[0]; got != 50*time.Second {
			t.Fatalf("after pause white = %v want 50s (10s charged)", got)
		}
		fake.Advance(time.Hour)
		room.Game.mu.Lock()
		room.Game.resumeClock()
		room.Game.mu.Unlock()
		fake.Advance(5 * time.Second)
		room.Game.mu.Lock()
		room.Game.syncClock(fake.Now())
		got := room.Game.clock.Remaining[0]
		room.Game.mu.Unlock()
		if got != 45*time.Second {
			t.Fatalf("white after resume+5s = %v want 45s (paused hour not charged)", got)
		}
	})

	t.Run("disconnect pauses, one reconnect does not resume, abandon never forfeits", func(t *testing.T) {
		mgr, room, hostID, guest, fake := newMinipro3Room(t, Settings{BaseSeconds: 60, Side: "white"})
		room.mu.Lock()
		room.Guest.LastSeen = time.Now().Add(-time.Minute)
		room.mu.Unlock()
		mgr.Rooms().SweepStale(20 * time.Second)
		room.Game.mu.Lock()
		running := room.Game.clock.Running
		room.Game.mu.Unlock()
		if running {
			t.Fatal("clock running with guest disconnected")
		}
		// Even a day of fake time cannot flag a paused clock: abandon is
		// not a forfeit in the current rules (see report öneri).
		mgr.Rooms().TickClocks(fake.Advance(24 * time.Hour))
		if r := minipro3Result(room.Game); r.Over {
			t.Fatalf("abandoned (disconnected) game ended: %+v", r)
		}
		if expired := mgr.Rooms().CleanupExpired(fake.Now()); len(expired) != 0 {
			t.Fatalf("started abandoned room expired: %v", expired)
		}
		// Host alone coming back must not restart the clock.
		mgr.Rooms().Ping(room.ID, hostID)
		room.Game.mu.Lock()
		running = room.Game.clock.Running
		room.Game.mu.Unlock()
		if running {
			t.Fatal("clock resumed with only host present")
		}
		// Guest reclaim resumes (both seats present again).
		if _, err := mgr.Rooms().Reclaim(room.ID, guest.Token); err != nil {
			t.Fatal(err)
		}
		room.Game.mu.Lock()
		running = room.Game.clock.Running
		lastTick := room.Game.clock.LastTick
		room.Game.mu.Unlock()
		if !running {
			t.Fatal("clock did not resume when both seats reconnected")
		}
		if !lastTick.Equal(fake.Now()) {
			t.Fatalf("LastTick after reclaim = %v want fake now %v", lastTick, fake.Now())
		}
	})
}

// --- Overflow and backward-clock guards ------------------------------------------

func TestMinipro3ClockOverflowSaturates(t *testing.T) {
	const maxDur = time.Duration(1<<63 - 1)
	setup := func(t *testing.T, s Settings) (*Game, *fakeClockSource) {
		t.Helper()
		g, fake := newMinipro3Game(t, s)
		g.mu.Lock()
		defer g.mu.Unlock()
		// Simulate the instant after White's move: position already
		// flipped to Black, Active still White (the mover).
		g.pos.STM = chess.Black
		g.clock.Active = chess.White
		g.clock.Remaining[0] = maxDur - time.Second
		return g, fake
	}

	t.Run("fischer increment saturates at max duration", func(t *testing.T) {
		g, fake := setup(t, Settings{BaseSeconds: 60, IncrementSeconds: 10})
		g.mu.Lock()
		defer g.mu.Unlock()
		g.switchClockAt(0, fake.Now())
		if g.clock.Remaining[0] != maxDur {
			t.Fatalf("remaining = %v want saturated max %v (no wrap)", g.clock.Remaining[0], maxDur)
		}
		if g.clock.Active != chess.Black {
			t.Fatalf("active = %v want black", g.clock.Active)
		}
	})

	t.Run("bronstein credit saturates at max duration", func(t *testing.T) {
		g, fake := setup(t, Settings{BaseSeconds: 60, DelaySeconds: 10, DelayType: "bronstein"})
		g.mu.Lock()
		defer g.mu.Unlock()
		g.switchClockAt(5*time.Second, fake.Now())
		if g.clock.Remaining[0] != maxDur {
			t.Fatalf("remaining = %v want saturated max %v (no wrap)", g.clock.Remaining[0], maxDur)
		}
	})
}

func TestMinipro3BackwardClockStep(t *testing.T) {
	t.Run("sync ignores backward step", func(t *testing.T) {
		g, fake := newMinipro3Game(t, Settings{BaseSeconds: 60})
		g.mu.Lock()
		defer g.mu.Unlock()
		g.syncClock(fake.Now().Add(-10 * time.Second))
		if g.clock.Remaining[0] != 60*time.Second {
			t.Fatalf("remaining = %v want untouched 60s", g.clock.Remaining[0])
		}
		if !g.clock.LastTick.Equal(fake.Now()) {
			t.Fatalf("LastTick rewound to %v", g.clock.LastTick)
		}
	})

	t.Run("switch does not rewind LastTick on backward step", func(t *testing.T) {
		g, fake := newMinipro3Game(t, Settings{BaseSeconds: 60, IncrementSeconds: 2})
		g.mu.Lock()
		defer g.mu.Unlock()
		g.pos.STM = chess.Black // mover (White) has just moved
		g.switchClockAt(-time.Second, fake.Now().Add(-time.Second))
		if g.clock.Remaining[0] != 62*time.Second {
			t.Fatalf("white remaining = %v want 62s (spent clamped, increment credited)", g.clock.Remaining[0])
		}
		if !g.clock.LastTick.Equal(fake.Now()) {
			t.Fatalf("LastTick = %v want unchanged %v (not rewound)", g.clock.LastTick, fake.Now())
		}
		if g.clock.Active != chess.Black {
			t.Fatalf("active = %v want black", g.clock.Active)
		}
	})
}
