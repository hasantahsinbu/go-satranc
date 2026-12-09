package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"go-satranc/internal/storage"
)

func TestStudioPublishedPuzzleIsPlayableAndFeedsQuest(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := NewManagerWithConfig("internal", "")
	mgr.SetStore(store)
	body := `{"fen":"7k/8/5KQ1/8/8/8/8/8 w - - 0 1","solution":["g6g7"],"title":"Playable Studio","theme":"mateIn1","variant":"standard","public":true}`
	rec := httptest.NewRecorder()
	HandleStudioPublish(mgr)(rec, cookieRequest(http.MethodPost, "/api/puzzle-studio/publish", body, ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("publish %d: %s", rec.Code, rec.Body.String())
	}
	var out struct{ ID string }
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.ID == "" {
		t.Fatalf("publish response %s (%v)", rec.Body.String(), err)
	}
	rec = httptest.NewRecorder()
	APIHandler(mgr).ServeHTTP(rec, cookieRequest(http.MethodPost, "/api/tactics/result",
		`{"puzzleId":"`+out.ID+`","fen":"7k/8/5KQ1/8/8/8/8/8 w - - 0 1","from":"g6","to":"g7"}`, ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("solve published puzzle %d: %s", rec.Code, rec.Body.String())
	}
	var solved struct {
		OK     bool `json:"ok"`
		Streak int  `json:"streak"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &solved); err != nil || !solved.OK || solved.Streak != 1 {
		t.Fatalf("solve result %s (%v)", rec.Body.String(), err)
	}
}
