package server

import (
	"encoding/json"
	"testing"

	"go-satranc/internal/chess"
)

func TestRematchStateMachine(t *testing.T) {
	mgr := newTestManager()
	room, host := mgr.Rooms().CreateWithVisibility(settingsForRoom(), chess.White, true)
	guestSeat, err := mgr.Rooms().Join(room.ID, "guest-1")
	if err != nil {
		t.Fatal(err)
	}
	guest := guestSeat.ID
	// A live game cannot be rematched.
	if _, err := mgr.Rematch().Offer(room.ID, host); err == nil {
		t.Fatal("offer accepted during a live game")
	}
	room.mu.Lock()
	room.Game.mu.Lock()
	room.Game.finish(chess.Win(chess.White, "test"))
	room.Game.mu.Unlock()
	hostColorBefore, guestColorBefore := room.Host.Color, room.Guest.Color
	room.mu.Unlock()

	offer, err := mgr.Rematch().Offer(room.ID, host)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := mgr.Rematch().Offer(room.ID, host)
	if again.Nonce != offer.Nonce {
		t.Fatalf("offer not idempotent: %s vs %s", offer.Nonce, again.Nonce)
	}
	if _, err := mgr.Rematch().Accept(room.ID, host, offer.Nonce); err == nil {
		t.Fatal("host accepted its own offer")
	}
	if _, err := mgr.Rematch().Accept(room.ID, guest, "wrong-nonce"); err == nil {
		t.Fatal("stale nonce accepted")
	}
	accepted, err := mgr.Rematch().Accept(room.ID, guest, offer.Nonce)
	if err != nil || accepted.Status != "accepted" {
		t.Fatalf("accept failed: %+v %v", accepted, err)
	}
	if _, err := mgr.Rematch().Accept(room.ID, guest, offer.Nonce); err == nil {
		t.Fatal("replayed acceptance accepted")
	}
	room.mu.Lock()
	if room.Host.Color == hostColorBefore || room.Guest.Color == guestColorBefore {
		t.Fatal("colours were not reversed")
	}
	room.mu.Unlock()

	mgr.Rematch().RecordResult(room.ID, "1-0", false)
	_, series := mgr.Rematch().State(room.ID)
	if series.Games != 1 || series.WinsGuest != 1 {
		t.Fatalf("bad series score: %+v", series)
	}
}

func TestRematchHTTPAuthorization(t *testing.T) {
	mgr := newTestManager()
	srv := newServerForTest(t, mgr)
	defer srv.Close()
	room, _ := mgr.Rooms().CreateWithVisibility(settingsForRoom(), chess.White, false)
	body := `{"roomId":"` + room.ID + `","clientId":"attacker"}`
	rec := postJSON(t, srv.Config.Handler, "/api/rematch/offer", body)
	if rec.Code != 403 {
		t.Fatalf("unseated attacker could offer: %d %s", rec.Code, rec.Body.String())
	}
	var out rematchResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out.OK {
		t.Fatal("unauthorized response claimed success")
	}
}
