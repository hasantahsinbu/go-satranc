package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go-satranc/internal/storage"
)

func TestRoomResignationIsPersistedForReview(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, id := range []string{"host-account", "guest-account"} {
		if err := store.PutUser(storage.User{ID: id, Username: id}); err != nil {
			t.Fatal(err)
		}
	}
	mgr := newTestManager()
	mgr.SetStore(store)
	defer mgr.CancelAISearches()
	hostSession, _ := mgr.Sessions().Issue("host-account", "")
	guestSession, _ := mgr.Sessions().Issue("guest-account", "")
	handler := APIHandler(mgr)
	roomCall := func(path, body, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	created := roomCall("/api/room/create", `{"timeControl":"casual","isPublic":true}`, hostSession.Token)
	var host RoomResponse
	if err := json.Unmarshal(created.Body.Bytes(), &host); err != nil || !host.OK {
		t.Fatalf("create: %v %s", err, created.Body.String())
	}
	joined := roomCall("/api/room/join", `{"roomId":"`+host.RoomID+`"}`, guestSession.Token)
	var guest RoomResponse
	if err := json.Unmarshal(joined.Body.Bytes(), &guest); err != nil || !guest.OK {
		t.Fatalf("join: %v %s", err, joined.Body.String())
	}
	if err := mgr.Rooms().ActionWithSession(host.RoomID, guest.SeatToken, guest.SeatToken, "resign"); err != nil {
		t.Fatalf("resign: %v", err)
	}
	record, found, err := store.GetGame(host.RoomID)
	if err != nil || !found {
		t.Fatalf("completed resignation was not persisted: found=%v err=%v", found, err)
	}
	if record.Result != "1-0" {
		t.Fatalf("persisted result = %q, want 1-0", record.Result)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/game/"+host.RoomID+"/review", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: hostSession.Token, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted && rec.Code != http.StatusOK {
		t.Fatalf("review status = %d: %s", rec.Code, rec.Body.String())
	}
}

func TestRoomIdentityPersistsRatingsAndReviewOwnership(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, id := range []string{"host-account", "guest-account"} {
		if err := store.PutUser(storage.User{ID: id, Username: id}); err != nil {
			t.Fatal(err)
		}
	}
	mgr := newTestManager()
	mgr.SetStore(store)
	defer mgr.CancelAISearches()
	hostSession, _ := mgr.Sessions().Issue("host-account", "")
	guestSession, _ := mgr.Sessions().Issue("guest-account", "")
	handler := APIHandler(mgr)
	roomCall := func(path, body, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	created := roomCall("/api/room/create", `{"timeControl":"3+0","baseSeconds":180,"isPublic":true}`, hostSession.Token)
	var host RoomResponse
	if err := json.Unmarshal(created.Body.Bytes(), &host); err != nil || !host.OK {
		t.Fatalf("create: %v %s", err, created.Body.String())
	}
	joined := roomCall("/api/room/join", `{"roomId":"`+host.RoomID+`"}`, guestSession.Token)
	var guest RoomResponse
	if err := json.Unmarshal(joined.Body.Bytes(), &guest); err != nil || !guest.OK {
		t.Fatalf("join: %v %s", err, joined.Body.String())
	}
	room, _ := mgr.Rooms().Get(host.RoomID)
	room.mu.Lock()
	room.Started = true
	room.Game.mu.Lock()
	for _, uci := range []string{"f2f3", "e7e5", "g2g4", "d8h4"} {
		move, ok := parseUCIMove(&room.Game.pos, uci)
		if !ok || !room.Game.applyMove(move) {
			t.Fatalf("could not play %s", uci)
		}
	}
	room.Game.mu.Unlock()
	room.mu.Unlock()
	mgr.Rooms().finalizeGame(room)
	record, found, err := store.GetGame(host.RoomID)
	if err != nil || !found || record.WhiteID != "host-account" || record.BlackID != "guest-account" {
		t.Fatalf("persisted identities = %+v, %v, %v", record, found, err)
	}
	events, _ := store.GameEvents(host.RoomID)
	history := 0
	for _, event := range events {
		if event.Type == "rating.history" {
			history++
		}
	}
	if history != 2 {
		t.Fatalf("rating history events = %d", history)
	}
	for name, credential := range map[string]string{"account": hostSession.Token, "seat": guest.SeatToken} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/game/"+host.RoomID+"/review?sessionToken="+credential, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusAccepted && rec.Code != http.StatusOK {
				t.Fatalf("review status = %d: %s", rec.Code, rec.Body.String())
			}
		})
	}
}
