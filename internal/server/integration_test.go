package server

import (
	"encoding/json"
	"testing"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
)

func TestCrossFeatureChess960Arena(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	am := NewArenaManager(mgr.Transport(), mgr.Rooms())
	a, err := am.Create(ArenaRequest{
		Name: "960 Arena", DurationMinutes: 15, BaseSeconds: 180,
		MaxPlayers: 4, Variant: "chess960", IsPublic: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if a.Settings.Variant != "chess960" {
		t.Fatalf("arena variant not propagated: %q", a.Settings.Variant)
	}
	room, _ := mgr.Rooms().CreateWithVisibility(a.Settings, chess.White, false)
	if room.Settings.Variant != "chess960" {
		t.Fatal("chess960 room settings lost")
	}
}

func TestCrossFeaturePuzzlesRemainStandard(t *testing.T) {
	for _, p := range ai.Puzzles {
		pos, err := chess.FromFEN(p.FEN)
		if err != nil {
			t.Fatalf("%s: %v", p.ID, err)
		}
		if pos.Variant != "" {
			t.Fatalf("puzzle %s is not a standard position: %q", p.ID, pos.Variant)
		}
	}
}

func TestCrossFeatureEditorToChess960Game(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	pos := chess.Chess960StartPosition(100)
	fen := pos.FEN()
	body := `{"fen":"` + fen + `","variant":"chess960","baseSeconds":180,"side":"white","difficulty":"easy"}`
	rec := postJSON(t, h, "/api/editor/start-from-fen", body)
	var resp StartFromFENResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK || resp.State == nil || resp.State.Variant != "chess960" {
		t.Fatalf("editor->game failed: %+v", resp)
	}
}
