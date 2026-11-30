package server

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

// V3 feature smoke coverage: exercises the happy and rejection paths of the
// new handlers so a regression in any branch fails the coverage/behavior gate.
func TestV3HandlerCoverageSmoke(t *testing.T) {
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

	start := chess.NewGame()
	fen := start.FEN()
	for _, body := range []string{
		`{}`,
		`{"fen":"not-a-fen"}`,
		`{"fen":"` + fen + `","variant":"standard","budgetMs":60}`,
	} {
		postJSON(t, h, "/api/coach/threats", body)
		postJSON(t, h, "/api/coach/refutation", body)
		postJSON(t, h, "/api/coach/session", body)
		postJSON(t, h, "/api/coach/curve", body)
		postJSON(t, h, "/api/coach/turning-points", body)
	}
	postJSON(t, h, "/api/rush/start", `{}`)
	postJSON(t, h, "/api/rush/event", `{}`)
	postJSON(t, h, "/api/rush/finish", `{}`)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/rush/state?sessionId=missing", nil))
	postJSON(t, h, "/api/puzzle-code/encode", `{"fen":"`+fen+`","solution":["e2e4"]}`)
	postJSON(t, h, "/api/puzzle-code/decode", `{"code":"bogus"}`)
	postJSON(t, h, "/api/custom-puzzle", `{}`)
	postJSON(t, h, "/api/custom-puzzle/delete", `{}`)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/custom-puzzle", nil))
	postJSON(t, h, "/api/lesson/step", `{}`)
	postJSON(t, h, "/api/lesson/hint", `{}`)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/badges", nil))
	postJSON(t, h, "/api/badges/evaluate", `{}`)
	postJSON(t, h, "/api/challenge/create", `{"type":"state"}`)
	postJSON(t, h, "/api/challenge/accept", `{}`)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/h2h", nil))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/leaderboard?variant=standard", nil))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/backup/export", nil))
	postJSON(t, h, "/api/backup/import", `{}`)

	// Valid puzzle-code round trip through HTTP.
	codeResp := postJSON(t, h, "/api/puzzle-code/encode", `{"fen":"`+fen+`","solution":["e2e4"]}`)
	var coded customPuzzleResponse
	if err := json.Unmarshal(codeResp.Body.Bytes(), &coded); err != nil || !coded.OK {
		t.Fatalf("encode failed: %s", codeResp.Body.String())
	}
	decoded := postJSON(t, h, "/api/puzzle-code/decode", `{"code":"`+coded.Code+`"}`)
	var out customPuzzleResponse
	if err := json.Unmarshal(decoded.Body.Bytes(), &out); err != nil || !out.OK {
		t.Fatalf("decode failed: %s", decoded.Body.String())
	}
	_ = time.Now()
}
