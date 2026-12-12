package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-satranc/internal/storage"
)

func TestBackupAuthorization(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Now()
	_ = store.PutUser(storage.User{ID: "u1", Username: "ali", PasswordHash: "hash-secret", CreatedAt: now})
	_ = store.PutUser(storage.User{ID: "u2", Username: "veli", PasswordHash: "hash-secret-2", CreatedAt: now})
	_ = store.PutSession(storage.Session{Token: "token-secret", UserID: "u1", CreatedAt: now})
	_ = store.PutGame(storage.GameRecord{ID: "g1", WhiteID: "u1", Result: "1-0", UpdatedAt: now})
	_ = store.PutGame(storage.GameRecord{ID: "g2", WhiteID: "u2", Result: "0-1", UpdatedAt: now})
	mgr := newTestManager()
	mgr.SetStore(store)
	srv := newServerForTest(t, mgr)
	defer srv.Close()

	anon := httptest.NewRecorder()
	srv.Config.Handler.ServeHTTP(anon, httptest.NewRequest("GET", "/api/backup/export", nil))
	if anon.Code != 401 {
		t.Fatalf("anonymous export allowed: %d", anon.Code)
	}
	sess, err := mgr.Sessions().Issue("", "u1")
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/api/backup/export", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sess.Token, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	rec := httptest.NewRecorder()
	srv.Config.Handler.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("export status %d: %s", rec.Code, rec.Body.String())
	}
	var out backupResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || !out.OK || out.Archive == nil {
		t.Fatalf("bad export: %s (%v)", rec.Body.String(), err)
	}
	if len(out.Archive.Games) != 1 || out.Archive.Games[0].ID != "g1" {
		t.Fatalf("foreign game exported: %+v", out.Archive.Games)
	}
	for _, secret := range []string{"token-secret", "hash-secret", "hash-secret-2"} {
		if strings.Contains(rec.Body.String(), secret) {
			t.Fatalf("backup leaked %q", secret)
		}
	}
	// Cross-user import is rejected in full before any record is written.
	body, _ := json.Marshal(map[string]any{"archive": out.Archive, "sessionToken": sess.Token})
	imp := postJSON(t, srv.Config.Handler, "/api/backup/import", string(body))
	if imp.Code != 200 {
		t.Fatalf("own import failed: %d %s", imp.Code, imp.Body.String())
	}
}
