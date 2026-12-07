package server

import (
	"sync"
	"testing"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

func testStartFEN() string {
	p := chess.NewGame()
	return p.FEN()
}

func arenaFireFixture(t *testing.T) (*Manager, *Arena) {
	t.Helper()
	mgr := NewManagerWithConfig("internal", "")
	am := mgr.Arenas()
	a, err := am.Create(ArenaRequest{Name: "Fire", DurationMinutes: 15, BaseSeconds: 180, MaxPlayers: 4, IsPublic: true})
	if err != nil {
		t.Fatal(err)
	}
	a.Status = "running"
	a.Players["p1"] = &arenaPlayer{ID: "p1", Name: "P1", Status: "playing"}
	a.Players["p2"] = &arenaPlayer{ID: "p2", Name: "P2", Status: "playing"}
	return mgr, a
}

func newArenaPair(white, black string) *arenaPairing {
	return &arenaPairing{ID: white + black, White: white, Black: black, RoomID: "room-" + white + black}
}

func TestArenaFireScoringTable(t *testing.T) {
	mgr, a := arenaFireFixture(t)
	am := mgr.Arenas()

	am.RecordResult(a, newArenaPair("p1", "p2"), chess.White, "game")
	if got := a.Players["p1"].Score; got != 2 {
		t.Fatalf("first win = %d, want 2", got)
	}
	am.RecordResult(a, newArenaPair("p1", "p2"), chess.White, "game")
	if got := a.Players["p1"].Score; got != 4 {
		t.Fatalf("second consecutive win = %d, want 4 (not yet on fire)", got)
	}
	am.RecordResult(a, newArenaPair("p1", "p2"), chess.White, "game")
	if got := a.Players["p1"].Score; got != 8 {
		t.Fatalf("third consecutive win = %d, want 8 (4 fire points)", got)
	}
	// Draw while on fire awards two and resets the streak.
	am.RecordResult(a, newArenaPair("p1", "p2"), chess.Color(0), "game")
	if got := a.Players["p1"].Score; got != 10 || a.Players["p1"].Streak != 0 {
		t.Fatalf("fire draw = score %d streak %d, want 10/0", got, a.Players["p1"].Streak)
	}
	// A win after reset is worth the normal two points.
	am.RecordResult(a, newArenaPair("p1", "p2"), chess.White, "game")
	if got := a.Players["p1"].Score; got != 12 {
		t.Fatalf("win after reset = %d, want 12", got)
	}

	// Black scoring mirrors White: the first two wins are 2 each, the third
	// win while already on a 2+ streak is 4.
	beforeBlack := a.Players["p2"].Score
	am.RecordResult(a, newArenaPair("p1", "p2"), chess.Black, "game")
	if got := a.Players["p2"].Score; got != beforeBlack+2 {
		t.Fatalf("black first win = %d, want %d", got, beforeBlack+2)
	}
	am.RecordResult(a, newArenaPair("p1", "p2"), chess.Black, "game")
	if got := a.Players["p2"].Score; got != beforeBlack+4 {
		t.Fatalf("black second win = %d, want %d", got, beforeBlack+4)
	}
	am.RecordResult(a, newArenaPair("p1", "p2"), chess.Black, "game")
	if got := a.Players["p2"].Score; got != beforeBlack+8 {
		t.Fatalf("black fire win = %d, want %d", got, beforeBlack+8)
	}
}

func TestArenaBerserkBonusOnlyOnWin(t *testing.T) {
	mgr, a := arenaFireFixture(t)
	am := mgr.Arenas()
	pair := newArenaPair("p1", "p2")
	pair.BerserkWhite = true
	am.RecordResult(a, pair, chess.White, "game")
	if got := a.Players["p1"].Score; got != 3 {
		t.Fatalf("berserk first win = %d, want 3", got)
	}

	// A second win before Fire is still 2 + 1 = 3.
	pair = newArenaPair("p1", "p2")
	pair.BerserkWhite = true
	am.RecordResult(a, pair, chess.White, "game")
	if got := a.Players["p1"].Score; got != 6 {
		t.Fatalf("second berserk win = %d, want 6", got)
	}

	// Fire + berserk = 4 + 1 on the third consecutive win.
	pair = newArenaPair("p1", "p2")
	pair.BerserkWhite = true
	am.RecordResult(a, pair, chess.White, "game")
	if got := a.Players["p1"].Score; got != 11 {
		t.Fatalf("fire+berserk win = %d, want 11", got)
	}

	// A berserk draw adds no bonus, awards fire draw points, and resets.
	pair = newArenaPair("p1", "p2")
	pair.BerserkWhite = true
	am.RecordResult(a, pair, chess.Color(0), "game")
	if got := a.Players["p1"].Score; got != 13 {
		t.Fatalf("berserk fire draw = %d, want 13 (no +1)", got)
	}

	// A berserk loss adds no bonus.
	pair = newArenaPair("p1", "p2")
	pair.BerserkWhite = true
	am.RecordResult(a, pair, chess.Black, "game")
	if got := a.Players["p1"].Score; got != 13 || a.Players["p1"].Streak != 0 {
		t.Fatalf("berserk loss = score %d streak %d, want 13/0", got, a.Players["p1"].Streak)
	}

	// Black berserk win on a fresh table.
	mgr2, a2 := arenaFireFixture(t)
	pair = newArenaPair("p1", "p2")
	pair.BerserkBlack = true
	mgr2.Arenas().RecordResult(a2, pair, chess.Black, "game")
	if got := a2.Players["p2"].Score; got != 3 {
		t.Fatalf("black berserk win = %d, want 3", got)
	}
}

func TestArenaResultCopiesGameBerserkFlags(t *testing.T) {
	mgr, a := arenaFireFixture(t)
	room, _ := mgr.Rooms().Create(Settings{Variant: "standard", BaseSeconds: 180}, chess.White)
	room.Game.mu.Lock()
	room.Game.berserkWhite = true
	room.Game.berserkBlack = false
	room.Game.mu.Unlock()
	pair := &arenaPairing{ID: "pair", White: "p1", Black: "p2", RoomID: room.ID}
	mgr.Arenas().mu.Lock()
	a.Pairings = append(a.Pairings, pair)
	mgr.Arenas().mu.Unlock()
	mgr.Arenas().recordRoomResult(room.ID, chess.Win(chess.White, "resignation"))
	if !pair.BerserkWhite || pair.BerserkBlack {
		t.Fatalf("pairing flags = %+v", pair)
	}
	if got := a.Players["p1"].Score; got != 3 {
		t.Fatalf("berserk room result score = %d, want 3", got)
	}
	state, ok := mgr.Arenas().State(a.ID)
	if !ok {
		t.Fatal("arena state missing")
	}
	foundPair := false
	for _, p := range state.Pairings {
		if p.ID == pair.ID {
			foundPair = true
			if !p.BerserkWhite {
				t.Fatal("state did not project berserkWhite")
			}
		}
	}
	if !foundPair {
		t.Fatal("pairing missing from state")
	}
}

func TestArenaFireStateAndPersistence(t *testing.T) {
	st, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	mgr := NewManagerWithConfig("internal", "")
	mgr.SetStore(st)
	a, err := mgr.Arenas().Create(ArenaRequest{Name: "Persist", DurationMinutes: 15, BaseSeconds: 180, MaxPlayers: 4})
	if err != nil {
		t.Fatal(err)
	}
	a.Players["p1"] = &arenaPlayer{ID: "p1", Name: "P1"}
	a.Players["p2"] = &arenaPlayer{ID: "p2", Name: "P2"}
	mgr.Arenas().RecordResult(a, newArenaPair("p1", "p2"), chess.White, "game")
	mgr.Arenas().RecordResult(a, newArenaPair("p1", "p2"), chess.White, "game")

	state, _ := mgr.Arenas().State(a.ID)
	if len(state.Players) != 2 {
		t.Fatalf("players = %d", len(state.Players))
	}
	for _, p := range state.Players {
		if p.ID == "p1" {
			if !p.OnFire || p.PointsPerWin != 4 {
				t.Fatalf("fire projection = %+v", p)
			}
		}
	}

	restored := NewManagerWithConfig("internal", "")
	restored.SetStore(st)
	if err := restored.RestoreArenas(); err != nil {
		t.Fatal(err)
	}
	rstate, ok := restored.Arenas().State(a.ID)
	if !ok {
		t.Fatal("restored arena missing")
	}
	for _, p := range rstate.Players {
		if p.ID == "p1" && (p.Score != 4 || p.Streak != 2) {
			t.Fatalf("restored p1 = %+v", p)
		}
	}
}

func TestBerserkGameEligibilityClockAndPersistence(t *testing.T) {
	st, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	mgr := NewManagerWithConfig("internal", "")
	mgr.SetStore(st)
	g, _ := mgr.Create(Settings{Variant: "standard", BaseSeconds: 180, IncrementSeconds: 2, TimeControl: "3+2"})
	g.mu.Lock()
	if err := g.Berserk(chess.White); err != nil {
		g.mu.Unlock()
		t.Fatal(err)
	}
	g.persistTransitionLocked()
	if g.clock.Remaining[0] != 90*time.Second || g.clock.Increments[0] != 0 {
		g.mu.Unlock()
		t.Fatalf("berserk clock = %v inc %v", g.clock.Remaining[0], g.clock.Increments[0])
	}
	if g.clock.Remaining[1] != 180*time.Second || g.clock.Increments[1] != 2*time.Second {
		g.mu.Unlock()
		t.Fatalf("opponent clock changed: %v inc %v", g.clock.Remaining[1], g.clock.Increments[1])
	}
	if g.berserkBonusW != 1 || g.berserkBonusB != 0 {
		g.mu.Unlock()
		t.Fatalf("bonus flags = %d/%d", g.berserkBonusW, g.berserkBonusB)
	}
	if err := g.Berserk(chess.White); err == nil {
		g.mu.Unlock()
		t.Fatal("duplicate berserk accepted")
	}
	g.mu.Unlock()

	// Finite state after two white moves reject.
	g2 := newMultiplayerGame("b2", Settings{BaseSeconds: 180, IncrementSeconds: 2}, chess.White)
	g2.mu.Lock()
	for _, uci := range []string{"e2e4", "e7e5", "d2d4"} {
		from, to := chess.ParseSquare(uci[:2]), chess.ParseSquare(uci[2:4])
		mv := g2.findLegalMove(from, to, chess.Empty)
		if mv == nil {
			g2.mu.Unlock()
			t.Fatalf("test move %s is not legal", uci)
		}
		g2.applyMove(*mv)
	}
	err = g2.Berserk(chess.White)
	g2.mu.Unlock()
	if err == nil {
		t.Fatal("berserk accepted after second move")
	}

	unlimited := newMultiplayerGame("b3", Settings{}, chess.White)
	unlimited.mu.Lock()
	err = unlimited.Berserk(chess.White)
	unlimited.mu.Unlock()
	if err == nil {
		t.Fatal("berserk accepted in unlimited game")
	}

	finished := newMultiplayerGame("b4", Settings{BaseSeconds: 180}, chess.White)
	finished.mu.Lock()
	finished.result = chess.Win(chess.White, "resignation")
	err = finished.Berserk(chess.White)
	finished.mu.Unlock()
	if err == nil {
		t.Fatal("berserk accepted on finished game")
	}

	// Persistence round trip restores the flags and bonus.
	g.mu.Lock()
	rec, found, err := mgr.Store().GetGame(g.ID)
	if err != nil || !found {
		g.mu.Unlock()
		t.Fatalf("stored game: %v %v", err, found)
	}
	g.mu.Unlock()
	restored, err := restoreGameRecord(rec, mgr.Store())
	if err != nil {
		t.Fatal(err)
	}
	restored.mu.Lock()
	defer restored.mu.Unlock()
	if !restored.berserkWhite || restored.berserkBonusW != 1 || restored.clock.Increments[0] != 0 {
		t.Fatalf("restored berserk state = %+v", restored)
	}
}

func TestBerserkConcurrentActivationAndResult(t *testing.T) {
	mgr, a := arenaFireFixture(t)
	g := newMultiplayerGame("race", Settings{BaseSeconds: 180}, chess.White)
	var wg sync.WaitGroup
	var successes int32
	var mu sync.Mutex
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			g.mu.Lock()
			err := g.Berserk(chess.White)
			g.mu.Unlock()
			if err == nil {
				mu.Lock()
				successes++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if successes != 1 {
		t.Fatalf("concurrent berserk activations = %d, want 1", successes)
	}

	pair := newArenaPair("p1", "p2")
	pair.BerserkWhite = g.berserkWhite
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			mgr.Arenas().RecordResult(a, pair, chess.White, "game")
		}()
	}
	wg.Wait()
	if got := a.Players["p1"].Score; got != 3 {
		t.Fatalf("concurrent result scored %d, want 3", got)
	}
}
