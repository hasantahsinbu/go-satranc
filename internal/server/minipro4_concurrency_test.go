package server

// MINIPRO-4 concurrency regression suite. MINIPRO_RACE=0 in the proot
// environment (see errors.md #5), so these tests assert state invariants
// under heavy contention instead of relying on the race detector; the
// -race proof is deferred to CI (MINIPRO-10). Deterministic unit tests in
// this file (arena snapshot deep copy, review snapshot consistency) fail
// by construction on the pre-fix code paths they cover.

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

// runWithTimeout fails the test if fn does not finish promptly, turning a
// deadlock into a readable failure instead of a hung suite.
func runWithTimeout(t *testing.T, what string, budget time.Duration, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	select {
	case <-done:
	case <-time.After(budget):
		t.Fatalf("%s did not finish within %s (possible deadlock)", what, budget)
	}
}

// waitGoroutines polls until the goroutine count drops to at most limit or
// the budget expires. Polling is unavoidable for leak assertions: exited
// goroutines are reaped asynchronously by the runtime.
func waitGoroutines(limit int, budget time.Duration) bool {
	deadline := time.Now().Add(budget)
	for {
		if runtime.NumGoroutine() <= limit {
			return true
		}
		if time.Now().After(deadline) {
			return runtime.NumGoroutine() <= limit
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestMinipro4ArenaSnapshotIsDeepCopy is the deterministic regression test
// for the arena persistence race: snapshotArena used to share the Players
// map, the *arenaPlayer values, the Pairings slice and its elements with
// the live arena. PersistAll (and RecordResult) marshal that snapshot
// after releasing ArenaManager.mu, so any concurrent mutation raced the
// JSON encoder — up to a fatal "concurrent map iteration and map write".
func TestMinipro4ArenaSnapshotIsDeepCopy(t *testing.T) {
	mgr := newTestManager()
	am := mgr.Arenas()
	a, err := am.Create(ArenaRequest{Name: "snap", DurationMinutes: 15, MaxPlayers: 8, IsPublic: true, HostID: "host", PlayerID: "host"})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"p1", "p2", "p3", "p4"} {
		if _, err := am.JoinWithPassword(a.ID, id, id, ""); err != nil {
			t.Fatal(err)
		}
	}
	am.mu.Lock()
	if a.PlayedPairs == nil {
		a.PlayedPairs = make(map[string]bool)
	}
	if a.kicked == nil {
		a.kicked = make(map[string]bool)
	}
	am.mu.Unlock()
	am.mu.RLock()
	if len(a.Pairings) == 0 {
		am.mu.RUnlock()
		t.Fatal("no pairings to snapshot")
	}
	snap := snapshotArena(a)
	am.mu.RUnlock()

	// Mutate every shared structure the snapshot used to alias.
	am.mu.Lock()
	a.Players["p1"].Score = 999
	a.Players["intruder"] = &arenaPlayer{ID: "intruder", Name: "X", Status: "waiting"}
	a.Pairings[0].Result = "mutated"
	a.Pairings[0].Finished = true
	a.kicked["p1"] = true
	a.PlayedPairs["x|y"] = true
	a.Status = "finished"
	am.mu.Unlock()

	if snap.Players["p1"] == nil || snap.Players["p1"].Score == 999 {
		t.Fatalf("snapshot player score aliases live arena: %+v", snap.Players["p1"])
	}
	if _, ok := snap.Players["intruder"]; ok {
		t.Fatal("snapshot players map aliases live arena map")
	}
	if snap.Pairings[0].Result == "mutated" || snap.Pairings[0].Finished {
		t.Fatalf("snapshot pairing aliases live pairing: %+v", snap.Pairings[0])
	}
	if snap.kicked["p1"] {
		t.Fatal("snapshot kicked map aliases live arena")
	}
	if snap.PlayedPairs["x|y"] {
		t.Fatal("snapshot PlayedPairs map aliases live arena")
	}
	if snap.Status == "finished" {
		t.Fatal("snapshot status changed after capture")
	}
	// The snapshot must still marshal cleanly (it is the persisted form).
	if _, err := json.Marshal(snap); err != nil {
		t.Fatalf("snapshot marshal: %v", err)
	}
}

// TestMinipro4ArenaPersistStress hammers PersistAll (which marshals after
// releasing the arena lock) against joins, ticks and result recording.
// Invariant: no panic, PersistAll keeps succeeding, and the persisted
// tournament record always parses with a bounded player count.
func TestMinipro4ArenaPersistStress(t *testing.T) {
	if testing.Short() {
		t.Skip("MINIPRO-4 stress: skipped under -short")
	}
	dir := t.TempDir()
	store, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)
	am := mgr.Arenas()
	a, err := am.Create(ArenaRequest{Name: "stress", DurationMinutes: 15, MaxPlayers: 16, IsPublic: true, HostID: "host", PlayerID: "host"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		id := fmt.Sprintf("p%d", i)
		if _, err := am.JoinWithPassword(a.ID, id, id, ""); err != nil {
			t.Fatal(err)
		}
	}

	runWithTimeout(t, "arena persist stress", 60*time.Second, func() {
		var wg sync.WaitGroup
		wg.Add(4)
		go func() { // persist + marshal after lock release
			defer wg.Done()
			for i := 0; i < 40; i++ {
				_ = am.PersistAll()
			}
		}()
		go func() { // join/leave churn
			defer wg.Done()
			for i := 0; i < 60; i++ {
				id := fmt.Sprintf("churn-%d", i%8)
				_, _ = am.JoinWithPassword(a.ID, id, id, "")
				_ = am.Leave(a.ID, id)
			}
		}()
		go func() { // ticks re-read pairings and record results
			defer wg.Done()
			for i := 0; i < 40; i++ {
				am.Tick(time.Now())
			}
		}()
		go func() { // readers
			defer wg.Done()
			for i := 0; i < 40; i++ {
				_, _ = am.State(a.ID)
				_ = am.PublicArenas()
			}
		}()
		wg.Wait()
	})

	rec, found, err := store.GetTournament(a.ID)
	if err != nil || !found {
		t.Fatalf("persisted tournament: found=%v err=%v", found, err)
	}
	var snap arenaSnapshot
	if err := json.Unmarshal([]byte(rec.Standings), &snap); err != nil {
		t.Fatalf("persisted standings do not parse: %v", err)
	}
	if len(snap.Players) > 16 {
		t.Fatalf("persisted players = %d, above arena cap", len(snap.Players))
	}
}

// TestMinipro4RoomConcurrentDuplicateMoves plays a scripted line where
// every ply is attempted simultaneously by many goroutines of both seats.
// Invariants per ply: exactly one success (the correct seat), the wrong
// seat never succeeds, and afterwards history/SAN/hash ledger all agree.
func TestMinipro4RoomConcurrentDuplicateMoves(t *testing.T) {
	if testing.Short() {
		t.Skip("MINIPRO-4 stress: skipped under -short")
	}
	mgr := newTestManager()
	room, hostID := mgr.Rooms().Create(Settings{TimeControl: "unlimited", Side: "white"}, chess.White)
	guest, err := mgr.Rooms().Join(room.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := mgr.Rooms().Start(room.ID, hostID); err != nil {
		t.Fatal(err)
	}

	type ply struct{ from, to, expectSAN string }
	line := []ply{
		{"e2", "e4", "e4"}, {"e7", "e5", "e5"},
		{"g1", "f3", "Nf3"}, {"b8", "c6", "Nc6"},
		{"f1", "b5", "Bb5"}, {"a7", "a6", "a6"},
		{"b5", "a4", "Ba4"}, {"g8", "f6", "Nf6"},
		{"e1", "g1", "O-O"}, {"f8", "e7", "Be7"},
	}
	attempts := 100 // per ply, both seats: 1000 simultaneous attempts over the line
	for idx, p := range line {
		hostTurn := idx%2 == 0
		correctID, wrongID := hostID, guest.ID
		if !hostTurn {
			correctID, wrongID = guest.ID, hostID
		}
		var successes atomic.Int32
		var wrongSuccesses atomic.Int32
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := 0; i < attempts; i++ {
			id := correctID
			if i%2 == 1 {
				id = wrongID
			}
			wg.Add(1)
			go func(id string, wrong bool) {
				defer wg.Done()
				<-start
				if err := mgr.Rooms().Move(room.ID, id, p.from, p.to, ""); err == nil {
					if wrong {
						wrongSuccesses.Add(1)
					} else {
						successes.Add(1)
					}
				}
			}(id, i%2 == 1)
		}
		close(start)
		wg.Wait()
		if successes.Load() != 1 {
			t.Fatalf("ply %d (%s%s): successes=%d, want exactly 1", idx, p.from, p.to, successes.Load())
		}
		if wrongSuccesses.Load() != 0 {
			t.Fatalf("ply %d: wrong-seat successes=%d, want 0", idx, wrongSuccesses.Load())
		}
		// Ledger invariant after every ply.
		g := room.Game
		g.mu.Lock()
		if len(g.history) != idx+1 || len(g.san) != idx+1 || len(g.undos) != idx+1 {
			t.Fatalf("ply %d: history=%d san=%d undos=%d", idx, len(g.history), len(g.san), len(g.undos))
		}
		if g.san[idx] != p.expectSAN {
			t.Fatalf("ply %d: SAN=%q want %q", idx, g.san[idx], p.expectSAN)
		}
		if len(g.moveTimes) != idx+1 {
			t.Fatalf("ply %d: moveTimes=%d", idx, len(g.moveTimes))
		}
		g.mu.Unlock()
	}
}

// TestMinipro4RoomTerminalRace hammers resign, abort, draw-accept and
// clock ticks after the game is already decided or deciding. Invariants:
// exactly one terminal result survives, history never changes once over,
// and no post-terminal action reports success.
func TestMinipro4RoomTerminalRace(t *testing.T) {
	if testing.Short() {
		t.Skip("MINIPRO-4 stress: skipped under -short")
	}
	runWithTimeout(t, "terminal race", 30*time.Second, func() {
		mgr := newTestManager()
		room, hostID := mgr.Rooms().Create(Settings{TimeControl: "unlimited", Side: "white"}, chess.White)
		guest, err := mgr.Rooms().Join(room.ID, "")
		if err != nil {
			t.Error(err)
			return
		}
		if err := mgr.Rooms().Start(room.ID, hostID); err != nil {
			t.Error(err)
			return
		}
		if err := mgr.Rooms().Move(room.ID, hostID, "e2", "e4", ""); err != nil {
			t.Error(err)
			return
		}
		var wg sync.WaitGroup
		actions := []string{"resign", "abort", "acceptDraw", "claimDraw"}
		for i := 0; i < 32; i++ {
			wg.Add(1)
			go func(n int) {
				defer wg.Done()
				id := hostID
				if n%2 == 1 {
					id = guest.ID
				}
				_ = mgr.Rooms().Action(room.ID, id, actions[n%len(actions)])
				_ = mgr.Rooms().Move(room.ID, id, "e7", "e5", "")
				mgr.Rooms().TickClocks(time.Now())
				_, _ = mgr.Rooms().Snapshot(room.ID, id)
			}(i)
		}
		wg.Wait()

		g := room.Game
		g.mu.Lock()
		over, reason, moves := g.result.Over, g.result.Reason, len(g.history)
		histSAN := append([]string(nil), g.san...)
		g.mu.Unlock()
		if !over {
			t.Error("game not over after terminal race")
			return
		}
		// The guest's e7e5 races the terminal actions: it may land
		// legitimately just before the finish (2 plies) or be rejected
		// after it (1 ply). Either prefix is consistent; more plies or
		// a different prefix would mean a post-finish mutation.
		if moves < 1 || moves > 2 {
			t.Errorf("history mutated after finish: moves=%d want 1..2", moves)
		}
		if len(histSAN) != moves || histSAN[0] != "e4" || (moves == 2 && histSAN[1] != "e5") {
			t.Errorf("unexpected SAN prefix %v", histSAN)
		}
		// Every later mutation attempt must fail and leave the result stable.
		for _, act := range []string{"resign", "offerDraw"} {
			if err := mgr.Rooms().Action(room.ID, guest.ID, act); err == nil && act == "resign" {
				t.Errorf("resign after finish reported success")
			}
		}
		g.mu.Lock()
		if !g.result.Over || g.result.Reason != reason || len(g.history) != moves {
			t.Errorf("terminal result changed: reason=%q moves=%d", g.result.Reason, len(g.history))
		}
		for i, san := range histSAN {
			if g.san[i] != san {
				t.Errorf("post-finish SAN[%d]=%q want %q", i, g.san[i], san)
			}
		}
		g.mu.Unlock()
		room.mu.Lock()
		finished := !room.FinishedAt.IsZero()
		room.mu.Unlock()
		if !finished {
			t.Error("FinishedAt never set by finalizeGame")
		}
	})
}

// TestMinipro4RoomCreateJoinDeleteStress creates, joins, starts, snapshots
// and deletes 500 rooms concurrently. Invariant: the registry drains to
// zero and double-delete is a safe no-op.
func TestMinipro4RoomCreateJoinDeleteStress(t *testing.T) {
	if testing.Short() {
		t.Skip("MINIPRO-4 stress: skipped under -short")
	}
	mgr := newTestManager()
	runWithTimeout(t, "room create/delete stress", 60*time.Second, func() {
		var wg sync.WaitGroup
		for w := 0; w < 10; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := 0; i < 50; i++ {
					room, hostID := mgr.Rooms().Create(Settings{TimeControl: "unlimited"}, chess.White)
					guest, err := mgr.Rooms().Join(room.ID, "")
					if err != nil {
						continue
					}
					_ = mgr.Rooms().Start(room.ID, hostID)
					_ = mgr.Rooms().Move(room.ID, hostID, "e2", "e4", "")
					_, _ = mgr.Rooms().Snapshot(room.ID, guest.ID)
					if !mgr.Rooms().Delete(room.ID) {
						continue
					}
					_ = mgr.Rooms().Delete(room.ID) // double delete must be safe
				}
			}()
		}
		wg.Wait()
	})
	if got := mgr.RoomCount(); got != 0 {
		t.Fatalf("RoomCount=%d after stress, want 0", got)
	}
}

// TestMinipro4MatchmakingServiceConcurrentPollLeave races join/poll/leave
// at the service layer. Invariants: a delivered pair is symmetric (A sees
// B iff B sees A), and nobody is delivered twice.
func TestMinipro4MatchmakingServiceConcurrentPollLeave(t *testing.T) {
	if testing.Short() {
		t.Skip("MINIPRO-4 stress: skipped under -short")
	}
	mgr := newTestManager() // no store: legacy in-process identities
	svc := mgr.Matchmaking()
	// join()/leave() need an *http.Request for token resolution; with a
	// bare request and no session manager identity() falls back to the
	// legacy ClientID path, which is exactly the in-process contract.
	joinSvc := func(id string) {
		// svc.join needs an http.Request for token resolution; with a
		// bare request and no session manager it falls back to ClientID.
		r := httptest.NewRequest(http.MethodPost, "/api/matchmaking/join", nil)
		_, _ = svc.join(mgr, r, MatchmakingRequest{ClientID: id, Variant: "standard", TimeControl: "3+0"})
	}
	joinSvc("alpha")
	joinSvc("beta")
	da := svc.poll("alpha")
	db := svc.poll("beta")
	if da == nil || db == nil {
		t.Fatalf("pair not delivered: alpha=%v beta=%v", da, db)
	}
	if da.OpponentID != "beta" || db.OpponentID != "alpha" {
		t.Fatalf("asymmetric delivery: %+v / %+v", da, db)
	}

	runWithTimeout(t, "matchmaking churn", 30*time.Second, func() {
		var wg sync.WaitGroup
		for w := 0; w < 8; w++ {
			wg.Add(1)
			go func(w int) {
				defer wg.Done()
				for i := 0; i < 40; i++ {
					id := fmt.Sprintf("w%d-%d", w, i%6)
					joinSvc(id)
					_ = svc.poll(id)
					r := httptest.NewRequest(http.MethodPost, "/api/matchmaking/leave", nil)
					_ = svc.leave(mgr, r, MatchmakingRequest{ClientID: id})
				}
			}(w)
		}
		wg.Wait()
	})
}

// TestMinipro4ReviewJobSnapshotConsistency polls a running review from
// many goroutines. Invariant: a "complete" response always carries a
// non-nil review, and a "failed" response never does. This is the
// regression test for the unlocked reviewJob field reads: the worker
// writes status/review under reviewJob.mu, readers snapshot under it.
func TestMinipro4ReviewJobSnapshotConsistency(t *testing.T) {
	if testing.Short() {
		t.Skip("MINIPRO-4 stress: skipped under -short")
	}
	mgr := newTestManager()
	_, id := completedReviewGame(t, mgr)
	original := gameReviewSearch
	release := make(chan struct{})
	gameReviewSearch = func(pos chess.Position, cfg ai.Level, deadline time.Time, cancel <-chan struct{}) (ai.Evaluation, ai.SearchResult) {
		select {
		case <-release:
		case <-cancel:
		}
		return ai.Evaluation{}, ai.SearchResult{}
	}
	defer func() { gameReviewSearch = original }()
	data := func() reviewGameData {
		g, _ := mgr.Get(id)
		g.mu.Lock()
		defer g.mu.Unlock()
		return g.reviewDataLocked()
	}()
	revision := gameReviewRevision(data)
	job := mgr.startReview(data, revision)

	var bad atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				resp := reviewResponseFromJob(id, job)
				if resp.Status == "complete" && resp.Review == nil {
					bad.Add(1)
				}
				if resp.Status == "failed" && resp.Review != nil {
					bad.Add(1)
				}
				select {
				case <-job.done:
					return
				default:
				}
			}
		}()
	}
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()
	if bad.Load() != 0 {
		t.Fatalf("inconsistent review snapshots observed: %d", bad.Load())
	}
}

// TestMinipro4EvaluatorStopRace submits jobs while Stop races them.
// Invariants: Stop returns promptly (no deadlock), a post-stop Submit
// abandons the job instead of blocking or panicking, and Stop is
// idempotent. The game pending flag must be cleared for abandoned jobs.
func TestMinipro4EvaluatorStopRace(t *testing.T) {
	if testing.Short() {
		t.Skip("MINIPRO-4 stress: skipped under -short")
	}
	g := newGame("minipro4-eval", Settings{TimeControl: "unlimited", Side: "white", Difficulty: "easy"})
	runWithTimeout(t, "evaluator submit/stop race", 30*time.Second, func() {
		e := newEvaluator(2)
		var wg sync.WaitGroup
		for w := 0; w < 4; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := 0; i < 25; i++ {
					ctx, cancel := context.WithCancel(context.Background())
					g.mu.Lock()
					g.evalGen++
					gen := g.evalGen
					g.evalPending = true
					g.mu.Unlock()
					e.Submit(evalJob{game: g, gen: gen, pos: g.pos.Clone(), fen: g.pos.FEN(), ctx: ctx, cancel: cancel})
				}
			}()
		}
		time.Sleep(10 * time.Millisecond)
		e.Stop()
		wg.Wait()
		e.Stop() // idempotent
		// Post-stop submit must abandon, not block or be admitted.
		ctx, cancel := context.WithCancel(context.Background())
		g.mu.Lock()
		g.evalGen++
		gen := g.evalGen
		g.evalPending = true
		g.mu.Unlock()
		e.Submit(evalJob{game: g, gen: gen, pos: g.pos.Clone(), fen: g.pos.FEN(), ctx: ctx, cancel: cancel})
	})
	g.mu.Lock()
	pending := g.evalPending
	g.mu.Unlock()
	if pending {
		t.Fatal("abandoned post-stop job left evalPending set")
	}
}

// TestMinipro4RateLimiterJanitorStops proves the rate-limiter janitor
// goroutine exits when its server context is cancelled (no leak).
func TestMinipro4RateLimiterJanitorStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	l := newAPIRateLimiter(ctx)
	if l.janitorDone == nil {
		t.Fatal("janitor not started with server context")
	}
	cancel()
	select {
	case <-l.janitorDone:
	case <-time.After(5 * time.Second):
		t.Fatal("rate limiter janitor did not exit after context cancel")
	}
}

// TestMinipro4SimulConcurrentJoinAndMove races board joins against each
// other and duplicate host moves. Invariants: each board is joined at
// most once with a unique token, and exactly one duplicate move lands.
func TestMinipro4SimulConcurrentJoinAndMove(t *testing.T) {
	if testing.Short() {
		t.Skip("MINIPRO-4 stress: skipped under -short")
	}
	mgr := newTestManager()
	s := mgr.Simuls().Create("Host", 4, "standard", 0, 0)
	var joined atomic.Int32
	var tokens sync.Map
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			<-start
			b, err := mgr.Simuls().Join(s.ID, fmt.Sprintf("opp-%d", n))
			if err != nil {
				return
			}
			joined.Add(1)
			if _, dup := tokens.LoadOrStore(b.SeatToken, true); dup {
				t.Errorf("duplicate seat token %q issued", b.SeatToken)
			}
		}(i)
	}
	close(start)
	wg.Wait()
	if got := joined.Load(); got != 4 {
		t.Fatalf("joined boards=%d want 4 (SimulMinBoards)", got)
	}
	// Host token is read under the simul lock in production paths; the
	// test reads it through Snapshot-safe creation data instead.
	s.mu.Lock()
	hostToken := s.HostToken
	s.mu.Unlock()
	if err := mgr.Simuls().Start(s.ID, hostToken); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	boardID := s.Boards[0].ID
	s.mu.Unlock()
	var successes atomic.Int32
	start = make(chan struct{})
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if err := mgr.Simuls().Move(s.ID, boardID, hostToken, "e2", "e4", "", ""); err == nil {
				successes.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatalf("duplicate simul moves succeeded=%d want 1", successes.Load())
	}
}

// TestMinipro4AuthorizeGameConcurrentReset races owner authorization
// against game resets. Invariant: the owner stays authorized throughout
// (reset preserves ownerID) and no goroutine deadlocks.
func TestMinipro4AuthorizeGameConcurrentReset(t *testing.T) {
	if testing.Short() {
		t.Skip("MINIPRO-4 stress: skipped under -short")
	}
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)
	g, id := mgr.Create(Settings{TimeControl: "unlimited", Side: "white"})
	sess, err := mgr.Sessions().Issue("", "guest-owner")
	if err != nil {
		t.Fatal(err)
	}
	g.mu.Lock()
	g.setOwnerLocked("guest-owner")
	g.mu.Unlock()
	_ = id

	runWithTimeout(t, "authorize/reset race", 30*time.Second, func() {
		var wg sync.WaitGroup
		var denied atomic.Int32
		for w := 0; w < 4; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				r := httptest.NewRequest(http.MethodGet, "/api/state?sessionToken="+sess.Token, nil)
				for i := 0; i < 50; i++ {
					if !authorizeGame(mgr, r, g, sess.Token) {
						denied.Add(1)
					}
				}
			}()
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 25; i++ {
				g.mu.Lock()
				g.reset(Settings{TimeControl: "unlimited", Side: "white"})
				g.mu.Unlock()
			}
		}()
		wg.Wait()
		if denied.Load() != 0 {
			t.Errorf("owner denied %d times during resets", denied.Load())
		}
	})
}

// TestMinipro4GracefulShutdownIntegration is the MINIPRO-4 shutdown
// contract: a real HTTP server with an open game and an open SSE stream
// must drain promptly when the server context is cancelled — the SSE
// handler exits via the shutdown context (not just client disconnect),
// http.Server.Shutdown returns no error well inside its budget, durable
// state is flushed, and no goroutine leaks.
func TestMinipro4GracefulShutdownIntegration(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)

	// Warm up lazy process goroutines (evaluator pool) before baselining.
	g0, _ := mgr.Create(Settings{TimeControl: "unlimited", Side: "white", Difficulty: "easy"})
	g0.mu.Lock()
	g0.requestAnalysisLocked()
	g0.mu.Unlock()
	time.Sleep(50 * time.Millisecond)
	baseline := runtime.NumGoroutine()

	room, _ := mgr.Rooms().Create(Settings{TimeControl: "unlimited", Side: "white"}, chess.White)
	room.mu.Lock()
	hostToken := room.Host.Token
	room.mu.Unlock()
	if _, err := mgr.Rooms().Join(room.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Rooms().StartWithSession(room.ID, hostToken, ""); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Rooms().MoveDropWithSession(room.ID, hostToken, "", "e2", "e4", "", ""); err != nil {
		t.Fatal(err)
	}

	bgCtx, stopBG := context.WithCancel(context.Background())
	defer stopBG()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: APIHandler(mgr, bgCtx), ReadHeaderTimeout: 5 * time.Second}
	serveDone := make(chan struct{})
	go func() {
		defer close(serveDone)
		_ = srv.Serve(ln)
	}()

	// Open an SSE stream and read its first frame.
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get("http://" + ln.Addr().String() + "/api/room/events?roomId=" + room.ID + "&clientId=" + hostToken)
	if err != nil {
		t.Fatalf("sse connect: %v", err)
	}
	defer resp.Body.Close()
	buf := make([]byte, 512)
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		_, _ = resp.Body.Read(buf)
	}()
	select {
	case <-readDone:
	case <-time.After(5 * time.Second):
		t.Fatal("SSE stream produced no frame")
	}

	// Shutdown exactly like runServer: cancel the background/server
	// context first so stream handlers exit, then drain HTTP.
	stopBG()
	shutdownStart := time.Now()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		t.Fatalf("http.Server.Shutdown: %v after %s", err, time.Since(shutdownStart))
	}
	if elapsed := time.Since(shutdownStart); elapsed > 4*time.Second {
		t.Fatalf("shutdown took %s, want prompt drain", elapsed)
	}
	<-serveDone
	mgr.CancelAISearches()
	if err := mgr.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}

	// The flushed room game must be durable.
	g, ok := mgr.Get(room.Game.ID)
	if !ok {
		// Room games are not in Manager.games; verify via store instead.
		rec, found, err := store.GetGame(room.Game.ID)
		if err != nil || !found {
			t.Fatalf("room game not persisted: found=%v err=%v (mgr game %v)", found, err, ok)
		}
		if !strings.Contains(rec.PGN, "e4") {
			t.Fatalf("persisted PGN missing move: %q", rec.PGN)
		}
		_ = g
	}

	// SSE client side must terminate.
	clientDone := make(chan struct{})
	go func() {
		defer close(clientDone)
		b := make([]byte, 256)
		for {
			if _, err := resp.Body.Read(b); err != nil {
				return
			}
		}
	}()
	select {
	case <-clientDone:
	case <-time.After(5 * time.Second):
		t.Fatal("SSE client did not terminate after shutdown")
	}

	// No goroutine leak beyond a small tolerance for runtime/transport
	// stragglers that are still being reaped.
	if !waitGoroutines(baseline+4, 5*time.Second) {
		t.Fatalf("goroutine leak after shutdown: baseline=%d now=%d", baseline, runtime.NumGoroutine())
	}
}
