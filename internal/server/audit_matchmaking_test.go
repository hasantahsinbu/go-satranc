package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func postMatchJSON(t *testing.T, h http.Handler, path, body, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeMatchResponse(t *testing.T, rec *httptest.ResponseRecorder) MatchmakingResponse {
	t.Helper()
	var out MatchmakingResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAuditMatchmakingCookieIdentityAndIdempotentDelivery(t *testing.T) {
	srv, mgr, store := authServer(t, t.TempDir())
	defer srv.Close()
	defer store.Close()
	h := srv.Config.Handler
	register := func(username string) (string, string) {
		rec := authRequest(t, h, "/api/auth/register", `{"username":"`+username+`","password":"password123"}`)
		var auth AuthResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &auth); err != nil {
			t.Fatal(err)
		}
		return auth.User.ID, authToken(t, rec)
	}
	alice, aliceToken := register("mm-alice")
	bob, bobToken := register("mm-bob")
	for _, tc := range []struct{ id, token string }{{alice, aliceToken}, {bob, bobToken}} {
		rec := postMatchJSON(t, h, "/api/matchmaking/join", `{"clientId":"public-display-id","variant":"standard","timeControl":"3+0"}`, tc.token)
		if rec.Code != http.StatusOK {
			t.Fatalf("cookie join: %d %s", rec.Code, rec.Body.String())
		}
	}
	firstRec := postMatchJSON(t, h, "/api/matchmaking/poll", `{"clientId":"attacker-controlled"}`, aliceToken)
	first := decodeMatchResponse(t, firstRec)
	if first.Match == nil || first.Match.PlayerID != alice || first.Match.OpponentID != bob {
		t.Fatalf("cookie identity was not used: %+v", first.Match)
	}
	replayed := decodeMatchResponse(t, postMatchJSON(t, h, "/api/matchmaking/poll", `{}`, aliceToken))
	if replayed.Match == nil || *replayed.Match != *first.Match {
		t.Fatalf("response-loss retry lost/changed match: %+v", replayed.Match)
	}
	second := decodeMatchResponse(t, postMatchJSON(t, h, "/api/matchmaking/poll", `{}`, bobToken))
	if second.Match == nil || second.Match.PlayerID != bob || second.Match.OpponentID != alice {
		t.Fatalf("opponent delivery mismatch: %+v", second.Match)
	}
	anonymous := postMatchJSON(t, h, "/api/matchmaking/poll", `{"clientId":"`+alice+`"}`, "")
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("public ID could poll a private delivery: %d %s", anonymous.Code, anonymous.Body.String())
	}
	if mgr.MatchQueue().Len() != 0 {
		t.Fatalf("paired players remained queued: %d", mgr.MatchQueue().Len())
	}
}

func TestAuditMatchmakingGuestCredentialAndLeaveInvalidatesPair(t *testing.T) {
	srv, _, store := authServer(t, t.TempDir())
	defer srv.Close()
	defer store.Close()
	h := srv.Config.Handler
	joinA := postMatchJSON(t, h, "/api/matchmaking/join", `{"clientId":"guest-a","variant":"standard","timeControl":"3+0"}`, "")
	if joinA.Code != http.StatusOK {
		t.Fatalf("guest join: %d %s", joinA.Code, joinA.Body.String())
	}
	tokenA := authToken(t, joinA)
	if rec := postMatchJSON(t, h, "/api/matchmaking/poll", `{"clientId":"guest-a"}`, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous guest poll = %d, want 401", rec.Code)
	}
	joinB := postMatchJSON(t, h, "/api/matchmaking/join", `{"clientId":"guest-b","variant":"standard","timeControl":"3+0"}`, "")
	tokenB := authToken(t, joinB)
	matchB := decodeMatchResponse(t, postMatchJSON(t, h, "/api/matchmaking/poll", `{}`, tokenB))
	if matchB.Match == nil || matchB.Match.PlayerID == "guest-b" || matchB.Match.OpponentID == "" {
		t.Fatalf("guest did not receive a server-generated pairing identity: %+v", matchB.Match)
	}
	if rec := postMatchJSON(t, h, "/api/matchmaking/leave", `{}`, tokenB); rec.Code != http.StatusOK {
		t.Fatalf("leave: %d %s", rec.Code, rec.Body.String())
	}
	afterLeave := decodeMatchResponse(t, postMatchJSON(t, h, "/api/matchmaking/poll", `{}`, tokenA))
	if afterLeave.Match != nil {
		t.Fatalf("opponent received stale match after leave: %+v", afterLeave.Match)
	}
}

func TestAuditMatchmakingDeliveryExpiry(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	service := mgr.Matchmaking()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	for _, id := range []string{"a", "b"} {
		req := httptest.NewRequest(http.MethodPost, "/api/matchmaking/join", nil)
		if _, err := service.join(mgr, req, MatchmakingRequest{ClientID: id, Variant: "standard", TimeControl: "3+0"}); err != nil {
			t.Fatal(err)
		}
	}
	first := service.poll("a")
	if first == nil || service.poll("a") == nil {
		t.Fatal("match was not recoverable before expiry")
	}
	now = now.Add(matchmakingDeliveryTTL)
	if got := service.poll("a"); got != nil {
		t.Fatalf("expired delivery returned: %+v", got)
	}
	service.mu.Lock()
	remaining := len(service.delivered)
	service.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("expired deliveries leaked: %d", remaining)
	}
}
