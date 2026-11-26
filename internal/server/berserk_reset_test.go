package server

import (
	"encoding/json"
	"testing"
)

func TestRematchClearsBerserkFlags(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	created := postJSON(t, h, "/api/new", `{"variant":"standard","baseSeconds":180,"incrementSeconds":2,"side":"white","difficulty":"easy","timeControl":"3+2"}`)
	var resp GameResponse
	if err := json.Unmarshal(created.Body.Bytes(), &resp); err != nil || !resp.OK {
		t.Fatalf("create: %v %s", err, created.Body.String())
	}
	id := resp.ID
	berserk := postJSON(t, h, "/api/games/"+id+"/berserk", `{"color":"w"}`)
	var okResp SuccessResponse
	if err := json.Unmarshal(berserk.Body.Bytes(), &okResp); err != nil || !okResp.OK {
		t.Fatalf("berserk: %v %s", err, berserk.Body.String())
	}
	rematch := postJSON(t, h, "/api/rematch", `{"gameId":"`+id+`","variant":"standard","baseSeconds":180,"incrementSeconds":2,"side":"white","difficulty":"easy","timeControl":"3+2"}`)
	var rematchResp GameResponse
	if err := json.Unmarshal(rematch.Body.Bytes(), &rematchResp); err != nil || !rematchResp.OK || rematchResp.State == nil {
		t.Fatalf("rematch: %v %s", err, rematch.Body.String())
	}
	if rematchResp.State.BerserkWhite || rematchResp.State.BerserkBlack {
		t.Fatalf("berserk flags survived rematch: white=%v black=%v",
			rematchResp.State.BerserkWhite, rematchResp.State.BerserkBlack)
	}
}
