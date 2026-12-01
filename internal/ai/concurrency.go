package ai

import (
	"context"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"go-satranc/internal/chess"
)

// Bot searches share one bounded semaphore so many simultaneous high-level
// games cannot saturate every core. Analysis searches use their own pool in
// the server; changing that pool is not required to bound game searches.
var searchSemaphore chan struct{}

func init() {
	limit := runtime.NumCPU()
	if value := strings.TrimSpace(os.Getenv("CHESS_AI_MAX_CONCURRENCY")); value != "" {
		if n, err := strconv.Atoi(value); err == nil && n > 0 {
			limit = n
		}
	}
	SetSearchConcurrency(limit)
}

// SetSearchConcurrency resizes the bot search semaphore. It must be called
// while no searches are in flight (tests/configuration at startup).
func SetSearchConcurrency(n int) {
	if n < 1 {
		n = 1
	}
	searchSemaphore = make(chan struct{}, n)
}

// SearchConcurrency reports the maximum number of concurrent bot searches.
func SearchConcurrency() int { return cap(searchSemaphore) }

// SearchSlotsInUse reports occupied slots (used by stress tests).
func SearchSlotsInUse() int { return len(searchSemaphore) }

// acquireSearchSlot waits for a slot while honouring cancellation and the
// search deadline. It returns false when the caller must not start searching.
func acquireSearchSlot(cancel <-chan struct{}, deadline time.Time) bool {
	if deadline.IsZero() {
		select {
		case searchSemaphore <- struct{}{}:
			return true
		case <-cancel:
			return false
		}
	}
	wait := time.Until(deadline)
	if wait < 0 {
		wait = 0
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case searchSemaphore <- struct{}{}:
		return true
	case <-cancel:
		return false
	case <-timer.C:
		return false
	}
}

func releaseSearchSlot() { <-searchSemaphore }

// legalFallback returns a legal move so a cancelled game never drops its turn.
func legalFallback(pos chess.Position) chess.Move {
	moves := chess.GenerateLegalMoves(&pos)
	if len(moves) == 0 {
		return chess.Move{}
	}
	return moves[0]
}

// WithContextAwareSearch is a convenience wrapper used by tests and callers
// that hold a Go context rather than a raw cancellation channel.
func WithContextAwareSearch(ctx context.Context, cancel <-chan struct{}) <-chan struct{} {
	if cancel != nil {
		return cancel
	}
	if ctx == nil {
		return nil
	}
	return ctx.Done()
}
