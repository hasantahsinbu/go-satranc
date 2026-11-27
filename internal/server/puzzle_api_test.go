package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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

func TestRandomPuzzleEndpointServesVerifiedPuzzle(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	srv := httptest.NewServer(APIHandler(mgr))
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/puzzles/random")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	var out PuzzleRandomResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if !out.OK || out.Puzzle == nil {
		t.Fatalf("no puzzle returned: %+v", out)
	}
	if out.Puzzle.FEN == "" || len(out.Puzzle.Solution) == 0 || len(out.Puzzle.States) == 0 {
		t.Fatalf("incomplete puzzle: %+v", out.Puzzle)
	}
	if _, ok := ai.PuzzleByID(out.Puzzle.ID); !ok {
		t.Fatalf("random puzzle %s is not verified", out.Puzzle.ID)
	}
}

func TestPuzzleRejectsStaleFEN(t *testing.T) {
	h := APIHandler(NewManagerWithConfig("internal", ""))
	rec := postJSON(t, h, "/api/puzzle/move", `{"id":"bm01","fen":"bogus","from":"a1","to":"a8"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}
