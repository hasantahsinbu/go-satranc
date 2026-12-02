package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"go-satranc/internal/ai"
	"go-satranc/internal/storage"
)

func TestAuditPuzzleProgressRequiresVerifiedMove(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)
	h := APIHandler(mgr)
	problem, _ := ai.PuzzleByID("bm01")

	forged := postJSON(t, h, "/api/tactics/result", fmt.Sprintf(`{"puzzleId":%q,"correct":true}`, problem.ID))
	if forged.Code != http.StatusBadRequest {
		t.Fatalf("bare correct claim = %d %s, want 400", forged.Code, forged.Body.String())
	}
	if _, found, _ := store.GetPuzzleProgress("guest"); found {
		t.Fatal("forged claim created puzzle progress")
	}
	move := problem.Solution[0]
	payload, _ := json.Marshal(PuzzleResultRequest{
		PuzzleID: problem.ID, FEN: problem.FEN, From: move[:2], To: move[2:4], Correct: false,
	})
	verified := postJSON(t, h, "/api/tactics/result", string(payload))
	if verified.Code != http.StatusOK {
		t.Fatalf("verified solution rejected: %d %s", verified.Code, verified.Body.String())
	}
	var response PuzzleProgressResponse
	if err := json.Unmarshal(verified.Body.Bytes(), &response); err != nil || response.Streak != 1 {
		t.Fatalf("verified solution not scored: %+v, %v", response, err)
	}

	failure, _ := ai.PuzzleByID("tk01")
	wrongPayload, _ := json.Marshal(PuzzleResultRequest{
		PuzzleID: failure.ID, FEN: failure.FEN, From: "a1", To: "a2", Correct: true,
	})
	wrong := postJSON(t, h, "/api/tactics/result", string(wrongPayload))
	if wrong.Code != http.StatusOK {
		t.Fatalf("legal wrong move was not recorded as failure: %d %s", wrong.Code, wrong.Body.String())
	}
	if err := json.Unmarshal(wrong.Body.Bytes(), &response); err != nil || response.Streak != 0 {
		t.Fatalf("claimed-correct wrong move did not reset streak: %+v, %v", response, err)
	}
}
