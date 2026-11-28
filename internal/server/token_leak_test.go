package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestArenaPairingEventDoesNotLeakTokens(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	token := issueHostSession(t, mgr, "host")
	created := postJSON(t, h, "/api/tournaments", `{"name":"NoLeak","durationMinutes":15,"baseSeconds":180,"maxPlayers":4,"isPublic":true,"playerId":"host","playerName":"Host","sessionToken":"`+token+`"}`)
	var resp ArenaResponse
	if err := json.Unmarshal(created.Body.Bytes(), &resp); err != nil || !resp.OK {
		t.Fatalf("create: %v %s", err, created.Body.String())
	}
	events, cancel := mgr.Transport().Subscribe("arena:" + resp.ID)
	defer cancel()
	for _, id := range []string{"p1", "p2", "p3"} {
		rec := postJSON(t, h, "/api/arena/join", `{"code":"`+resp.Code+`","playerId":"`+id+`","playerName":"`+id+`"}`)
		var joined ArenaResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &joined); err != nil || !joined.OK {
			t.Fatalf("join %s: %v %s", id, err, rec.Body.String())
		}
	}
	deadline := time.After(2 * time.Second)
	for {
		select {
		case ev := <-events:
			if ev.Type != "arena_pairing" {
				continue
			}
			data := string(ev.Data)
			if strings.Contains(data, "token") || strings.Contains(data, "clients") {
				t.Fatalf("pairing payload leaks credentials: %s", data)
			}
			var payload map[string]any
			if err := json.Unmarshal(ev.Data, &payload); err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"arenaId", "roomId", "white", "black"} {
				if _, ok := payload[key]; !ok {
					t.Fatalf("pairing payload missing %s: %s", key, data)
				}
			}
			return
		case <-deadline:
			t.Fatal("arena_pairing event not observed")
		}
	}
}

func TestAblyTokenEndpointRejectsQueryKey(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/ably-token?clientId=c&key=app.id:secret", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "secret") {
		t.Fatalf("error echoed key: %s", rec.Body.String())
	}

	mgr2 := NewManagerWithConfig("ably", "app.server:serversecret")
	h2 := APIHandler(mgr2)
	rec2 := httptest.NewRecorder()
	h2.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/api/ably-token?clientId=c&key=app.attacker:attackerkey", nil))
	if rec2.Code != http.StatusOK {
		t.Fatalf("configured key status = %d; %s", rec2.Code, rec2.Body.String())
	}
	if strings.Contains(rec2.Body.String(), "attacker") {
		t.Fatalf("server-key endpoint used client-supplied key: %s", rec2.Body.String())
	}
}
