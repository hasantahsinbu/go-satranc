package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go-satranc/internal/storage"
)

func postStudy(t *testing.T, h http.Handler, path, body string) (int, StudyResponse) {
	t.Helper()
	rec := postJSON(t, h, path, body)
	var resp StudyResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode %s: %v (%s)", path, err, rec.Body.String())
	}
	return rec.Code, resp
}

func TestStudyChapterRoundTrip(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr.SetStore(store)
	h := APIHandler(mgr)

	pgn := `[Event "Study"]
[White "Me"]

1. e4 $1 e5 {Italian setup} 2. Nf3 Nc6 (2... d6) 3. Bb5 a6 *`
	body, _ := json.Marshal(map[string]any{
		"name": "Açılış çalışması",
		"chapters": []map[string]any{
			{
				"id": "ch1", "name": "İtalyan", "pgn": pgn,
				"nags":       map[string]string{"1": "$1"},
				"comments":   map[string]string{"1": "Italian setup"},
				"arrows":     []map[string]string{{"from": "e2", "to": "e4", "color": "green"}},
				"highlights": []string{"e4", "e5"},
			},
			{"id": "ch2", "name": "Sicilian", "pgn": "1. e4 c5 2. Nf3 d6 *"},
		},
	})
	status, created := postStudy(t, h, "/api/study", string(body))
	if status != http.StatusOK || !created.OK || created.ID == "" {
		t.Fatalf("create: %d %+v", status, created)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/study", nil))
	var list StudyResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || !list.OK || len(list.Studies) != 1 {
		t.Fatalf("list: %v %s", err, rec.Body.String())
	}
	chapters := list.Studies[0].Chapters
	if len(chapters) != 2 {
		t.Fatalf("chapter count = %d, want 2", len(chapters))
	}
	if chapters[0].PGN != pgn || !strings.Contains(chapters[0].PGN, "(2... d6)") {
		t.Fatalf("PGN/branch not preserved:\n%s", chapters[0].PGN)
	}
	if chapters[0].NAGs["1"] != "$1" || chapters[0].Comments["1"] != "Italian setup" {
		t.Fatalf("annotations lost: %+v", chapters[0])
	}
	if len(chapters[0].Arrows) != 1 || chapters[0].Arrows[0].To != "e4" || len(chapters[0].Highlights) != 2 {
		t.Fatalf("arrows/highlights lost: %+v", chapters[0])
	}
}

func TestStudyShareIsReadOnlyAndRedacted(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr.SetStore(store)
	h := APIHandler(mgr)

	status, created := postStudy(t, h, "/api/study",
		`{"name":"Shared","chapters":[{"id":"c","name":"Line","pgn":"1. e4 e5 *"}]}`)
	if status != http.StatusOK || !created.OK {
		t.Fatalf("create: %d %+v", status, created)
	}
	status, shared := postStudy(t, h, "/api/study/share", `{"id":"`+created.ID+`"}`)
	if status != http.StatusOK || shared.Share == "" {
		t.Fatalf("share: %d %+v", status, shared)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/study/shared?token="+shared.Share, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("shared status = %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, shared.Share) || strings.Contains(body, `"ownerId"`) || strings.Contains(body, `"shareToken"`) {
		t.Fatalf("shared view leaked private fields: %s", body)
	}
	var view StudyResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil || view.Shared == nil || !view.Shared.ReadOnly {
		t.Fatalf("shared view not read-only: %v %s", err, body)
	}
	if len(view.Shared.Chapters) != 1 || view.Shared.Chapters[0].PGN != "1. e4 e5 *" {
		t.Fatalf("shared chapters missing: %+v", view.Shared)
	}

	// A different identity cannot share or delete the owner's study.
	other := mgr.Sessions()
	if other == nil {
		mgr.SetSessionManager(NewSessionManager(nil))
		other = mgr.Sessions()
	}
	sess, err := other.Issue("attacker", "")
	if err != nil {
		t.Fatal(err)
	}
	status, _ = postStudy(t, h, "/api/study/share", `{"id":"`+created.ID+`","sessionToken":"`+sess.Token+`"}`)
	if status != http.StatusForbidden {
		t.Fatalf("foreign share status = %d, want 403", status)
	}
	status, _ = postStudy(t, h, "/api/study/delete", `{"id":"`+created.ID+`","sessionToken":"`+sess.Token+`"}`)
	if status != http.StatusForbidden {
		t.Fatalf("foreign delete status = %d, want 403", status)
	}
}

func TestStudyRejectsInvalidChapter(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr.SetStore(store)
	h := APIHandler(mgr)
	if status, resp := postStudy(t, h, "/api/study", `{"name":"Bad","chapters":[{"name":"","pgn":""}]}`); status != http.StatusBadRequest || resp.OK {
		t.Fatalf("empty chapter name accepted: %d %+v", status, resp)
	}
	if status, resp := postStudy(t, h, "/api/study", `{"name":"Bad","chapters":[{"name":"C","pgn":"1. illegalmove *"}]}`); status != http.StatusBadRequest || resp.OK {
		t.Fatalf("invalid PGN accepted: %d %+v", status, resp)
	}
}
