package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"go-satranc/internal/chess"
)

func berserkPost(t *testing.T, h http.Handler, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	return rec
}

func tournamentBerserkFixture(t *testing.T, allow bool) (*Manager, *Arena, string, string, string) {
	t.Helper()
	mgr := NewManagerWithConfig("internal", "")
	am := mgr.Arenas()
	a, err := am.Create(ArenaRequest{
		Name: "Berserk", DurationMinutes: 15, BaseSeconds: 180,
		MaxPlayers: 4, Format: "arena", AllowBerserk: allow, HostID: "p1", PlayerID: "p1",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"p1", "p2", "p3", "p4"} {
		if _, err := am.Join(a.ID, id, id); err != nil {
			t.Fatal(err)
		}
	}
	pair := a.Pairings[0]
	whiteClient, whiteToken, whiteColor, err := am.ProvisionSeat(a.ID, pair.RoomID, pair.White)
	if err != nil || whiteColor != "white" {
		t.Fatalf("provision white: %q %v", whiteColor, err)
	}
	blackClient, blackToken, blackColor, err := am.ProvisionSeat(a.ID, pair.RoomID, pair.Black)
	if err != nil || blackColor != "black" {
		t.Fatalf("provision black: %q %v", blackColor, err)
	}
	mgr.Rooms().Ping(pair.RoomID, whiteClient)
	mgr.Rooms().Ping(pair.RoomID, blackClient)
	if err := mgr.Rooms().Start(pair.RoomID, whiteClient); err != nil {
		t.Fatalf("start: %v", err)
	}
	room, _ := mgr.Rooms().Get(pair.RoomID)
	return mgr, a, room.Game.ID, whiteToken, blackToken
}

func TestBerserkRejectedWhenTournamentDisallowsIt(t *testing.T) {
	mgr, a, gameID, whiteClient, blackClient := tournamentBerserkFixture(t, false)
	h := APIHandler(mgr)
	body := `{"gameId":"` + gameID + `","color":"w","clientId":"` + whiteClient + `"}`
	path := "/api/games/" + gameID + "/berserk"
	if rec := berserkPost(t, h, path, body); rec.Code != http.StatusForbidden {
		t.Fatalf("game-id path status %d, want 403: %s", rec.Code, rec.Body.String())
	}
	roomBody := `{"roomId":"` + a.Pairings[0].RoomID + `","color":"w","clientId":"` + whiteClient + `"}`
	if rec := berserkPost(t, h, path, roomBody); rec.Code != http.StatusForbidden {
		t.Fatalf("room path status %d, want 403: %s", rec.Code, rec.Body.String())
	}
	blackBody := `{"gameId":"` + gameID + `","color":"b","clientId":"` + blackClient + `"}`
	if rec := berserkPost(t, h, "/api/games/"+gameID+"/berserk", blackBody); rec.Code != http.StatusForbidden {
		t.Fatalf("black bypass status %d: %s", rec.Code, rec.Body.String())
	}
	allow := true
	if err := mgr.Arenas().UpdateSettings(a.ID, TournamentSettingsRequest{HostID: a.HostID, AllowBerserk: &allow}); err != nil {
		t.Fatal(err)
	}
	rec := berserkPost(t, h, "/api/games/"+gameID+"/berserk", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("allowed berserk status %d: %s", rec.Code, rec.Body.String())
	}
	room, _ := mgr.Rooms().Get(a.Pairings[0].RoomID)
	room.Game.mu.Lock()
	whiteUsed, blackUsed := room.Game.berserkWhite, room.Game.berserkBlack
	room.Game.mu.Unlock()
	if !whiteUsed || blackUsed {
		t.Fatalf("berserk flags: white=%v black=%v", whiteUsed, blackUsed)
	}
}

func TestBerserkUsesServerSeatAndRejectsForeignIdentity(t *testing.T) {
	mgr, a, gameID, whiteClient, _ := tournamentBerserkFixture(t, true)
	h := APIHandler(mgr)
	room, _ := mgr.Rooms().Get(a.Pairings[0].RoomID)
	body := `{"roomId":"` + room.ID + `","color":"b","clientId":"` + whiteClient + `"}`
	rec := berserkPost(t, h, "/api/games/"+gameID+"/berserk", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("seat-derived berserk status %d: %s", rec.Code, rec.Body.String())
	}
	room.Game.mu.Lock()
	whiteUsed, blackUsed := room.Game.berserkWhite, room.Game.berserkBlack
	room.Game.mu.Unlock()
	if !whiteUsed || blackUsed {
		t.Fatalf("client colour flag was trusted: white=%v black=%v", whiteUsed, blackUsed)
	}
	foreign := `{"roomId":"` + room.ID + `","color":"w","clientId":"outsider"}`
	if rec := berserkPost(t, h, "/api/games/"+gameID+"/berserk", foreign); rec.Code != http.StatusForbidden {
		t.Fatalf("foreign seat status %d: %s", rec.Code, rec.Body.String())
	}
}

func TestBerserkRejectedBeforeGameStarts(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	room, clientID := mgr.Rooms().CreateWithVisibility(Settings{
		Variant: "standard", BaseSeconds: 180, TimeControl: "3+0",
	}, chess.White, false)
	room.mu.Lock()
	gameID := room.Game.ID
	room.mu.Unlock()
	h := APIHandler(mgr)
	body := `{"roomId":"` + room.ID + `","color":"w","clientId":"` + clientID + `"}`
	rec := berserkPost(t, h, "/api/games/"+gameID+"/berserk", body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("prestart berserk status %d: %s", rec.Code, rec.Body.String())
	}
}
