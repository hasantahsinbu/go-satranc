package server

import (
	"testing"

	"go-satranc/internal/chess"
)

func TestAuditRematchSeriesAdvancesExactlyOnce(t *testing.T) {
	mgr := newTestManager()
	room, _ := mgr.Rooms().CreateWithVisibility(Settings{TimeControl: "unlimited"}, chess.White, false)
	guest, err := mgr.Rooms().Join(room.ID, "guest")
	if err != nil {
		t.Fatal(err)
	}
	finishAuditRoom(room)
	if !mgr.Rooms().finalizeGame(room) {
		t.Fatal("first result not finalized")
	}
	offer, err := mgr.Rematch().Offer(room.ID, room.Host.Token)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.Rematch().Accept(room.ID, guest.Token, offer.Nonce); err != nil {
		t.Fatal(err)
	}
	room.Game.mu.Lock()
	room.Game.finish(chess.Win(chess.Black, "second game"))
	room.Game.mu.Unlock()
	if !mgr.Rooms().finalizeGame(room) {
		t.Fatal("second result not finalized")
	}
	if mgr.Rooms().finalizeGame(room) {
		t.Fatal("duplicate finalization accepted")
	}
	_, series := mgr.Rematch().State(room.ID)
	if series.Games != 2 || series.WinsHost != 2 || series.WinsGuest != 0 || series.Draws != 0 {
		t.Fatalf("series did not advance with actual colors exactly once: %+v", series)
	}
}
