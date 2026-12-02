package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAuditRushAccountAndGuestOwnershipIsolation(t *testing.T) {
	srv, mgr, store := authServer(t, t.TempDir())
	defer srv.Close()
	defer store.Close()
	h := srv.Config.Handler
	register := authRequest(t, h, "/api/auth/register", `{"username":"rush-owner","password":"password123"}`)
	accountToken := authToken(t, register)
	var account AuthResponse
	_ = json.Unmarshal(register.Body.Bytes(), &account)
	startAccount := postMatchJSON(t, h, "/api/rush/start", `{"mode":"rush","durationSec":180,"clientId":"guest"}`, accountToken)
	if startAccount.Code != http.StatusOK {
		t.Fatalf("account start: %d %s", startAccount.Code, startAccount.Body.String())
	}
	var started RushResponse
	_ = json.Unmarshal(startAccount.Body.Bytes(), &started)
	owned, found := mgr.Rush().Get(started.SessionID)
	if !found || owned.OwnerID != account.User.ID {
		t.Fatalf("account run owner = %+v, want %s", owned, account.User.ID)
	}

	guestStart := postJSON(t, h, "/api/rush/start", `{"mode":"rush","durationSec":180,"clientId":"guest"}`)
	var guest RushResponse
	_ = json.Unmarshal(guestStart.Body.Bytes(), &guest)
	guestOwned, _ := mgr.Rush().Get(guest.SessionID)
	if guestOwned.OwnerID == account.User.ID || guestOwned.OwnerID == "guest:guest" || guestOwned.OwnerID == "" {
		t.Fatalf("guest was not independently identified: %+v", guestOwned)
	}

	anonymousState := httptest.NewRecorder()
	h.ServeHTTP(anonymousState, httptest.NewRequest(http.MethodGet, "/api/rush/state?sessionId="+started.SessionID, nil))
	if anonymousState.Code != http.StatusForbidden {
		t.Fatalf("anonymous state = %d %s, want 403", anonymousState.Code, anonymousState.Body.String())
	}
	foreignEvent := postMatchJSON(t, h, "/api/rush/event", fmt.Sprintf(`{"sessionId":%q,"eventId":"foreign","puzzleId":"tk01","outcome":"failed","fen":"6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1","from":"a1","to":"a2"}`, started.SessionID), guestOwnedOwnerToken(t, guestStart))
	if foreignEvent.Code != http.StatusForbidden {
		t.Fatalf("foreign event = %d %s, want 403", foreignEvent.Code, foreignEvent.Body.String())
	}
	foreignFinish := postMatchJSON(t, h, "/api/rush/finish", fmt.Sprintf(`{"sessionId":%q}`, started.SessionID), guestOwnedOwnerToken(t, guestStart))
	if foreignFinish.Code != http.StatusForbidden {
		t.Fatalf("foreign finish = %d %s, want 403", foreignFinish.Code, foreignFinish.Body.String())
	}
	current, _ := mgr.Rush().Get(started.SessionID)
	if current.Status != "active" || len(current.Events) != 0 {
		t.Fatalf("unauthorized calls mutated account run: %+v", current)
	}
}

func guestOwnedOwnerToken(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	return authToken(t, rec)
}
