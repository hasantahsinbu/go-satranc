package server

import (
	"strings"
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestCheckmateResultAndPGN(t *testing.T) {
	g := newGame("t1", Settings{TimeControl: "unlimited", Side: "white", Difficulty: "easy"})
	pos, err := chess.FromFEN("6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	g.pos = pos
	g.initialFEN = pos.FEN()
	g.hashes = map[uint64]int{pos.Hash: 1}
	mv := chess.Move{From: chess.ParseSquare("a1"), To: chess.ParseSquare("a8")}
	g.mu.Lock()
	ok := g.applyMove(mv)
	st := g.stateLocked()
	g.mu.Unlock()
	if !ok || st.Status != "white_won" || st.ResultReason != "checkmate" {
		t.Fatalf("unexpected result: ok=%v status=%s reason=%s", ok, st.Status, st.ResultReason)
	}
	if !strings.Contains(st.PGN, "Ra8#") || !strings.Contains(st.PGN, "1-0") {
		t.Fatalf("unexpected PGN: %s", st.PGN)
	}
}

func TestTimeoutFlag(t *testing.T) {
	g := newGame("t2", Settings{TimeControl: "bullet1", Side: "white", Difficulty: "easy"})
	g.mu.Lock()
	g.clock.Remaining[0] = 20 * time.Millisecond
	g.clock.LastTick = time.Now().Add(-100 * time.Millisecond)
	g.syncClock(time.Now())
	st := g.stateLocked()
	g.mu.Unlock()
	if st.Status != "black_won" || st.ResultReason != "timeout" {
		t.Fatalf("unexpected flag result: %s / %s", st.Status, st.ResultReason)
	}
}

func TestRematchKeepsMutexUsable(t *testing.T) {
	g := newGame("t3", Settings{TimeControl: "blitz3", Side: "white", Difficulty: "medium"})
	g.mu.Lock()
	g.reset(Settings{TimeControl: "rapid10", Side: "black", Difficulty: "hard"})
	st := g.stateLocked()
	g.mu.Unlock()
	if st.PlayerColor != "b" || st.Status != "playing" || len(st.Moves) != 0 {
		t.Fatalf("unexpected rematch state: %+v", st)
	}
	// The mutex must still be usable after reset (regression smoke).
	g.mu.Lock()
	st2 := g.stateLocked()
	g.mu.Unlock()
	if st2.PlayerColor != "b" || st2.Status != "playing" {
		t.Fatalf("post-reset locked state: %+v", st2)
	}
}
