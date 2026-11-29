package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go-satranc/internal/ai"
)

func TestPersonalities(t *testing.T) {
	list := Personalities()
	if len(list) != 6 {
		t.Fatalf("personality count = %d, want 6", len(list))
	}
	wantNames := map[string]bool{
		"Aggressive Gambiteer": true, "Solid Positional": true,
		"Tactical Hunter": true, "Endgame Specialist": true,
		"Fast Blitz": true, "Adaptive Rating-Based": true,
	}
	seenNames := map[string]bool{}
	depths, budgets, book, risk, tempo := map[int]bool{}, map[int64]bool{}, map[float64]bool{}, map[float64]bool{}, map[int]bool{}
	for _, p := range list {
		if !wantNames[p.Name] {
			t.Errorf("unexpected personality %q", p.Name)
		}
		if seenNames[p.Name] {
			t.Errorf("duplicate personality %q", p.Name)
		}
		seenNames[p.Name] = true
		depths[p.MaxDepth] = true
		budgets[p.TimeBudgetMS] = true
		book[p.BookBias] = true
		risk[p.Risk] = true
		tempo[p.TempoBonus] = true
		resolved := ResolvePersonality(p.Name)
		if resolved.Name != p.Name {
			t.Errorf("display name %q did not resolve: got %q", p.Name, resolved.Name)
		}
		if ResolvePersonality(p.Key).Name != p.Name {
			t.Errorf("key %q did not resolve to %q", p.Key, p.Name)
		}
	}
	for name := range wantNames {
		if !seenNames[name] {
			t.Errorf("missing personality %q", name)
		}
	}
	for label, distinct := range map[string]int{
		"max depth": len(depths), "time budget": len(budgets), "book bias": len(book),
		"risk": len(risk), "tempo": len(tempo),
	} {
		if distinct < 4 {
			t.Errorf("%s has only %d distinct values across six personalities", label, distinct)
		}
	}
	if got := ResolvePersonality("unknown-bot").Name; got != ai.Medium.Name {
		t.Fatalf("unknown personality fell back to %q, want %q", got, ai.Medium.Name)
	}
}

func TestPersonalitiesHTTPAndLegalMoves(t *testing.T) {
	h := APIHandler(NewManagerWithConfig("internal", ""))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/personalities", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var list PersonalitiesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || !list.OK || len(list.Personalities) != 6 {
		t.Fatalf("personalities: %v %s", err, rec.Body.String())
	}

	for _, key := range personalityKeys {
		t.Run(key, func(t *testing.T) {
			mgr := NewManagerWithConfig("internal", "")
			handler := APIHandler(mgr)
			body := `{"variant":"standard","timeControl":"unlimited","side":"black","difficulty":"` + key + `"}`
			created := postJSON(t, handler, "/api/new", body)
			var game GameResponse
			if err := json.Unmarshal(created.Body.Bytes(), &game); err != nil || !game.OK {
				t.Fatalf("create: %v %s", err, created.Body.String())
			}
			g, ok := mgr.Get(game.ID)
			if !ok || g.level.Name != ResolvePersonality(key).Name {
				t.Fatalf("personality not applied: %+v", g)
			}
			deadline := time.Now().Add(3 * time.Second)
			for time.Now().Before(deadline) {
				st := getAIGameState(t, handler, game.ID)
				if st != nil && len(st.Moves) > 0 {
					if st.Status != "playing" && st.Status != "white_won" && st.Status != "black_won" && st.Status != "draw" {
						t.Fatalf("unexpected status after legal reply: %s", st.Status)
					}
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
			t.Fatal("personality did not play a legal reply")
		})
	}
}
