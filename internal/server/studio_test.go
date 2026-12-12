package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"go-satranc/internal/storage"
)

func TestStudioAndAnalysisPersistence(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)
	srv := newServerForTest(t, mgr)
	defer srv.Close()
	h := srv.Config.Handler

	parsed := postJSON(t, h, "/api/studio/parse", `{"pgn":"[Event \"T\"]\n1. e4 $1 {test} *"}`)
	var studio studioResponse
	if err := json.Unmarshal(parsed.Body.Bytes(), &studio); err != nil || !studio.OK || len(studio.Tree) != 1 {
		t.Fatalf("studio parse failed: %s (%v)", parsed.Body.String(), err)
	}

	sess, err := mgr.Sessions().Issue("", "studio-user")
	if err != nil {
		t.Fatal(err)
	}
	save := postJSON(t, h, "/api/analysis/save", `{"name":"Atılım","tree":"{\"root\":{}}","tags":["Açılış","Tahmini"],"sessionToken":"`+sess.Token+`"}`)
	var saved analysisSaveResponse
	if err := json.Unmarshal(save.Body.Bytes(), &saved); err != nil || !saved.OK || saved.Record == nil || saved.Record.Version != 1 {
		t.Fatalf("save failed: %s (%v)", save.Body.String(), err)
	}
	conflict := postJSON(t, h, "/api/analysis/save", `{"id":"`+saved.Record.ID+`","name":"Atılım","tree":"{}","expectedVersion":99,"sessionToken":"`+sess.Token+`"}`)
	if conflict.Code != 409 {
		t.Fatalf("version conflict not detected: %d %s", conflict.Code, conflict.Body.String())
	}
	req := httptest.NewRequest("GET", "/api/analysis/list?tag="+url.QueryEscape("açılış"), nil)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sess.Token, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var listed analysisSaveResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil || len(listed.Records) != 1 {
		t.Fatalf("analysis list failed: %s (%v)", rec.Body.String(), err)
	}
	_ = time.Now()
}
