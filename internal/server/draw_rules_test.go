package server

import (
	"encoding/json"
	"testing"
)

func TestQuietMateAtHalfmove100IsNotDraw(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	fen := "6k1/5ppp/8/8/8/8/8/R5K1 w - - 100 1"
	created := postJSON(t, h, "/api/new", `{"fen":"`+fen+`","variant":"standard","side":"white","difficulty":"easy","timeControl":"casual"}`)
	var resp GameResponse
	if err := json.Unmarshal(created.Body.Bytes(), &resp); err != nil || !resp.OK {
		t.Fatalf("create: %v %s", err, created.Body.String())
	}
	moved := postJSON(t, h, "/api/move", `{"gameId":"`+resp.ID+`","from":"a1","to":"a8"}`)
	var movedResp GameResponse
	if err := json.Unmarshal(moved.Body.Bytes(), &movedResp); err != nil {
		t.Fatal(err)
	}
	if movedResp.State == nil {
		t.Fatalf("missing state: %s", moved.Body.String())
	}
	if movedResp.State.Status != "white_won" {
		t.Fatalf("status = %s, want white_won; reason %s", movedResp.State.Status, movedResp.State.ResultReason)
	}
	if movedResp.State.ResultReason != "checkmate" {
		t.Fatalf("reason = %q, want checkmate", movedResp.State.ResultReason)
	}
}

func TestSeventyFiveMoveRuleAutomaticDraw(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	fen := "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 149 1"
	created := postJSON(t, h, "/api/new", `{"fen":"`+fen+`","variant":"standard","side":"white","difficulty":"easy","timeControl":"casual"}`)
	var resp GameResponse
	if err := json.Unmarshal(created.Body.Bytes(), &resp); err != nil || !resp.OK {
		t.Fatalf("create: %v %s", err, created.Body.String())
	}
	moved := postJSON(t, h, "/api/move", `{"gameId":"`+resp.ID+`","from":"g1","to":"f3"}`)
	var movedResp GameResponse
	if err := json.Unmarshal(moved.Body.Bytes(), &movedResp); err != nil {
		t.Fatal(err)
	}
	if movedResp.State == nil {
		t.Fatalf("missing state: %s", moved.Body.String())
	}
	if movedResp.State.Status != "draw" {
		t.Fatalf("status = %s, want draw", movedResp.State.Status)
	}
	if movedResp.State.ResultReason != "seventy-five-move rule" {
		t.Fatalf("reason = %q", movedResp.State.ResultReason)
	}
}

func TestFiftyMoveClockAloneDoesNotEndGame(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	fen := "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 99 1"
	created := postJSON(t, h, "/api/new", `{"fen":"`+fen+`","variant":"standard","side":"white","difficulty":"easy","timeControl":"casual"}`)
	var resp GameResponse
	if err := json.Unmarshal(created.Body.Bytes(), &resp); err != nil || !resp.OK {
		t.Fatalf("create: %v %s", err, created.Body.String())
	}
	moved := postJSON(t, h, "/api/move", `{"gameId":"`+resp.ID+`","from":"g1","to":"f3"}`)
	var movedResp GameResponse
	if err := json.Unmarshal(moved.Body.Bytes(), &movedResp); err != nil {
		t.Fatal(err)
	}
	if movedResp.State == nil || movedResp.State.Status != "playing" {
		t.Fatalf("50-move clock ended game: %+v", movedResp.State)
	}
}
