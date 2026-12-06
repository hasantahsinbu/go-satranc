package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

func TestBotPersonaCatalogAndValidation(t *testing.T) {
	rec := httptest.NewRecorder()
	APIHandler(newTestManager()).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/personas", nil))
	var response struct {
		OK       bool         `json:"ok"`
		Personas []BotPersona `json:"personas"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil || !response.OK || len(response.Personas) != 4 {
		t.Fatalf("persona catalog: %v %s", err, rec.Body.String())
	}
	want := []string{"Balanced Engine", "Aggressive Tactician", "Positional Master", "Human Club Player"}
	for i, persona := range response.Personas {
		if persona.Name != want[i] || persona.ID == "" || persona.Description == "" {
			t.Fatalf("invalid persona metadata: %+v", persona)
		}
	}
	for _, alias := range []string{"balanced_engine", "Aggressive Tactician", "positional-master", "human"} {
		if _, ok := normalizePersonaID(alias); !ok {
			t.Fatalf("valid persona alias rejected: %s", alias)
		}
	}
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/new", strings.NewReader(`{"timeControl":"casual","persona":"not-real"}`))
	APIHandler(newTestManager()).ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid persona status = %d: %s", rec.Code, rec.Body.String())
	}
}

func TestPersonaPersistenceDefaultsAndRematch(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)
	for _, persona := range []string{ai.PersonaBalanced, ai.PersonaAggressive, ai.PersonaPositional, ai.PersonaHumanClub} {
		g, id := mgr.Create(Settings{TimeControl: "casual", Difficulty: "5", Persona: persona})
		if g.Settings.Persona != persona || g.Settings.Difficulty != "5" {
			t.Fatalf("creation metadata not retained: %+v", g.Settings)
		}
		g.mu.Lock()
		g.reset(Settings{Difficulty: "7"})
		g.mu.Unlock()
		if g.Settings.Persona != persona || g.Settings.Difficulty != "7" {
			t.Fatalf("rematch did not inherit settings: %+v", g.Settings)
		}
		g.mu.Lock()
		recBytes, err := g.snapshotLocked()
		g.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		rec, found, err := store.GetGame(id)
		if err != nil || !found {
			t.Fatalf("game not persisted: %v %v", found, err)
		}
		rec.SnapshotJSON = string(recBytes)
		restored, err := restoreGameRecord(rec, store)
		if err != nil {
			t.Fatal(err)
		}
		if restored.Settings.Persona != persona || restored.level.Seed != g.level.Seed {
			t.Fatalf("recovery changed persona: %+v", restored.Settings)
		}
	}
	legacy := newGame("legacy", Settings{TimeControl: "casual", Difficulty: "5"})
	legacy.Settings.Persona = ""
	legacy.mu.Lock()
	snapshot, _ := legacy.snapshotLocked()
	legacy.mu.Unlock()
	initial := chess.NewGame()
	rec := storage.GameRecord{ID: "legacy", Variant: "standard", SnapshotJSON: string(snapshot)}
	var decoded gameSnapshot
	if err := json.Unmarshal(snapshot, &decoded); err != nil {
		t.Fatal(err)
	}
	decoded.Settings.Persona = ""
	decoded.InitialFEN = initial.FEN()
	raw, _ := json.Marshal(decoded)
	rec.SnapshotJSON = string(raw)
	restored, err := restoreGameRecord(rec, store)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Settings.Persona != ai.PersonaBalanced {
		t.Fatalf("legacy default = %s", restored.Settings.Persona)
	}
}

func TestHumanClubDelayCancelledByResetAndGameEnd(t *testing.T) {
	for _, terminal := range []bool{false, true} {
		g := newGame("human-cancel", Settings{TimeControl: "casual", Side: "black", Difficulty: "1", Persona: ai.PersonaHumanClub})
		g.mu.Lock()
		g.maybeStartAI()
		if terminal {
			g.finish(chess.Draw("test"))
		} else {
			g.reset(Settings{TimeControl: "casual", Side: "black", Difficulty: "1", Persona: ai.PersonaHumanClub})
		}
		g.mu.Unlock()
		time.Sleep(650 * time.Millisecond)
		g.mu.Lock()
		moves := len(g.history)
		g.mu.Unlock()
		if moves != 0 {
			t.Fatalf("cancelled delayed bot moved after terminal=%v", terminal)
		}
	}
}
