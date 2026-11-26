package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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
