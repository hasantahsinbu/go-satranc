package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// issueHostSession installs an in-memory session manager (test managers have no
// store) and returns a valid session token for the given user.
func issueHostSession(t *testing.T, mgr *Manager, userID string) string {
	t.Helper()
	if mgr.Sessions() == nil {
		mgr.SetSessionManager(NewSessionManager(nil))
	}
	sess, err := mgr.Sessions().Issue(userID, "")
	if err != nil {
		t.Fatal(err)
	}
	return sess.Token
}

func createTournamentWithToken(t *testing.T, h http.Handler, token string) ArenaResponse {
	t.Helper()
	body := `{"name":"Auth","durationMinutes":15,"baseSeconds":180,"maxPlayers":4,"isPublic":true,"playerId":"host","playerName":"Host","hostId":"host"`
	if token != "" {
		body += `,"sessionToken":"` + token + `"`
	}
	body += `}`
	rec := postJSON(t, h, "/api/tournaments", body)
	var resp ArenaResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode create: %v (%s)", err, rec.Body.String())
	}
	return resp
}

func TestTournamentHostAuthorization(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	hostToken := issueHostSession(t, mgr, "host-user")
	foreignToken := issueHostSession(t, mgr, "attacker-user")

	created := createTournamentWithToken(t, h, hostToken)
	if created.ID == "" || created.HostKey == "" {
		t.Fatalf("create did not issue host credential: %+v", created)
	}
	id := created.ID
	hostKey := created.HostKey

	// Public state must not expose a credential usable for host actions.
	stateRec := httptest.NewRecorder()
	h.ServeHTTP(stateRec, httptest.NewRequest(http.MethodGet, "/api/arena/state?id="+id, nil))
	stateBody := stateRec.Body.String()
	if strings.Contains(stateBody, `"hostId"`) || strings.Contains(stateBody, "hostKey") || strings.Contains(stateBody, hostKey) {
		t.Fatalf("public arena state leaks host credential: %s", stateBody)
	}

	tests := []struct {
		name   string
		path   string
		body   string
		status int
		ok     bool
	}{
		{"start missing token", "/api/tournaments/" + id + "/start", `{"action":"start"}`, http.StatusForbidden, false},
		{"start disclosed hostId", "/api/tournaments/" + id + "/start", `{"hostId":"host-user"}`, http.StatusForbidden, false},
		{"start forged token", "/api/tournaments/" + id + "/start", `{"sessionToken":"forged"}`, http.StatusForbidden, false},
		{"start foreign token", "/api/tournaments/" + id + "/start", `{"sessionToken":"` + foreignToken + `"}`, http.StatusForbidden, false},
		{"start server host key", "/api/tournaments/" + id + "/start", `{"hostKey":"` + hostKey + `"}`, http.StatusOK, true},
		{"settings missing token", "/api/tournaments/" + id + "/settings", `{"name":"Renamed"}`, http.StatusForbidden, false},
		{"settings foreign token", "/api/tournaments/" + id + "/settings", `{"name":"Renamed","sessionToken":"` + foreignToken + `"}`, http.StatusForbidden, false},
		{"settings host token", "/api/tournaments/" + id + "/settings", `{"name":"Renamed","sessionToken":"` + hostToken + `"}`, http.StatusOK, true},
		{"settings host key", "/api/tournaments/" + id + "/settings", `{"name":"Renamed Again","hostKey":"` + hostKey + `"}`, http.StatusOK, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := postJSON(t, h, tc.path, tc.body)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d; body %s", rec.Code, tc.status, rec.Body.String())
			}
			var got ArenaResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.OK != tc.ok {
				t.Fatalf("ok = %v, want %v; body %s", got.OK, tc.ok, rec.Body.String())
			}
		})
	}
}

func TestTournamentCreateRejectsUnauthenticatedHost(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	for name, token := range map[string]string{"missing": "", "forged": "not-a-session"} {
		t.Run(name, func(t *testing.T) {
			resp := createTournamentWithToken(t, h, token)
			if resp.OK || resp.ID != "" {
				t.Fatalf("unauthenticated create succeeded: %+v", resp)
			}
		})
	}
}
