package server

import (
	"time"

	"go-satranc/internal/chess"
)

func colorIndex(c chess.Color) int {
	if c == chess.White {
		return 0
	}
	return 1
}

// ClockSource is the injectable time source for a game's chess clock
// (MINIPRO-3). Production games read the real wall clock through
// realClockSource, whose time values carry Go's monotonic reading, so
// elapsed-time arithmetic (now.Sub(LastTick)) is immune to wall-clock
// jumps. Tests install a fakeClockSource and advance it explicitly; no
// test needs to sleep. The existing Clock struct below remains the
// persisted clock state — this interface is deliberately named
// ClockSource to avoid breaking that public type.
type ClockSource interface {
	Now() time.Time
}

// realClockSource is the production ClockSource.
type realClockSource struct{}

func (realClockSource) Now() time.Time { return time.Now() }

// now returns the game's authoritative current time. A nil source (games
// constructed as bare literals, e.g. in older tests) falls back to the
// real clock.
func (g *Game) now() time.Time {
	if g.clockSource != nil {
		return g.clockSource.Now()
	}
	return time.Now()
}

// maxClockDuration is the largest representable time.Duration (~292 years
// of nanoseconds). Crediting a clock must saturate here instead of
// wrapping negative when increment leftovers accumulate.
const maxClockDuration = time.Duration(1<<63 - 1)

// creditClock adds credit to remaining, saturating at maxClockDuration.
func creditClock(remaining, credit time.Duration) time.Duration {
	if credit <= 0 {
		return remaining
	}
	if remaining > maxClockDuration-credit {
		return maxClockDuration
	}
	return remaining + credit
}

// Clock is server-authoritative: the clock of Active is charged in real time.
type Clock struct {
	Base       time.Duration
	Increments [2]time.Duration
	Delays     [2]time.Duration
	DelayMode  string // "" or "fischer" = add full increment; "bronstein" = refund only time spent up to delay
	Remaining  [2]time.Duration
	Active     chess.Color
	LastTick   time.Time
	Running    bool
}

// newClockFromSeconds builds a clock from arbitrary base/increment values.
// Both zero means unlimited/casual play.
func newClockFromSeconds(baseSeconds, incrementSeconds int) Clock {
	base := time.Duration(baseSeconds) * time.Second
	inc := time.Duration(incrementSeconds) * time.Second
	c := Clock{
		Base:       base,
		Increments: [2]time.Duration{inc, inc},
		Active:     chess.White,
		LastTick:   time.Now(),
	}
	if base > 0 {
		c.Remaining[0] = base
		c.Remaining[1] = base
		c.Running = true
	}
	return c
}

// newClockWithDelay builds a clock with a per-move delay. Bronstein mode
// credits back only the time actually spent, up to the delay; Fischer mode
// (the default) credits the full increment after every move.
func newClockWithDelay(baseSeconds, incrementSeconds, delaySeconds int, mode string) Clock {
	c := newClockFromSeconds(baseSeconds, incrementSeconds)
	c.Delays = [2]time.Duration{
		time.Duration(delaySeconds) * time.Second, time.Duration(delaySeconds) * time.Second,
	}
	if mode != "bronstein" {
		mode = "fischer"
	}
	c.DelayMode = mode
	return c
}

// presetSeconds resolves the legacy time-control aliases to numeric settings.
func presetSeconds(name string) (base, increment int, ok bool) {
	switch name {
	case "bullet1", "1+0":
		return 60, 0, true
	case "blitz3", "3+0":
		return 180, 0, true
	case "3+2":
		return 180, 2, true
	case "rapid10", "10+0":
		return 600, 0, true
	case "5+0":
		return 300, 0, true
	case "15+10":
		return 900, 10, true
	case "30+0":
		return 1800, 0, true
	case "unlimited", "casual":
		return 0, 0, true
	}
	return 0, 0, false
}

// newClock keeps the preset-based constructor for internal callers.
func newClock(timeControl string) Clock {
	base, inc, ok := presetSeconds(timeControl)
	if !ok {
		base, inc = 0, 0
	}
	return newClockFromSeconds(base, inc)
}

// syncClock charges elapsed time to the active side and flags a zero clock.
// The caller must hold the game lock.
func (g *Game) syncClock(now time.Time) {
	c := &g.clock
	if !c.Running || c.Base == 0 {
		return
	}
	i := colorIndex(c.Active)
	elapsed := now.Sub(c.LastTick)
	if elapsed < 0 {
		// A stale timestamp (e.g. a shared ticker now) must not rewind
		// LastTick, otherwise the next sync charges the same interval twice.
		return
	}
	c.Remaining[i] -= elapsed
	if c.Remaining[i] < 0 {
		c.Remaining[i] = 0
	}
	c.LastTick = now

	if c.Remaining[i] == 0 {
		// Resolve flag fall directly. Calling finish here would recurse through
		// freezeClocks and could let an outer draw/resign overwrite the timeout.
		c.Running = false
		if !g.result.Over {
			if timeoutSideCanMate(&g.pos, c.Active.Opponent()) {
				g.result = chess.Win(c.Active.Opponent(), "timeout")
			} else {
				g.result = chess.Draw("insufficient material on time")
			}
			g.persistTransitionLocked()
		}
	}
}

// timeoutSideCanMate implements the timeout rule from the perspective of the
// non-flagging side. A bare king can never win on time. With only minor pieces,
// mating possibilities depend on both sides' remaining material; major pieces
// and pawns always retain a mating sequence in orthodox variants.
func timeoutSideCanMate(pos *chess.Position, side chess.Color) bool {
	knights, bishops := 0, 0
	bishopSquares := [2]bool{}
	hasMaterial, opponentHasMaterial, hasMajor := false, false, false
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		pc := pos.Board[sq]
		if pc == chess.Empty {
			continue
		}
		pieceSide := chess.White
		if pc < 0 {
			pieceSide = chess.Black
		}
		typeOf := pc
		if typeOf < 0 {
			typeOf = -typeOf
		}
		if typeOf == chess.King {
			continue
		}
		if pieceSide == side {
			hasMaterial = true
			switch typeOf {
			case chess.Pawn, chess.Rook, chess.Queen:
				hasMajor = true
			case chess.Knight:
				knights++
			case chess.Bishop:
				bishops++
				bishopSquares[((int(sq)>>4)+(int(sq)&7))&1] = true
			}
		} else {
			opponentHasMaterial = true
		}
	}
	if pos.IsCrazyhouse() {
		for t := chess.Pawn; t <= chess.Queen; t++ {
			if pos.PocketCount(side, t) > 0 {
				return true
			}
		}
	}
	if !hasMaterial {
		return false
	}
	if pos.Variant == string(chess.VariantAtomic) {
		return !chess.InsufficientMaterial(pos)
	}
	if hasMajor {
		return true
	}
	if knights >= 2 || knights > 0 && bishops > 0 || bishopSquares[0] && bishopSquares[1] {
		return true
	}
	if !opponentHasMaterial {
		return false
	}
	return !chess.InsufficientMaterial(pos)
}

// freezeClocks charges any outstanding elapsed time and then permanently
// halts both clocks. The caller must hold g.mu.
func (g *Game) freezeClocks() {
	g.syncClock(g.now())
	g.clock.Running = false
}

// finish records a terminal result and immediately freezes the clocks so
// resignations, agreed draws and checkmates all stop the countdown at once.
func (g *Game) finish(r chess.Result) {
	if g.result.Over {
		return
	}
	g.freezeClocks()
	// Flag fall detected while freezing has precedence over the requested
	// terminal action and must never be overwritten by its outer stack frame.
	if g.result.Over {
		return
	}
	g.result = r
}

// abort halts the clocks and invalidates any engine search still in flight.
// The caller must hold g.mu.
func (g *Game) abort() {
	g.freezeClocks()
	if g.aiCancel != nil {
		g.aiCancel()
		g.aiCancel = nil
	}
	if g.evalCancel != nil {
		g.evalCancel()
		g.evalCancel = nil
	}
	g.evalPending = false
	if !g.result.Over {
		g.result = chess.Draw("game aborted")
	}
	g.gen++
}

func (g *Game) switchClock() {
	now := g.now()
	g.switchClockAt(now.Sub(g.clock.LastTick), now)
}

// switchClockAt credits the mover using the thinking interval measured before
// syncClock advanced LastTick. Keeping that interval explicit prevents the
// Bronstein refund from collapsing to server processing time.
func (g *Game) switchClockAt(spent time.Duration, now time.Time) {
	// g.pos.STM has already flipped, so Active still identifies the mover.
	i := colorIndex(g.clock.Active)
	if spent < 0 {
		spent = 0
	}
	if g.clock.DelayMode == "bronstein" && g.clock.Delays[i] > 0 {
		credit := g.clock.Delays[i]
		if spent < credit {
			credit = spent
		}
		g.clock.Remaining[i] = creditClock(g.clock.Remaining[i], credit)
	} else if g.clock.Increments[i] > 0 {
		g.clock.Remaining[i] = creditClock(g.clock.Remaining[i], g.clock.Increments[i])
	}
	g.clock.Active = g.pos.STM
	// Never rewind LastTick: a stale/backward timestamp must not let the
	// next sync charge the same interval twice (mirrors syncClock's guard).
	// The production source is monotonic, so this only fires for injected
	// sources that step backward.
	if !now.Before(g.clock.LastTick) {
		g.clock.LastTick = now
	}
}
