package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func arenaAuditJoin(t *testing.T, h http.Handler, code, playerID, password, token string) *httptest.ResponseRecorder {
	t.Helper()
	body := fmt.Sprintf(`{"code":%q,"playerId":%q,"password":%q,"sessionToken":%q}`, code, playerID, password, token)
	rec := postJSON(t, h, "/api/arena/join", body)
	return rec
}

func TestAuditArenaRejoinCannotStealSeatOrDeletePlayer(t *testing.T) {
	mgr := newTestManager()
	sessions := NewSessionManager(nil)
	mgr.SetSessionManager(sessions)
	mgr.Rooms().SetSessionManager(sessions)
	arena, err := mgr.Arenas().Create(ArenaRequest{
		Name: "authz", DurationMinutes: 30, BaseSeconds: 180,
		MaxPlayers: 4, IsPublic: true, HostID: "host",
	})
	if err != nil {
		t.Fatal(err)
	}
	h := APIHandler(mgr)
	tokens := map[string]string{}
	for _, id := range []string{"p1", "p2", "p3", "p4"} {
		rec := arenaAuditJoin(t, h, arena.Code, id, "", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("first join %s: %d %s", id, rec.Code, rec.Body.String())
		}
		var response ArenaResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil || !response.OK || response.PlayerToken == "" {
			t.Fatalf("join %s did not issue first credential: %+v, %v", id, response, err)
		}
		tokens[id] = response.PlayerToken
	}

	var victimPair *arenaPairing
	mgr.Arenas().mu.RLock()
	for i := range arena.Pairings {
		pair := arena.Pairings[i]
		if pair.White == "p2" || pair.Black == "p2" {
			victimPair = pair
			break
		}
	}
	mgr.Arenas().mu.RUnlock()
	if victimPair == nil {
		t.Fatal("four-player fixture did not pair victim")
	}
	seat := func(playerID, token string) (int, string) {
		body := fmt.Sprintf(`{"arenaId":%q,"roomId":%q,"playerId":%q,"sessionToken":%q}`, arena.ID, victimPair.RoomID, playerID, token)
		rec := postJSON(t, h, "/api/arena/seat", body)
		return rec.Code, rec.Body.String()
	}
	status, body := seat("p2", tokens["p2"])
	if status != http.StatusOK || !strings.Contains(body, `"seatToken"`) {
		t.Fatalf("legitimate seat provisioning failed: %d %s", status, body)
	}
	var legitimate ArenaSeatResponse
	if err := json.Unmarshal([]byte(body), &legitimate); err != nil {
		t.Fatal(err)
	}

	attack := arenaAuditJoin(t, h, arena.Code, "p2", "", "")
	if attack.Code != http.StatusForbidden || strings.Contains(attack.Body.String(), tokens["p2"]) || strings.Contains(attack.Body.String(), legitimate.SeatToken) {
		t.Fatalf("anonymous rejoin disclosed authority: %d %s", attack.Code, attack.Body.String())
	}
	status, body = seat("p2", "")
	if status != http.StatusForbidden || strings.Contains(body, legitimate.SeatToken) {
		t.Fatalf("anonymous seat request succeeded: %d %s", status, body)
	}
	// The original credential remains valid and is not rotated by the attack.
	status, body = seat("p2", tokens["p2"])
	if status != http.StatusOK || !strings.Contains(body, legitimate.SeatToken) {
		t.Fatalf("attack rotated or invalidated the victim credential: %d %s", status, body)
	}

	leaveBody := fmt.Sprintf(`{"playerId":%q}`, "p2")
	anonymousLeave := postJSON(t, h, "/api/arenas/"+arena.ID+"/leave", leaveBody)
	if anonymousLeave.Code != http.StatusForbidden {
		t.Fatalf("anonymous leave = %d %s", anonymousLeave.Code, anonymousLeave.Body.String())
	}
	foreignLeave := postJSON(t, h, "/api/arenas/"+arena.ID+"/leave", fmt.Sprintf(`{"playerId":%q,"sessionToken":%q}`, "p2", tokens["p1"]))
	if foreignLeave.Code != http.StatusForbidden {
		t.Fatalf("foreign leave = %d %s", foreignLeave.Code, foreignLeave.Body.String())
	}
	mgr.Arenas().mu.RLock()
	_, stillPresent := arena.Players["p2"]
	mgr.Arenas().mu.RUnlock()
	if !stillPresent {
		t.Fatal("unauthorized leave removed the victim")
	}
}

func TestAuditArenaPasswordHostIDIsNotAnonymousBypass(t *testing.T) {
	mgr := newTestManager()
	mgr.SetSessionManager(NewSessionManager(nil))
	arena, err := mgr.Arenas().Create(ArenaRequest{
		Name: "private", DurationMinutes: 30, BaseSeconds: 180,
		MaxPlayers: 4, IsPublic: false, HostID: "host", Password: "correct",
	})
	if err != nil {
		t.Fatal(err)
	}
	h := APIHandler(mgr)
	rec := arenaAuditJoin(t, h, arena.Code, "host", "wrong", "")
	if rec.Code == http.StatusOK {
		t.Fatalf("public host ID bypassed password and issued authority: %s", rec.Body.String())
	}
	first := arenaAuditJoin(t, h, arena.Code, "player", "correct", "")
	if first.Code != http.StatusOK {
		t.Fatalf("valid password join failed: %d %s", first.Code, first.Body.String())
	}
	rejoin := arenaAuditJoin(t, h, arena.Code, "player", "correct", "")
	if rejoin.Code != http.StatusForbidden {
		t.Fatalf("password substituted for player credential on rejoin: %d %s", rejoin.Code, rejoin.Body.String())
	}
}
