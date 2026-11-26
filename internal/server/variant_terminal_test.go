package server

import (
	"encoding/json"
	"testing"
)

func TestKOTHBareKingsAreNotAutomaticallyDrawn(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	fen := "8/8/8/8/8/2K5/8/4k3 w - - 0 1 +koth"
	created := postJSON(t, h, "/api/new", `{"fen":"`+fen+`","variant":"koth","side":"white","difficulty":"easy","timeControl":"casual"}`)
	var resp GameResponse
	if err := json.Unmarshal(created.Body.Bytes(), &resp); err != nil || !resp.OK {
		t.Fatalf("create: %v %s", err, created.Body.String())
	}
	moved := postJSON(t, h, "/api/move", `{"gameId":"`+resp.ID+`","from":"c3","to":"c2"}`)
	var movedResp GameResponse
	if err := json.Unmarshal(moved.Body.Bytes(), &movedResp); err != nil || movedResp.State == nil {
		t.Fatalf("move: %v %s", err, moved.Body.String())
	}
	if movedResp.State.Status == "draw" {
		t.Fatalf("bare-king KOTH ended as draw: %s", movedResp.State.ResultReason)
	}
}

func TestAtomicBareKingsRemainDraw(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	fen := "8/8/8/8/8/8/8/4K2k w - - 0 1 +atomic"
	created := postJSON(t, h, "/api/new", `{"fen":"`+fen+`","variant":"atomic","side":"white","difficulty":"easy","timeControl":"casual"}`)
	var resp GameResponse
	if err := json.Unmarshal(created.Body.Bytes(), &resp); err != nil || !resp.OK {
		t.Fatalf("create: %v %s", err, created.Body.String())
	}
	moved := postJSON(t, h, "/api/move", `{"gameId":"`+resp.ID+`","from":"e1","to":"e2"}`)
	var movedResp GameResponse
	if err := json.Unmarshal(moved.Body.Bytes(), &movedResp); err != nil || movedResp.State == nil {
		t.Fatalf("move: %v %s", err, moved.Body.String())
	}
	if movedResp.State.Status != "draw" {
		t.Fatalf("bare-king Atomic status = %s, want draw", movedResp.State.Status)
	}
}
