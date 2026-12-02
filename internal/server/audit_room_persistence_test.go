package server

import (
	"fmt"
	"testing"

	"go-satranc/internal/storage"
)

func TestAuditRoomDelayAndMovePersist(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	// Create before attaching the store to exercise the retrofit path too.
	room, _ := mgr.Rooms().CreateWithVisibility(Settings{TimeControl: "unlimited"}, 1, false)
	mgr.SetStore(store)
	h := APIHandler(mgr)
	created := decodeRoomResponse(t, postJSON(t, h, "/api/room/create", `{"side":"white","timeControl":"3+0","baseSeconds":180,"delaySeconds":2,"delayType":"bronstein"}`))
	if rec := postJSON(t, h, "/api/room/join", fmt.Sprintf(`{"roomId":%q}`, created.RoomID)); rec.Code != 200 {
		t.Fatalf("join: %d %s", rec.Code, rec.Body.String())
	}
	if rec := postJSON(t, h, "/api/room/start", fmt.Sprintf(`{"roomId":%q,"clientId":%q}`, created.RoomID, created.SeatToken)); rec.Code != 200 {
		t.Fatalf("start: %d %s", rec.Code, rec.Body.String())
	}
	if rec := postJSON(t, h, "/api/room/move", fmt.Sprintf(`{"roomId":%q,"clientId":%q,"from":"e2","to":"e4"}`, created.RoomID, created.SeatToken)); rec.Code != 200 {
		t.Fatalf("move: %d %s", rec.Code, rec.Body.String())
	}
	current, _ := mgr.Rooms().Get(created.RoomID)
	current.mu.Lock()
	settings := current.Game.Settings
	storeAttached := current.Game.store != nil
	current.mu.Unlock()
	if settings.DelaySeconds != 2 || settings.DelayType != "bronstein" {
		t.Fatalf("room dropped delay settings: %+v", settings)
	}
	if !storeAttached {
		t.Fatal("room game has no store")
	}
	record, found, _ := store.GetGame(created.RoomID)
	if !found || record.WhiteID == "" || record.BlackID == "" || record.SnapshotJSON == "" {
		t.Fatalf("room move was not persisted with player IDs: %+v, found=%v", record, found)
	}
	if room.Game.store == nil {
		t.Fatal("pre-existing room was not retrofitted with store")
	}
}
