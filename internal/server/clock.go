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
		// Stop charging time before finishing so a re-entrant sync cannot
		// shave any further milliseconds off an already expired clock.
		c.Running = false
		if chess.InsufficientMaterial(&g.pos) {
			g.finish(chess.Draw("insufficient material on time"))
		} else {
			g.finish(chess.Win(c.Active.Opponent(), "timeout"))
		}
	}
}

// freezeClocks charges any outstanding elapsed time and then permanently
// halts both clocks. The caller must hold g.mu.
func (g *Game) freezeClocks() {
	g.syncClock(time.Now())
	g.clock.Running = false
}

// finish records a terminal result and immediately freezes the clocks so
// resignations, agreed draws and checkmates all stop the countdown at once.
func (g *Game) finish(r chess.Result) {
	if g.result.Over {
		return
	}
	g.freezeClocks()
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
	// g.pos.STM has already flipped, so Active still identifies the mover.
	i := colorIndex(g.clock.Active)
	spent := time.Since(g.clock.LastTick)
	if g.clock.DelayMode == "bronstein" && g.clock.Delays[i] > 0 {
		credit := g.clock.Delays[i]
		if spent < credit {
			credit = spent
		}
		g.clock.Remaining[i] += credit
	} else if g.clock.Increments[i] > 0 {
		g.clock.Remaining[i] += g.clock.Increments[i]
	}
	g.clock.Active = g.pos.STM
	g.clock.LastTick = time.Now()
}
