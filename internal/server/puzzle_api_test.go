package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"go-satranc/internal/ai"
)

func TestPuzzleEndpoints(t *testing.T) {
	h := APIHandler(NewManagerWithConfig("internal", ""))
	problem, ok := ai.PuzzleByID("bm01")
	if !ok {
		t.Fatal("puzzle missing")
	}
	move := problem.Solution[0]
	rec := postJSON(t, h, "/api/puzzle/move", `{"id":"bm01","fen":"`+problem.FEN+`","from":"`+move[:2]+`","to":"`+move[2:4]+`"}`)
	var resp PuzzleMoveResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK || !resp.Correct || !resp.Solved || resp.NextFEN == "" {
		t.Fatalf("unexpected puzzle response: %+v", resp)
	}
	rec = postJSON(t, h, "/api/puzzle/move", `{"id":"bm01","fen":"`+problem.FEN+`","from":"a2","to":"a3"}`)
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Correct {
		t.Fatal("wrong move accepted")
	}
	rec = postJSON(t, h, "/api/puzzle/hint", `{"id":"bm01","fen":"`+problem.FEN+`"}`)
	var hint PuzzleMoveResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &hint); err != nil {
		t.Fatal(err)
	}
	if !hint.OK || hint.HintFrom != move[:2] {
		t.Fatalf("bad hint: %+v", hint)
	}
}

func TestPuzzleRejectsStaleFEN(t *testing.T) {
	h := APIHandler(NewManagerWithConfig("internal", ""))
	rec := postJSON(t, h, "/api/puzzle/move", `{"id":"bm01","fen":"bogus","from":"a1","to":"a8"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}
