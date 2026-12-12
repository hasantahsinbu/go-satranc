package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAuditSinglePlayerOwnerRequiredForMutationAndReads(t *testing.T) {
	srv, mgr, store := authServer(t, t.TempDir())
	defer srv.Close()
	defer store.Close()
	h := srv.Config.Handler
	created := postJSON(t, h, "/api/new", `{"timeControl":"unlimited","side":"white","difficulty":"easy"}`)
	var game GameResponse
	if err := json.Unmarshal(created.Body.Bytes(), &game); err != nil || !game.OK {
		t.Fatalf("create: %v %s", err, created.Body.String())
	}
	moveBody := fmt.Sprintf(`{"gameId":%q,"from":"e2","to":"e4"}`, game.ID)
	anonymous := postMatchJSON(t, h, "/api/move", moveBody, "")
	if anonymous.Code != http.StatusForbidden {
		t.Fatalf("anonymous game-ID move = %d %s, want 403", anonymous.Code, anonymous.Body.String())
	}
	ownerMove := postJSON(t, h, "/api/move", moveBody)
	if ownerMove.Code != http.StatusOK {
		t.Fatalf("owner cookie move failed: %d %s", ownerMove.Code, ownerMove.Body.String())
	}

	reg := authRequest(t, h, "/api/auth/register", `{"username":"wrong-owner","password":"password123"}`)
	wrongToken := authToken(t, reg)
	wrong := postMatchJSON(t, h, "/api/move", moveBody, wrongToken)
	if wrong.Code != http.StatusForbidden {
		t.Fatalf("wrong account mutated game: %d %s", wrong.Code, wrong.Body.String())
	}
	stateReq := httptest.NewRequest(http.MethodGet, "/api/state?gameId="+game.ID, nil)
	stateRec := httptest.NewRecorder()
	h.ServeHTTP(stateRec, stateReq)
	if stateRec.Code != http.StatusForbidden {
		t.Fatalf("anonymous state read = %d, want 403", stateRec.Code)
	}
	ownerState := httptestState(t, h, game.ID)
	if ownerState.FEN == "" {
		t.Fatal("owner could not read own state")
	}
	difficultyReq := httptest.NewRequest(http.MethodPatch, "/api/game/"+game.ID+"/difficulty", strings.NewReader(`{"level":5}`))
	difficultyReq.Header.Set("Content-Type", "application/json")
	difficultyReq.AddCookie(&http.Cookie{Name: sessionCookieName, Value: wrongToken, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	difficulty := httptest.NewRecorder()
	h.ServeHTTP(difficulty, difficultyReq)
	if difficulty.Code != http.StatusForbidden {
		t.Fatalf("wrong-account difficulty = %d, want 403", difficulty.Code)
	}
	rematch := postJSON(t, h, "/api/rematch", fmt.Sprintf(`{"gameId":%q}`, game.ID))
	if rematch.Code != http.StatusConflict {
		t.Fatalf("active rematch = %d %s, want 409", rematch.Code, rematch.Body.String())
	}
	abort := postJSON(t, h, "/api/abort", fmt.Sprintf(`{"gameId":%q}`, game.ID))
	if abort.Code != http.StatusOK {
		t.Fatalf("owner abort: %d %s", abort.Code, abort.Body.String())
	}
	rematch = postJSON(t, h, "/api/rematch", fmt.Sprintf(`{"gameId":%q}`, game.ID))
	if rematch.Code != http.StatusOK {
		t.Fatalf("owner rematch after abort: %d %s", rematch.Code, rematch.Body.String())
	}
	if _, found := mgr.Get(game.ID); !found {
		t.Fatal("game missing after owner lifecycle")
	}
}
