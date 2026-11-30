package server

import (
	"encoding/json"
	"testing"

	"go-satranc/internal/chess"
)

func TestSpectatorEvalAuthz(t *testing.T) {
	mgr := newTestManager()
	room, _ := mgr.Rooms().CreateWithVisibility(settingsForRoom(), chess.White, true)
	hostToken := room.Host.Token
	srv := newServerForTest(t, mgr)
	defer srv.Close()

	// A spectator cannot enable evaluation for the room.
	anon := postJSON(t, srv.Config.Handler, "/api/room/spectator-eval", `{"roomId":"`+room.ID+`","clientId":"spectator","enabled":true}`)
	if anon.Code != 403 {
		t.Fatalf("spectator enabled evaluation: %d %s", anon.Code, anon.Body.String())
	}
	// A seated credential can.
	allowed := postJSON(t, srv.Config.Handler, "/api/room/spectator-eval", `{"roomId":"`+room.ID+`","clientId":"`+hostToken+`","enabled":true}`)
	if allowed.Code != 200 {
		t.Fatalf("seated toggle failed: %d %s", allowed.Code, allowed.Body.String())
	}
	var out spectatorEvalResponse
	_ = json.Unmarshal(allowed.Body.Bytes(), &out)
	if !out.OK || !out.Enabled {
		t.Fatalf("toggle did not stick: %+v", out)
	}
}
