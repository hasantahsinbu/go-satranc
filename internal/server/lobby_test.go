package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"go-satranc/internal/chess"
)

func TestLobbyListsPublicRoomsOnly(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	mgr.Rooms().CreateWithVisibility(Settings{TimeControl: "3+2", BaseSeconds: 180, IncrementSeconds: 2}, chess.White, true)
	mgr.Rooms().Create(Settings{TimeControl: "3+0", BaseSeconds: 180}, chess.White)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/rooms", nil))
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
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	room, hostID := mgr.Rooms().CreateWithVisibility(Settings{TimeControl: "3+0", BaseSeconds: 180}, chess.White, true)
	guest, _ := mgr.Rooms().Join(room.ID, "")
	_ = mgr.Rooms().Start(room.ID, hostID)

	rec := postJSON(t, h, "/api/rooms/"+room.ID+"/spectate", `{}`)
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
