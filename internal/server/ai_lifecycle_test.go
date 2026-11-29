package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-satranc/internal/ai"
)

// TestAIGameKeepsReplying plays many moves against the AI and waits for the
// bot reply on every turn. A stalled goroutine or stuck mutex shows up as a
// timeout here.
func TestAIGameKeepsReplying(t *testing.T) {
	for _, side := range []string{"white", "black"} {
		for _, variant := range []string{"standard", "chess960", "threecheck", "koth", "atomic"} {
			t.Run(side+"/"+variant, func(t *testing.T) {
				mgr := NewManagerWithConfig("internal", "")
				h := APIHandler(mgr)
				body := `{"variant":"` + variant + `","baseSeconds":0,"incrementSeconds":0,"side":"` + side + `","difficulty":"easy","timeControl":"casual"}`
				rec := postJSON(t, h, "/api/new", body)
				var created GameResponse
				if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || !created.OK {
					t.Fatalf("create game: %v %s", err, rec.Body.String())
				}
				id := created.ID
				replies := 0
				for replies < 20 {
					waitForPlayerTurn(t, h, id)
					st := getAIGameState(t, h, id)
					if st == nil {
						t.Fatalf("%s: no state for AI game", variant)
					}
					if st.Status != "playing" {
						g, ok := mgr.Get(id)
						if !ok {
							t.Fatal("game vanished")
						}
						g.mu.Lock()
						g.reset(Settings{Variant: variant, Difficulty: "easy", TimeControl: "casual", Side: side})
						g.maybeStartAI()
						g.mu.Unlock()
						continue
					}
					if len(st.LegalMoves) == 0 {
						t.Fatalf("%s: no legal player move at ply %d", variant, len(st.Moves))
					}
					mv := st.LegalMoves[0]
					promo := ""
					if idx := strings.Index(mv.SAN, "="); idx >= 0 && idx+1 < len(mv.SAN) {
						promo = strings.ToLower(string(mv.SAN[idx+1]))
					}
					before := len(st.Moves)
					rec = postJSON(t, h, "/api/move", `{"gameId":"`+id+`","from":"`+mv.From+`","to":"`+mv.To+`","promo":"`+promo+`"}`)
					var moved GameResponse
					if err := json.Unmarshal(rec.Body.Bytes(), &moved); err != nil || !moved.OK {
						t.Fatalf("%s: player move failed: %v %s", variant, err, rec.Body.String())
					}
					deadline := time.Now().Add(3 * time.Second)
					for time.Now().Before(deadline) {
						cur := getAIGameState(t, h, id)
						if cur == nil {
							t.Fatalf("%s: state vanished", variant)
						}
						if len(cur.Moves) >= before+2 || cur.Status != "playing" {
							replies++
							break
						}
						time.Sleep(20 * time.Millisecond)
					}
					if time.Now().After(deadline) {
						t.Fatalf("%s: AI did not reply after %d replies (ply %d)", variant, replies, before)
					}
				}
			})
		}
	}
}

// TestTimeManagement verifies the clock-aware allocation: a budget never eats
// the whole remaining clock, never exceeds the profile maximum, and grows with
// the time available.
func TestTimeManagement(t *testing.T) {
	profile := ai.Hard
	short := ai.TimeBudgetForClock(time.Second, 0, profile)
	medium := ai.TimeBudgetForClock(3*time.Second, 2*time.Second, profile)
	long := ai.TimeBudgetForClock(60*time.Second, 0, profile)
	if short <= 0 || medium <= 0 || long <= 0 {
		t.Fatalf("short/medium/long budgets = %v/%v/%v, want positive", short, medium, long)
	}
	if !(short < medium && medium <= long) {
		t.Fatalf("budget is not monotonic in remaining time: %v %v %v", short, medium, long)
	}
	for name, tc := range map[string]struct {
		remaining, increment, budget time.Duration
	}{
		"1s/0":  {time.Second, 0, short},
		"3s/2":  {3 * time.Second, 2 * time.Second, medium},
		"60s/0": {60 * time.Second, 0, long},
	} {
		if tc.budget > tc.remaining/3 {
			t.Errorf("%s: budget %v exceeds a third of remaining %v", name, tc.budget, tc.remaining)
		}
		if tc.budget > profile.TimeBudget {
			t.Errorf("%s: budget %v exceeds profile max %v", name, tc.budget, profile.TimeBudget)
		}
		if tc.remaining-tc.budget <= 0 {
			t.Errorf("%s: budget leaves no safety time", name)
		}
	}
	if got := ai.TimeBudgetForClock(0, 0, profile); got != 0 {
		t.Fatalf("expired clock budget = %v, want 0", got)
	}
}

// TestAIAlwaysMoves cancels the in-flight search and asserts the bot still
// plays a legal move. Cancellation from a superseded generation must still
// suppress the stale move, so the fallback is safe for rematches too.
func TestAIAlwaysMoves(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	created := postJSON(t, h, "/api/new",
		`{"variant":"standard","timeControl":"1+0","baseSeconds":60,"side":"black","difficulty":"hard"}`)
	var game GameResponse
	if err := json.Unmarshal(created.Body.Bytes(), &game); err != nil || !game.OK {
		t.Fatalf("create: %v %s", err, created.Body.String())
	}
	g, ok := mgr.Get(game.ID)
	if !ok {
		t.Fatal("game not found")
	}
	g.mu.Lock()
	g.maybeStartAI()
	cancel := g.aiCancel
	g.mu.Unlock()

	if cancel != nil {
		cancel() // simulate a deadline/cancellation before the search finishes
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		st := getAIGameState(t, h, game.ID)
		if st != nil && len(st.Moves) > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("AI did not play a legal move after its search was cancelled")
}

func getAIGameState(t *testing.T, h http.Handler, id string) *GameState {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/state?gameId="+id, nil))
	var resp GameResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || !resp.OK || resp.State == nil {
		return nil
	}
	return resp.State
}

func waitForPlayerTurn(t *testing.T, h http.Handler, id string) {
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		st := getAIGameState(t, h, id)
		if st != nil && (len(st.LegalMoves) > 0 || st.Status != "playing") {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("player turn never became available for game %s", id)
}
