package server

import (
	"encoding/json"
	"testing"

	"go-satranc/internal/storage"
)

func TestActiveGameSurvivesManagerRestart(t *testing.T) {
	dir := t.TempDir()
	st, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	mgr := NewManagerWithConfig("internal", "")
	mgr.SetStore(st)
	h := APIHandler(mgr)
	created := postJSON(t, h, "/api/new", `{"variant":"standard","baseSeconds":180,"incrementSeconds":0,"side":"white","difficulty":"easy","timeControl":"3+0"}`)
	var resp GameResponse
	if err := json.Unmarshal(created.Body.Bytes(), &resp); err != nil || !resp.OK {
		t.Fatalf("create: %v %s", err, created.Body.String())
	}
	id := resp.ID
	moved := postJSON(t, h, "/api/move", `{"gameId":"`+id+`","from":"e2","to":"e4"}`)
	var movedResp GameResponse
	if err := json.Unmarshal(moved.Body.Bytes(), &movedResp); err != nil || !movedResp.OK {
		t.Fatalf("move: %v %s", err, moved.Body.String())
	}

	restored := NewManagerWithConfig("internal", "")
	restored.SetStore(st)
	if err := restored.RestoreGames(); err != nil {
		t.Fatal(err)
	}
	g, ok := restored.Get(id)
	if !ok {
		t.Fatal("game not restored")
	}
	g.mu.Lock()
	plys := len(g.san)
	resultOver := g.result.Over
	g.mu.Unlock()
	if plys == 0 {
		t.Fatal("restored game lost its moves")
	}
	if resultOver {
		t.Fatal("restored active game marked finished")
	}
	events, err := st.GameEvents(id)
	if err != nil || len(events) == 0 {
		t.Fatalf("game events not persisted: %d %v", len(events), err)
	}
}
