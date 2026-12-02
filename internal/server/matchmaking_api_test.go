package server

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestMatchmakingRejectsInvalidTokenAndDuplicateIdentity(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	mgr.SetSessionManager(NewSessionManager(nil))
	h := APIHandler(mgr)
	bad := postJSON(t, h, "/api/matchmaking/join", `{"clientId":"alice","token":"forged","variant":"standard","timeControl":"3+0"}`)
	if bad.Code != http.StatusUnauthorized {
		t.Fatalf("invalid token join = %d %s, want 401", bad.Code, bad.Body.String())
	}
	first := postJSON(t, h, "/api/matchmaking/join", `{"clientId":"alice","variant":"standard","timeControl":"3+0"}`)
	if first.Code != http.StatusOK {
		t.Fatalf("first join = %d %s", first.Code, first.Body.String())
	}
	token := authToken(t, first)
	dup := postJSON(t, h, "/api/matchmaking/join", `{"clientId":"different-display-id","token":"`+token+`","variant":"standard","timeControl":"5+0"}`)
	if dup.Code != http.StatusBadRequest {
		t.Fatalf("duplicate join = %d %s, want 400", dup.Code, dup.Body.String())
	}
}

func TestMatchmakingAPIJoinsAndPairsPlayers(t *testing.T) {
	srv, mgr, store := authServer(t, t.TempDir())
	defer srv.Close()
	defer store.Close()
	h := srv.Config.Handler

	reg := authRequest(t, h, "/api/auth/register", `{"username":"mmuser","password":"password123"}`)
	var auth AuthResponse
	if err := json.Unmarshal(reg.Body.Bytes(), &auth); err != nil {
		t.Fatal(err)
	}
	join := func(id, token string) MatchmakingResponse {
		body := `{"clientId":"` + id + `","token":"` + token + `","variant":"standard","timeControl":"3+0"}`
		rec := authRequest(t, h, "/api/matchmaking/join", body)
		if rec.Code != 200 {
			t.Fatalf("join %s status %d: %s", id, rec.Code, rec.Body.String())
		}
		var out MatchmakingResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if !out.OK || !out.Queued {
			t.Fatalf("bad join response: %+v", out)
		}
		return out
	}
	guestJoin := authRequest(t, h, "/api/matchmaking/join", `{"clientId":"guest-a","variant":"standard","timeControl":"3+0"}`)
	if guestJoin.Code != http.StatusOK {
		t.Fatalf("guest join status %d: %s", guestJoin.Code, guestJoin.Body.String())
	}
	guestToken := authToken(t, guestJoin)
	join(auth.User.ID, authToken(t, reg))

	poll := func(id, token string) MatchmakingResponse {
		rec := authRequest(t, h, "/api/matchmaking/poll", `{"clientId":"`+id+`","token":"`+token+`"}`)
		if rec.Code != 200 {
			t.Fatalf("poll %s status %d: %s", id, rec.Code, rec.Body.String())
		}
		var out MatchmakingResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	first := poll("guest-a", guestToken)
	second := poll(auth.User.ID, authToken(t, reg))
	if first.Match == nil || second.Match == nil {
		t.Fatalf("match not delivered to both: %+v / %+v", first, second)
	}
	if first.Match.OpponentID != auth.User.ID || second.Match.OpponentID != first.Match.PlayerID || first.Match.PlayerID == "guest-a" {
		t.Fatalf("wrong pairing or non-server guest identity: %+v / %+v", first.Match, second.Match)
	}
	if first.Match.Variant != "standard" || first.Match.TimeControl != "3+0" {
		t.Fatalf("bad match pools: %+v", first.Match)
	}
	if mgr.MatchQueue().Len() != 0 {
		t.Fatalf("queue not drained: %d", mgr.MatchQueue().Len())
	}
	empty := authRequest(t, h, "/api/matchmaking/poll", `{"clientId":"nobody"}`)
	if empty.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous public-ID poll = %d, want 401", empty.Code)
	}
}

func TestMatchmakingAPILeaveCancelsSearch(t *testing.T) {
	srv, mgr, store := authServer(t, t.TempDir())
	defer srv.Close()
	defer store.Close()
	h := srv.Config.Handler
	joinBody := `{"clientId":"solo","variant":"koth","timeControl":"1+0"}`
	joined := authRequest(t, h, "/api/matchmaking/join", joinBody)
	if joined.Code != 200 {
		t.Fatalf("join status %d: %s", joined.Code, joined.Body.String())
	}
	token := authToken(t, joined)
	if mgr.MatchQueue().Len() != 1 {
		t.Fatalf("queue length %d", mgr.MatchQueue().Len())
	}
	if rec := authRequest(t, h, "/api/matchmaking/leave", `{"clientId":"solo","token":"`+token+`"}`); rec.Code != 200 {
		t.Fatalf("leave status %d", rec.Code)
	}
	if mgr.MatchQueue().Len() != 0 {
		t.Fatal("leave did not cancel search")
	}
}
