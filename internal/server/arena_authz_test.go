package server

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestTournamentHostAuthorization(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	created := postJSON(t, h, "/api/tournaments", `{"name":"Auth","durationMinutes":15,"baseSeconds":180,"maxPlayers":4,"isPublic":true,"playerId":"host","playerName":"Host","hostId":"host"}`)
	var resp ArenaResponse
	if err := json.Unmarshal(created.Body.Bytes(), &resp); err != nil || !resp.OK || resp.ID == "" {
		t.Fatalf("create tournament: %v %s", err, created.Body.String())
	}
	id := resp.ID

	tests := []struct {
		name   string
		path   string
		body   string
		status int
		ok     bool
	}{
		{"start missing host", "/api/tournaments/" + id + "/start", `{"action":"start"}`, http.StatusForbidden, false},
		{"start foreign host", "/api/tournaments/" + id + "/start", `{"action":"start","hostId":"attacker"}`, http.StatusForbidden, false},
		{"start real host", "/api/tournaments/" + id + "/start", `{"action":"start","hostId":"host"}`, http.StatusOK, true},
		{"settings missing host", "/api/tournaments/" + id + "/settings", `{"name":"Renamed"}`, http.StatusForbidden, false},
		{"settings foreign host", "/api/tournaments/" + id + "/settings", `{"name":"Renamed","hostId":"attacker"}`, http.StatusForbidden, false},
		{"settings real host", "/api/tournaments/" + id + "/settings", `{"name":"Renamed","hostId":"host"}`, http.StatusOK, true},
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
