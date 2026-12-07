package server

import (
	"encoding/json"
	"net/http"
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

func TestCrossFeatureThreeCheckStartsGenuineGame(t *testing.T) {
	g := newGame("tc", Settings{Variant: "threecheck", BaseSeconds: 60})
	if !g.pos.IsThreeCheck() {
		t.Fatal("normal three-check start did not construct a three-check position")
	}
	if want := " +0+0"; len(g.pos.FEN()) < len(want) || g.pos.FEN()[len(g.pos.FEN())-len(want):] != want {
		t.Fatalf("three-check FEN missing counters: %s", g.pos.FEN())
	}
	if g.Settings.Variant != "threecheck" {
		t.Fatal("settings lost variant")
	}
}

func TestCrossFeatureThreeCheckViaAPI(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	rec := postJSON(t, h, "/api/new", `{"variant":"threecheck","baseSeconds":180,"side":"white","difficulty":"easy","timeControl":"3+0"}`)
	var resp GameResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK || resp.State == nil {
		t.Fatalf("new three-check game failed: %+v", resp)
	}
	if resp.State.Variant != "threecheck" || resp.State.WhiteChecks != 0 || resp.State.BlackChecks != 0 {
		t.Fatalf("bad three-check state: %+v", resp.State)
	}
	if len(resp.State.FEN) < 6 || resp.State.FEN[len(resp.State.FEN)-4:] != "+0+0" {
		t.Fatalf("three-check FEN missing counters: %s", resp.State.FEN)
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

func TestEditorStartFromFENBindsOwnerForMoves(t *testing.T) {
	srv, mgr, store := authServer(t, t.TempDir())
	defer store.Close()
	defer srv.Close()
	defer mgr.CancelAISearches()
	h := srv.Config.Handler
	body := `{"fen":"4k3/P7/8/8/8/8/8/4K3 w - - 0 1","variant":"standard","baseSeconds":180,"side":"white","difficulty":"easy"}`
	rec := postJSON(t, h, "/api/editor/start-from-fen", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("start status %d: %s", rec.Code, rec.Body.String())
	}
	var resp StartFromFENResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK || resp.GameID == "" {
		t.Fatalf("editor game was not created: %+v", resp)
	}
	move := `{"gameId":"` + resp.GameID + `","from":"a7","to":"a8","promo":"q"}`
	rec = postJSON(t, h, "/api/move", move)
	if rec.Code != http.StatusOK {
		t.Fatalf("editor game move status %d: %s", rec.Code, rec.Body.String())
	}
}
