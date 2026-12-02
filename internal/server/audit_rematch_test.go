package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func finishAuditRoom(room *Room) {
	room.Game.mu.Lock()
	room.Game.finish(chess.Win(chess.White, "audit complete"))
	room.Game.mu.Unlock()
}

func TestAuditRematchTokensNeverLeakAndSeatTokenFlowWorks(t *testing.T) {
	mgr := newTestManager()
	room, _ := mgr.Rooms().CreateWithVisibility(settingsForRoom(), chess.White, false)
	if _, err := mgr.Rooms().Join(room.ID, "guest-public"); err != nil {
		t.Fatal(err)
	}
	finishAuditRoom(room)
	h := APIHandler(mgr)
	offerRec := postJSON(t, h, "/api/rematch/offer", fmt.Sprintf(`{"roomId":%q,"clientId":%q}`, room.ID, room.Host.Token))
	if offerRec.Code != http.StatusOK {
		t.Fatalf("offer: %d %s", offerRec.Code, offerRec.Body.String())
	}
	if strings.Contains(offerRec.Body.String(), room.Host.Token) || strings.Contains(offerRec.Body.String(), room.Guest.Token) {
		t.Fatalf("offer response disclosed a seat token: %s", offerRec.Body.String())
	}
	var offered rematchResponse
	if err := json.Unmarshal(offerRec.Body.Bytes(), &offered); err != nil {
		t.Fatal(err)
	}
	if offered.Offer == nil || offered.Offer.From != room.Host.ID || offered.Offer.To != room.Guest.ID {
		t.Fatalf("offer identities are not canonical public IDs: %+v", offered.Offer)
	}
	anonymous := httptest.NewRecorder()
	h.ServeHTTP(anonymous, httptest.NewRequest(http.MethodGet, "/api/rematch/state?roomId="+room.ID, nil))
	if anonymous.Code != http.StatusForbidden {
		t.Fatalf("anonymous state = %d %s, want 403", anonymous.Code, anonymous.Body.String())
	}
	for _, tc := range []struct {
		credential string
		canAccept  bool
	}{{room.Host.Token, false}, {room.Guest.Token, true}} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/rematch/state?roomId="+room.ID+"&clientId="+tc.credential, nil))
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), room.Host.Token) || strings.Contains(rec.Body.String(), room.Guest.Token) {
			t.Fatalf("viewer state leaked or failed: %d %s", rec.Code, rec.Body.String())
		}
		var state rematchResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &state)
		if state.CanAccept != tc.canAccept {
			t.Fatalf("canAccept = %v, want %v: %s", state.CanAccept, tc.canAccept, rec.Body.String())
		}
	}
	acceptedRec := postJSON(t, h, "/api/rematch/accept", fmt.Sprintf(`{"roomId":%q,"clientId":%q,"nonce":%q}`, room.ID, room.Guest.Token, offered.Offer.Nonce))
	if acceptedRec.Code != http.StatusOK {
		t.Fatalf("seat-token opponent could not accept: %d %s", acceptedRec.Code, acceptedRec.Body.String())
	}
	room.mu.Lock()
	if room.Host.Color != chess.Black || room.Guest.Color != chess.White {
		t.Fatalf("colors did not swap exactly once: host=%v guest=%v", room.Host.Color, room.Guest.Color)
	}
	room.mu.Unlock()
}

func TestAuditRematchConcurrentAcceptRunsOnce(t *testing.T) {
	mgr := newTestManager()
	room, _ := mgr.Rooms().CreateWithVisibility(settingsForRoom(), chess.White, false)
	guest, err := mgr.Rooms().Join(room.ID, "guest-public")
	if err != nil {
		t.Fatal(err)
	}
	finishAuditRoom(room)
	offer, err := mgr.Rematch().Offer(room.ID, room.Host.Token)
	if err != nil {
		t.Fatal(err)
	}
	offer.From = "caller-mutation"
	stateOffer, _ := mgr.Rematch().State(room.ID)
	if stateOffer.From == "caller-mutation" {
		t.Fatal("Offer exposed mutable internal state")
	}

	const workers = 24
	start := make(chan struct{})
	var wg sync.WaitGroup
	successes := make(chan bool, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			accepted, err := mgr.Rematch().Accept(room.ID, guest.Token, offer.Nonce)
			successes <- err == nil && accepted != nil && accepted.Status == "accepted"
		}()
	}
	close(start)
	wg.Wait()
	close(successes)
	count := 0
	for ok := range successes {
		if ok {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("concurrent nonce accepted %d times, want exactly one", count)
	}
	room.mu.Lock()
	defer room.mu.Unlock()
	if room.Host.Color != chess.Black || room.Guest.Color != chess.White {
		t.Fatalf("colors swapped more than once: host=%v guest=%v", room.Host.Color, room.Guest.Color)
	}
}

func TestAuditRematchOfferExpires(t *testing.T) {
	mgr := newTestManager()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	mgr.Rematch().now = func() time.Time { return now }
	room, _ := mgr.Rooms().CreateWithVisibility(settingsForRoom(), chess.White, false)
	guest, err := mgr.Rooms().Join(room.ID, "guest-public")
	if err != nil {
		t.Fatal(err)
	}
	finishAuditRoom(room)
	offer, err := mgr.Rematch().Offer(room.ID, room.Host.ID)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(rematchOfferTTL)
	if _, err := mgr.Rematch().Accept(room.ID, guest.ID, offer.Nonce); err == nil {
		t.Fatal("expired offer was accepted")
	}
	state, _ := mgr.Rematch().State(room.ID)
	if state == nil || state.Status != "expired" {
		t.Fatalf("expired state not retained safely: %+v", state)
	}
}
