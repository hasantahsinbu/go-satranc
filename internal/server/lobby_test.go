package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

// authenticatedTestManager returns a manager with a real account/session store
// so spectator authorization can be exercised end to end.
func authenticatedTestManager(t *testing.T) *Manager {
	t.Helper()
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mgr := NewManagerWithConfig("internal", "")
	mgr.SetStore(store)
	return mgr
}

func TestLobbyListsPublicRoomsOnly(t *testing.T) {
	mgr := authenticatedTestManager(t)
	h := APIHandler(mgr)
	mgr.Rooms().CreateWithVisibility(Settings{TimeControl: "3+2", BaseSeconds: 180, IncrementSeconds: 2}, chess.White, true)
	mgr.Rooms().Create(Settings{TimeControl: "3+0", BaseSeconds: 180}, chess.White)

	reg := authRequest(t, h, "/api/auth/register", `{"username":"lobby-user","password":"password123"}`)
	token := authToken(t, reg)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/rooms?sessionToken="+token, nil))
	var resp LobbyResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK || len(resp.Rooms) != 1 {
		t.Fatalf("unexpected lobby: %+v", resp)
	}
	if resp.Rooms[0].BaseSeconds != 180 || resp.Rooms[0].IncrementSeconds != 2 {
		t.Fatalf("time control missing from lobby: %+v", resp.Rooms[0])
	}
	if resp.Rooms[0].Status != "Waiting" {
		t.Fatalf("unexpected status %q", resp.Rooms[0].Status)
	}
}

func TestSpectatorIsReadOnlyAndCleanedUp(t *testing.T) {
	mgr := authenticatedTestManager(t)
	h := APIHandler(mgr)
	room, hostID := mgr.Rooms().CreateWithVisibility(Settings{TimeControl: "3+0", BaseSeconds: 180}, chess.White, true)
	guest, _ := mgr.Rooms().Join(room.ID, "")
	_ = mgr.Rooms().Start(room.ID, hostID)

	reg := authRequest(t, h, "/api/auth/register", `{"username":"spectator-user","password":"password123"}`)
	if reg.Code != http.StatusOK {
		t.Fatalf("register = %d %s", reg.Code, reg.Body.String())
	}
	token := authToken(t, reg)
	rec := postJSON(t, h, "/api/rooms/"+room.ID+"/spectate", `{"sessionToken":"`+token+`"}`)
	var resp SpectateResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK || resp.SpectatorID == "" || resp.State.Role != "spectator" {
		t.Fatalf("bad spectate response: %+v", resp)
	}
	if len(resp.State.Game.LegalMoves) != 0 {
		t.Fatal("spectator received legal moves")
	}
	if err := mgr.Rooms().Move(room.ID, resp.SpectatorID, "e2", "e4", ""); err == nil {
		t.Fatal("spectator was able to move")
	}
	if err := mgr.Rooms().Action(room.ID, resp.SpectatorID, "resign"); err == nil {
		t.Fatal("spectator was able to resign")
	}
	mgr.Rooms().UnregisterSpectator(room.ID, resp.SpectatorID)
	if mgr.Rooms().IsSpectator(room.ID, resp.SpectatorID) {
		t.Fatal("spectator was not cleaned up")
	}
	_ = guest
}

// TestSpectatorRequiresAuthentication proves the server rejects anonymous and
// logged-out spectators: the restriction must not live only in the browser.
func TestSpectatorRequiresAuthentication(t *testing.T) {
	mgr := authenticatedTestManager(t)
	h := APIHandler(mgr)
	room, hostID := mgr.Rooms().CreateWithVisibility(Settings{TimeControl: "3+0", BaseSeconds: 180}, chess.White, true)
	_, _ = mgr.Rooms().Join(room.ID, "")
	_ = mgr.Rooms().Start(room.ID, hostID)

	for _, body := range []string{`{}`, `{"sessionToken":"forged"}`} {
		rec := postJSON(t, h, "/api/rooms/"+room.ID+"/spectate", body)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("anonymous spectate body=%s = %d %s, want 401", body, rec.Code, rec.Body.String())
		}
		var resp SpectateResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp.SpectatorID != "" {
			t.Fatalf("unauthorized response leaked spectator id: %+v", resp)
		}
	}
	lobby := httptest.NewRecorder()
	h.ServeHTTP(lobby, httptest.NewRequest(http.MethodGet, "/api/rooms", nil))
	if lobby.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous lobby = %d, want 401", lobby.Code)
	}

	// A registered user may spectate while logged in, and is refused again
	// after logout (session revoked server-side).
	reg := authRequest(t, h, "/api/auth/register", `{"username":"watch-user","password":"password123"}`)
	token := authToken(t, reg)
	authed := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/rooms/"+room.ID+"/spectate", strings.NewReader(`{"sessionToken":"`+token+`"}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(authed, req)
	if authed.Code != http.StatusOK {
		t.Fatalf("authenticated spectate = %d %s", authed.Code, authed.Body.String())
	}
	authRequest(t, h, "/api/auth/logout", `{"token":"`+token+`"}`)
	after := postJSON(t, h, "/api/rooms/"+room.ID+"/spectate", `{"sessionToken":"`+token+`"}`)
	if after.Code != http.StatusUnauthorized {
		t.Fatalf("logged-out spectate = %d, want 401", after.Code)
	}
}
