package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-satranc/internal/chess"
)

// TestSecurityRegression is the consolidated negative gate for the v2.1 auth
// and authorization findings (SEC-01..06, BE-01..12). Every subtest asserts a
// rejection: missing, expired, revoked, foreign or replayed credentials, empty
// host identities and duplicated requests. Each case failed against the
// pre-fix code and passes now.
func TestSecurityRegression(t *testing.T) {
	t.Run("missing_credentials", func(t *testing.T) {
		mgr := NewManagerWithConfig("internal", "")
		h := APIHandler(mgr)

		created := postJSON(t, h, "/api/tournaments", `{"name":"NoHost","durationMinutes":15,"baseSeconds":180,"maxPlayers":4,"isPublic":true,"hostId":"guest"}`)
		var arena ArenaResponse
		if err := json.Unmarshal(created.Body.Bytes(), &arena); err != nil || arena.OK || arena.ID != "" {
			t.Fatalf("anonymous tournament create succeeded: %v %s", err, created.Body.String())
		}

		roomRec := postJSON(t, h, "/api/room/create", `{"timeControl":"unlimited","side":"white"}`)
		room := decodeRoomResponse(t, roomRec)
		action := postJSON(t, h, "/api/room/action", `{"roomId":"`+room.RoomID+`","clientId":"`+room.ClientID+`","action":"resign"}`)
		if action.Code != http.StatusForbidden {
			t.Fatalf("ID-only room action = %d %s, want 403", action.Code, action.Body.String())
		}

		seat := postJSON(t, h, "/api/arena/seat", `{"arenaId":"a","roomId":"r","playerId":"p"}`)
		if seat.Code != http.StatusForbidden {
			t.Fatalf("anonymous arena seat = %d %s, want 403", seat.Code, seat.Body.String())
		}
	})

	t.Run("expired_credential", func(t *testing.T) {
		mgr := NewManagerWithConfig("internal", "")
		h := APIHandler(mgr)
		token := issueHostSession(t, mgr, "expired-user")
		created := createTournamentWithToken(t, h, token)
		if !created.OK || created.ID == "" {
			t.Fatalf("create: %+v", created)
		}
		path := "/api/tournaments/" + created.ID + "/settings"
		if fresh := postJSON(t, h, path, `{"name":"Fresh","sessionToken":"`+token+`"}`); fresh.Code != http.StatusOK {
			t.Fatalf("fresh token = %d %s", fresh.Code, fresh.Body.String())
		}

		sess, found := mgr.Sessions().Validate(token)
		if !found {
			t.Fatal("fresh token was not valid")
		}
		sess.ExpiresAt = time.Now().Add(-time.Minute)
		mgr.Sessions().local[token] = sess

		expired := postJSON(t, h, path, `{"name":"Expired","sessionToken":"`+token+`"}`)
		if expired.Code != http.StatusForbidden {
			t.Fatalf("expired token = %d %s, want 403", expired.Code, expired.Body.String())
		}
		if strings.Contains(expired.Body.String(), "Expired") {
			t.Fatalf("expired token mutated settings: %s", expired.Body.String())
		}
	})

	t.Run("revoked_and_replayed_credential", func(t *testing.T) {
		mgr := NewManagerWithConfig("internal", "")
		h := APIHandler(mgr)
		token := issueHostSession(t, mgr, "revoked-user")
		created := createTournamentWithToken(t, h, token)
		if !created.OK || created.ID == "" {
			t.Fatalf("create: %+v", created)
		}
		path := "/api/tournaments/" + created.ID + "/settings"
		if first := postJSON(t, h, path, `{"name":"First","sessionToken":"`+token+`"}`); first.Code != http.StatusOK {
			t.Fatalf("first use = %d %s", first.Code, first.Body.String())
		}
		mgr.Sessions().Revoke(token)
		for i := 0; i < 2; i++ {
			replay := postJSON(t, h, path, `{"name":"Replay","sessionToken":"`+token+`"}`)
			if replay.Code != http.StatusForbidden {
				t.Fatalf("replay %d = %d %s, want 403", i, replay.Code, replay.Body.String())
			}
			if strings.Contains(replay.Body.String(), "Replay") {
				t.Fatalf("replayed token mutated settings: %s", replay.Body.String())
			}
		}
	})

	t.Run("foreign_credential", func(t *testing.T) {
		mgr := NewManagerWithConfig("internal", "")
		h := APIHandler(mgr)
		hostToken := issueHostSession(t, mgr, "host-user")
		foreignToken := issueHostSession(t, mgr, "attacker-user")
		created := createTournamentWithToken(t, h, hostToken)
		if !created.OK || created.ID == "" {
			t.Fatalf("create: %+v", created)
		}

		settings := postJSON(t, h, "/api/tournaments/"+created.ID+"/settings",
			`{"name":"Taken","sessionToken":"`+foreignToken+`"}`)
		if settings.Code != http.StatusForbidden {
			t.Fatalf("foreign settings = %d %s, want 403", settings.Code, settings.Body.String())
		}
		if strings.Contains(settings.Body.String(), "Taken") {
			t.Fatalf("foreign settings mutation succeeded: %s", settings.Body.String())
		}

		// A seat token issued for one room cannot authorize an action in another.
		roomA := decodeRoomResponse(t, postJSON(t, h, "/api/room/create", `{"timeControl":"unlimited","side":"white"}`))
		roomB := decodeRoomResponse(t, postJSON(t, h, "/api/room/create", `{"timeControl":"unlimited","side":"white"}`))
		cross := postJSON(t, h, "/api/room/action",
			`{"roomId":"`+roomB.RoomID+`","clientId":"`+roomA.SeatToken+`","action":"resign"}`)
		if cross.Code != http.StatusForbidden {
			t.Fatalf("cross-room action = %d %s, want 403", cross.Code, cross.Body.String())
		}
	})

	t.Run("empty_host_identity", func(t *testing.T) {
		mgr := NewManagerWithConfig("internal", "")
		h := APIHandler(mgr)
		created := postJSON(t, h, "/api/tournaments",
			`{"name":"Empty","durationMinutes":15,"baseSeconds":180,"maxPlayers":4,"isPublic":true,"hostId":""}`)
		var arena ArenaResponse
		if err := json.Unmarshal(created.Body.Bytes(), &arena); err != nil || arena.OK || arena.ID != "" {
			t.Fatalf("empty host create succeeded: %v %s", err, created.Body.String())
		}
		hosted := createTournamentWithToken(t, h, issueHostSession(t, mgr, "real-host"))
		if !hosted.OK || hosted.ID == "" {
			t.Fatalf("hosted create: %+v", hosted)
		}
		settings := postJSON(t, h, "/api/tournaments/"+hosted.ID+"/settings", `{"name":"Empty","hostId":""}`)
		if settings.Code != http.StatusForbidden {
			t.Fatalf("empty host settings = %d %s, want 403", settings.Code, settings.Body.String())
		}
	})

	t.Run("duplicate_requests", func(t *testing.T) {
		mgr := NewManagerWithConfig("internal", "")
		h := APIHandler(mgr)
		body := `{"clientId":"same-player","variant":"standard","timeControl":"3+0"}`
		first := postJSON(t, h, "/api/matchmaking/join", body)
		if first.Code != http.StatusOK || !strings.Contains(first.Body.String(), `"queued":true`) {
			t.Fatalf("first join = %d %s", first.Code, first.Body.String())
		}
		second := postJSON(t, h, "/api/matchmaking/join", body)
		if second.Code != http.StatusBadRequest || strings.Contains(second.Body.String(), `"queued":true`) {
			t.Fatalf("duplicate join was accepted: %d %s", second.Code, second.Body.String())
		}
		if got := mgr.Matchmaking().queue.Len(); got != 1 {
			t.Fatalf("duplicate request overwrote the queue entry: len = %d, want 1", got)
		}
	})

	t.Run("no_credentials_in_public_projection", func(t *testing.T) {
		mgr := NewManagerWithConfig("internal", "")
		h := APIHandler(mgr)
		token := issueHostSession(t, mgr, "leak-host")
		created := createTournamentWithToken(t, h, token)
		if !created.OK || created.HostKey == "" {
			t.Fatalf("create: %+v", created)
		}
		stateRec := httptest.NewRecorder()
		h.ServeHTTP(stateRec, httptest.NewRequest(http.MethodGet, "/api/arena/state?id="+created.ID, nil))
		state := stateRec.Body.String()
		if strings.Contains(state, created.HostKey) || strings.Contains(state, `"hostId"`) || strings.Contains(state, `"hostKey"`) {
			t.Fatalf("public arena state leaks host credentials: %s", state)
		}

		host := decodeRoomResponse(t, postJSON(t, h, "/api/room/create", `{"timeControl":"unlimited","side":"white"}`))
		guest := decodeRoomResponse(t, postJSON(t, h, "/api/room/join", `{"roomId":"`+host.RoomID+`"}`))
		if guest.SeatToken != "" {
			viewRec := httptest.NewRecorder()
			h.ServeHTTP(viewRec, httptest.NewRequest(http.MethodGet,
				"/api/room/state?roomId="+host.RoomID+"&clientId="+host.SeatToken, nil))
			if strings.Contains(viewRec.Body.String(), guest.SeatToken) {
				t.Fatalf("host view leaks guest seat token: %s", viewRec.Body.String())
			}
		}
	})

	t.Run("no_private_state_in_public_projection", func(t *testing.T) {
		mgr := NewManagerWithConfig("internal", "")
		room, hostID := mgr.Rooms().CreateWithVisibility(
			Settings{TimeControl: "3+0", BaseSeconds: 180}, chess.White, false)
		_, _ = mgr.Rooms().Join(room.ID, "")
		_ = mgr.Rooms().Start(room.ID, hostID)
		hostState, err := mgr.Rooms().Snapshot(room.ID, hostID)
		if err != nil || hostState == nil || len(hostState.Game.LegalMoves) == 0 {
			t.Fatalf("host view missing private moves: %v", err)
		}
		viewer, _, err := mgr.Rooms().RegisterSpectator(room.ID)
		if err != nil {
			t.Fatal(err)
		}
		spectatorState, err := mgr.Rooms().Snapshot(room.ID, viewer)
		if err != nil || spectatorState == nil || len(spectatorState.Game.LegalMoves) != 0 {
			t.Fatalf("spectator received private moves: %v", err)
		}
	})
}
