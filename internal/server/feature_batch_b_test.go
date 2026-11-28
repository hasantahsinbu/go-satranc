package server

import (
	"encoding/json"
	"testing"
	"time"
)

func TestAnalyzeEndpoint(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	rec := postJSON(t, h, "/api/analyze", `{"moves":["e2e4","e7e5","g1f3"],"variant":"standard","budgetMs":5}`)
	var resp AnalyzeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK || len(resp.Plies) != 3 {
		t.Fatalf("bad analyze response: %+v (body %s)", resp, rec.Body.String())
	}
	if resp.Plies[0].SAN != "e4" || resp.Plies[1].SAN != "e5" {
		t.Fatalf("bad SAN: %+v", resp.Plies)
	}
	if resp.WhiteAccuracy < 0 || resp.WhiteAccuracy > 100 || resp.BlackAccuracy < 0 || resp.BlackAccuracy > 100 {
		t.Fatalf("bad accuracy: %f %f", resp.WhiteAccuracy, resp.BlackAccuracy)
	}
}

func TestAnalyzeRejectsIllegalMove(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	rec := postJSON(t, h, "/api/analyze", `{"moves":["e2e5"]}`)
	if rec.Code != 400 {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestTournamentCreateSettingsAndActions(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	token := issueHostSession(t, mgr, "host")
	body := `{"name":"Grand Prix","format":"round_robin","variant":"atomic","durationMinutes":30,"baseSeconds":180,"incSeconds":2,"maxPlayers":8,"isPublic":true,"allowBerserk":true,"password":"secret","playerId":"host","playerName":"Host","sessionToken":"` + token + `"}`
	rec := postJSON(t, h, "/api/tournaments", body)
	var resp ArenaResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK || resp.State == nil || resp.State.Format != "round_robin" || !resp.State.AllowBerserk || !resp.State.HasPassword {
		t.Fatalf("bad tournament: %+v", resp)
	}
	id := resp.ID
	rec = postJSON(t, h, "/api/tournaments/"+id+"/settings", `{"name":"Renamed","allowBerserk":false,"hostKey":"`+resp.HostKey+`","variant":"koth"}`)
	var updated ArenaResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	if !updated.OK || updated.State.Name != "Renamed" || updated.State.AllowBerserk || updated.State.Variant != "koth" {
		t.Fatalf("bad settings update: %+v", updated)
	}
	rec = postJSON(t, h, "/api/tournaments/"+id+"/start", `{"hostKey":"`+resp.HostKey+`"}`)
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK || resp.State.Status != "running" {
		t.Fatalf("start failed: %+v", resp)
	}
	rec = postJSON(t, h, "/api/tournaments/"+id+"/end", `{"hostKey":"`+resp.HostKey+`"}`)
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK || resp.State.Status != "finished" {
		t.Fatalf("end failed: %+v", resp)
	}
}

func TestTournamentPasswordJoin(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	token := issueHostSession(t, mgr, "host")
	rec := postJSON(t, h, "/api/tournaments", `{"name":"Pw","password":"secret","playerId":"host","sessionToken":"`+token+`","durationMinutes":15,"baseSeconds":180,"maxPlayers":4}`)
	var created ArenaResponse
	json.Unmarshal(rec.Body.Bytes(), &created)
	bad := postJSON(t, h, "/api/arena/join", `{"code":"`+created.Code+`","playerId":"p2","password":"wrong"}`)
	var br ArenaResponse
	json.Unmarshal(bad.Body.Bytes(), &br)
	if br.OK {
		t.Fatal("wrong password accepted")
	}
	good := postJSON(t, h, "/api/arena/join", `{"code":"`+created.Code+`","playerId":"p2","password":"secret"}`)
	json.Unmarshal(good.Body.Bytes(), &br)
	if !br.OK {
		t.Fatalf("correct password rejected: %s", good.Body.String())
	}
}

func TestBerserkEndpoint(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	g, id := mgr.Create(Settings{BaseSeconds: 180, TimeControl: "3+0", Difficulty: "easy"})
	_ = g
	rec := postJSON(t, h, "/api/games/"+id+"/berserk", `{"color":"w"}`)
	var resp SuccessResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK {
		t.Fatalf("berserk failed: %s", rec.Body.String())
	}
	g.mu.Lock()
	used := g.berserkWhite
	rem := g.clock.Remaining[0]
	g.mu.Unlock()
	if !used || rem < 90*1e9 {
		t.Fatalf("berserk did not halve clock: used=%v rem=%v", used, rem)
	}
	rec = postJSON(t, h, "/api/games/"+id+"/berserk", `{"color":"w"}`)
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.OK {
		t.Fatal("berserk allowed twice")
	}
}

func TestBestOfSeriesState(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	rec := postJSON(t, h, "/api/room/create", `{"side":"white","timeControl":"3+0","baseSeconds":180,"isPublic":false,"bestOf":3}`)
	var rr RoomResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &rr); err != nil {
		t.Fatal(err)
	}
	if !rr.OK || rr.State == nil {
		t.Fatalf("room create failed: %s", rec.Body.String())
	}
	st, _ := mgr.Rooms().Snapshot(rr.RoomID, rr.ClientID)
	if st.Game.Series == nil || st.Game.Series.BestOf != 3 || st.Game.Series.Target != 2 {
		t.Fatalf("missing series state: %+v", st.Game.Series)
	}
}

func TestBerserkOnlyAffectsClaimingSideIncrement(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	g, id := mgr.Create(Settings{BaseSeconds: 180, IncrementSeconds: 2, TimeControl: "3+2", Difficulty: "easy"})
	rec := postJSON(t, h, "/api/games/"+id+"/berserk", `{"color":"w"}`)
	var resp SuccessResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || !resp.OK {
		t.Fatalf("berserk failed: %v %s", err, rec.Body.String())
	}
	g.mu.Lock()
	whiteInc, blackInc := g.clock.Increments[0], g.clock.Increments[1]
	g.mu.Unlock()
	if whiteInc != 0 || blackInc != 2*time.Second {
		t.Fatalf("berserk increments: white=%v black=%v", whiteInc, blackInc)
	}
}
