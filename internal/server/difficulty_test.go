package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go-satranc/internal/ai"
)

func patchDifficulty(t *testing.T, h http.Handler, id, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPatch, "/api/game/"+id+"/difficulty", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestDifficultyPatchContract(t *testing.T) {
	mgr := NewManager()
	h := APIHandler(mgr)
	created := postJSON(t, h, "/api/newgame", `{"timeControl":"unlimited","side":"white","difficulty":"1"}`)
	var game GameResponse
	if err := json.Unmarshal(created.Body.Bytes(), &game); err != nil || !game.OK || game.State == nil {
		t.Fatalf("create: %v %s", err, created.Body.String())
	}
	id := game.ID
	before := *game.State

	for _, tc := range []struct {
		body string
		want int
	}{
		{`{"difficulty":"7"}`, http.StatusOK},
		{`{"level":10}`, http.StatusOK},
		{`{"difficulty":"Level 3"}`, http.StatusOK},
		{`{"difficulty":"easy"}`, http.StatusOK},
		{`{"difficulty":"0"}`, http.StatusBadRequest},
		{`{"difficulty":"11"}`, http.StatusBadRequest},
		{`{"difficulty":""}`, http.StatusBadRequest},
		{`{"difficulty":"grandmaster"}`, http.StatusBadRequest},
		{`{"level":-1}`, http.StatusBadRequest},
		{`not json`, http.StatusBadRequest},
	} {
		rec := patchDifficulty(t, h, id, tc.body)
		if rec.Code != tc.want {
			t.Fatalf("PATCH %s = %d %s, want %d", tc.body, rec.Code, rec.Body.String(), tc.want)
		}
		if tc.want == http.StatusOK {
			var resp DifficultyResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || !resp.OK || resp.GameID != id || resp.Name == "" {
				t.Fatalf("bad difficulty response: %v %s", err, rec.Body.String())
			}
			if resp.State == nil || resp.State.FEN != before.FEN || len(resp.State.Moves) != len(before.Moves) {
				t.Fatalf("difficulty change corrupted game state: %s", rec.Body.String())
			}
		}
	}
	missing := patchDifficulty(t, h, "no-such-game", `{"difficulty":"5"}`)
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing game = %d, want 404", missing.Code)
	}
}

func TestDifficultyPatchConcurrent(t *testing.T) {
	mgr := NewManager()
	h := APIHandler(mgr)
	created := postJSON(t, h, "/api/newgame", `{"timeControl":"unlimited","side":"white","difficulty":"1"}`)
	var game GameResponse
	_ = json.Unmarshal(created.Body.Bytes(), &game)
	id := game.ID

	var wg sync.WaitGroup
	for i := 1; i <= 20; i++ {
		wg.Add(1)
		go func(level int) {
			defer wg.Done()
			rec := patchDifficulty(t, h, id, fmt.Sprintf(`{"difficulty":"%d"}`, 1+(level-1)%10))
			if rec.Code != http.StatusOK {
				t.Errorf("concurrent PATCH %d = %d %s", level, rec.Code, rec.Body.String())
			}
		}(i)
	}
	wg.Wait()

	g, ok := mgr.Get(id)
	if !ok {
		t.Fatal("game disappeared after concurrent updates")
	}
	g.mu.Lock()
	level, settings := g.level.Name, g.Settings.Difficulty
	g.mu.Unlock()
	if ai.GetProfile(settings).Name != level {
		t.Fatalf("settings/engine profile diverged: %q vs %q", settings, level)
	}
	// The game must still accept a legal move after all configuration races.
	move := postJSON(t, h, "/api/move", `{"gameId":"`+id+`","from":"e2","to":"e4","promo":""}`)
	if move.Code != http.StatusOK {
		t.Fatalf("move after concurrent patches = %d %s", move.Code, move.Body.String())
	}
}

func TestDifficultyPatchCancelsInFlightSearch(t *testing.T) {
	mgr := NewManager()
	h := APIHandler(mgr)
	// Side black means the engine is to move immediately; level 10 gets a
	// long budget so the PATCH lands while the first search is running.
	created := postJSON(t, h, "/api/newgame", `{"timeControl":"unlimited","side":"black","difficulty":"10"}`)
	var game GameResponse
	_ = json.Unmarshal(created.Body.Bytes(), &game)
	id := game.ID

	rec := patchDifficulty(t, h, id, `{"difficulty":"1"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH = %d %s", rec.Code, rec.Body.String())
	}
	deadline := time.Now().Add(4 * time.Second)
	for {
		g, _ := mgr.Get(id)
		g.mu.Lock()
		plies := len(g.san)
		g.mu.Unlock()
		if plies >= 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("engine did not move after search cancellation")
		}
		time.Sleep(10 * time.Millisecond)
	}
	g, _ := mgr.Get(id)
	g.mu.Lock()
	plies := len(g.san)
	level := g.level.Name
	g.mu.Unlock()
	if plies != 1 {
		t.Fatalf("cancelled search applied %d moves, want exactly 1", plies)
	}
	if level != "Seviye 1" {
		t.Fatalf("engine profile not updated: %q", level)
	}
}
