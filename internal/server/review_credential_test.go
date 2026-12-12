package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"go-satranc/internal/storage"
)

func TestReviewFallsBackToValidSessionCookieWithLegacySeatToken(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)
	defer mgr.CancelAISearches()
	_, id := completedReviewGame(t, mgr)
	session, _ := mgr.Sessions().Issue("white-user", "")
	req := httptest.NewRequest(http.MethodPost, "/api/game/"+id+"/review?sessionToken=legacy-seat-token", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: session.Token, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	rec := httptest.NewRecorder()
	APIHandler(mgr).ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted && rec.Code != http.StatusOK {
		t.Fatalf("cookie fallback status = %d: %s", rec.Code, rec.Body.String())
	}
}
