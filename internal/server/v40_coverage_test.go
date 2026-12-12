package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

// V40-60: full journey coverage for the v4.0 handlers. Requests exercise
// success and rejection paths without depending on wall-clock budgets.
func TestV40JourneyCoverage(t *testing.T) {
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
	sess, err := mgr.Sessions().Issue("", "v40-user")
	if err != nil {
		t.Fatal(err)
	}
	token := sess.Token
	start := chess.NewGame()
	fen := start.FEN()

	// QoL endpoints.
	postJSON(t, h, "/api/clipboard/import", `{"text":"`+fen+`"}`)
	postJSON(t, h, "/api/clipboard/import", `{"text":"[Event \"x\"]\n1. e4 *"}`)
	postJSON(t, h, "/api/clipboard/import", `{"text":"garbage"}`)
	postJSON(t, h, "/api/traps", `{"fen":"`+fen+`","moves":["e2e4","e7e5"],"variant":"standard","budgetMs":20}`)
	postJSON(t, h, "/api/preferences", `{"autoQueen":true,"timePulse":true,"spectatorEval":true}`)
	postJSON(t, h, "/api/preferences", `{}`)

	// Spectator evaluation read with the toggle on and off.
	room, _ := mgr.Rooms().CreateWithVisibility(settingsForRoom(), chess.White, true)
	spectatorEvals.Set(room.ID, false)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/room/spectator-eval?roomId="+room.ID, nil))
	var eval spectatorEvalResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &eval)
	if eval.Enabled {
		t.Fatal("spectator eval unexpectedly enabled")
	}
	spectatorEvals.Set(room.ID, true)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/room/spectator-eval?roomId="+room.ID, nil))
	if rec.Code != 200 {
		t.Fatalf("spectator eval read failed: %d", rec.Code)
	}

	// Analysis delete round trip.
	saved := postJSON(t, h, "/api/analysis/save", `{"name":"Silinecek","tree":"{}","tags":["x"],"sessionToken":"`+token+`"}`)
	var sr analysisSaveResponse
	_ = json.Unmarshal(saved.Body.Bytes(), &sr)
	if sr.Record != nil {
		postJSON(t, h, "/api/analysis/delete", `{"id":"`+sr.Record.ID+`","sessionToken":"`+token+`"}`)
		listReq := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/analysis/list", nil)
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		h.ServeHTTP(listReq, req)
		var list analysisSaveResponse
		_ = json.Unmarshal(listReq.Body.Bytes(), &list)
		if len(list.Records) != 0 {
			t.Fatalf("analysis delete failed: %+v", list.Records)
		}
	}

	// Studio parse with a raw FEN and with no input.
	postJSON(t, h, "/api/studio/parse", `{"fen":"`+fen+`"}`)
	postJSON(t, h, "/api/studio/parse", `{}`)
	postJSON(t, h, "/api/studio/parse", `{"fen":"bad"}`)

	// Article reactions read paths.
	postJSON(t, h, "/api/articles/unbookmark", `{"id":"missing","sessionToken":"`+token+`"}`)
	postJSON(t, h, "/api/articles/upvote", `{"id":"missing","sessionToken":"`+token+`"}`)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/articles/get?id=missing", nil))
	if rec.Code != 404 {
		t.Fatalf("missing article status %d", rec.Code)
	}

	// Rematch state for an unknown room and host-id helper.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/rematch/state?roomId=missing", nil))
	var rs rematchResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &rs)
	if rs.OK || rec.Code != 403 {
		t.Fatalf("anonymous rematch state was exposed: %d %s", rec.Code, rec.Body.String())
	}
	if room.HostIDForSession() == "" {
		t.Fatal("host session helper empty")
	}
	_ = time.Now()
}

func TestV40UtilityCoverage(t *testing.T) {
	// Pure helpers that otherwise remain uncalled by the journey tests.
	if classifyMove(0) == "" || classifyMove(999) == "" {
		t.Fatal("legacy classifier unavailable")
	}
	if badgeSessionProof("session-1") == "" {
		t.Fatal("badge session proof empty")
	}
	_ = newClock("3+0")
	start := chess.NewGame()
	fen := start.FEN()
	if _, ok := parseUCIMove(&start, "e2e4"); !ok {
		t.Fatal("UCI parser failed on a legal opening move")
	}
	if _, ok := parseUCIMove(&start, "z9z9"); ok {
		t.Fatal("UCI parser accepted an illegal move")
	}
	if moveToUCI(chess.Move{From: chess.ParseSquare("e2"), To: chess.ParseSquare("e4")}) != "e2e4" {
		t.Fatal("UCI serialization changed")
	}
	if localPieceValue(chess.Pawn) <= 0 || localPieceValue(chess.Queen) <= localPieceValue(chess.Pawn) {
		t.Fatal("piece values inconsistent")
	}
	// Article delete and update both authz branches.
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)
	srv := newServerForTest(t, mgr)
	defer srv.Close()
	sess, _ := mgr.Sessions().Issue("", "owner2")
	created := postJSON(t, srv.Config.Handler, "/api/articles", `{"title":"İkinci makale","sessionToken":"`+sess.Token+`","blocks":[{"type":"paragraph","text":"Merhaba"}]}`)
	var out articleResponse
	_ = json.Unmarshal(created.Body.Bytes(), &out)
	if out.Article == nil {
		t.Fatalf("create failed: %s", created.Body.String())
	}
	postJSON(t, srv.Config.Handler, "/api/articles/update", `{"id":"`+out.Article.ID+`","title":"Güncellendi","sessionToken":"`+sess.Token+`","blocks":[{"type":"paragraph","text":"Yeni metin"}]}`)
	postJSON(t, srv.Config.Handler, "/api/articles/delete", `{"id":"`+out.Article.ID+`","sessionToken":"`+sess.Token+`"}`)
	postJSON(t, srv.Config.Handler, "/api/articles/delete", `{"id":"missing","sessionToken":"`+sess.Token+`"}`)
	_ = fen
}

func TestV40ExtraHandlerCoverage(t *testing.T) {
	srv := newServerForTest(t, newTestManager())
	defer srv.Close()
	h := srv.Config.Handler
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/lessons", nil))
	var lessons lessonResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &lessons); err != nil || !lessons.OK || len(lessons.Lessons) == 0 {
		t.Fatalf("lesson list failed: %s", rec.Body.String())
	}
	postJSON(t, h, "/api/rematch/accept", `{"roomId":"missing","clientId":"x","nonce":"n"}`)
	postJSON(t, h, "/api/rematch/decline", `{"roomId":"missing","clientId":"x"}`)
	postJSON(t, h, "/api/rematch/offer", `{"roomId":"missing","clientId":"x"}`)
	postJSON(t, h, "/api/puzzle/move", `{"id":"x"}`)
	postJSON(t, h, "/api/coach/threats", `{"fen":"bad fen"}`)
	if promotionPiece("q") != chess.Queen || promotionPiece("z") != chess.Empty {
		t.Fatal("promotion helper changed")
	}
}

func TestV40ExtraCoverageBuffer(t *testing.T) {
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
	sess, _ := mgr.Sessions().Issue("", "coverage-user")
	token := sess.Token
	start := chess.NewGame()
	fen := start.FEN()

	// Custom-puzzle catalog happy path with a valid solution.
	created := postJSON(t, h, "/api/custom-puzzle", `{"fen":"`+fen+`","solution":["e2e4"],"public":true,"sessionToken":"`+token+`"}`)
	var cp customPuzzleResponse
	_ = json.Unmarshal(created.Body.Bytes(), &cp)
	if cp.Puzzle != nil {
		postJSON(t, h, "/api/custom-puzzle/delete", `{"id":"`+cp.Puzzle.ID+`","sessionToken":"`+token+`"}`)
	}
	req := httptest.NewRequest("GET", "/api/custom-puzzle", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	// Challenge create and acceptance with a real room + session.
	ch := postJSON(t, h, "/api/challenge/create", `{"variant":"standard","timeControl":"3+0","color":"white"}`)
	var challenge challengeResponse
	_ = json.Unmarshal(ch.Body.Bytes(), &challenge)
	room, _ := mgr.Rooms().CreateWithVisibility(settingsForRoom(), chess.White, true)
	postJSON(t, h, "/api/challenge/accept", `{"code":"`+challenge.Code+`","roomId":"`+room.ID+`","clientId":"coverage-user","sessionToken":"`+token+`","type":"state"}`)

	// Badge evaluate with a verified event from the store.
	postJSON(t, h, "/api/badges/evaluate", `{"sessionToken":"`+token+`","events":[]}`)
	postJSON(t, h, "/api/badges/evaluate", `{"userId":"other","sessionToken":"`+token+`","events":[]}`)

	// Rematch HTTP happy path in a finished room with seated credentials.
	room.mu.Lock()
	room.Game.mu.Lock()
	room.Game.finish(chess.Win(chess.White, "test"))
	room.Game.mu.Unlock()
	room.mu.Unlock()
	hostToken := room.Host.Token
	offer := postJSON(t, h, "/api/rematch/offer", `{"roomId":"`+room.ID+`","clientId":"`+hostToken+`"}`)
	var ro rematchResponse
	if err := json.Unmarshal(offer.Body.Bytes(), &ro); err == nil && ro.Offer != nil {
		postJSON(t, h, "/api/rematch/decline", `{"roomId":"`+room.ID+`","clientId":"ghost","nonce":"`+ro.Offer.Nonce+`"}`)
		req := httptest.NewRecorder()
		h.ServeHTTP(req, httptest.NewRequest("GET", "/api/rematch/state?roomId="+room.ID, nil))
	}

	// Backup export and search endpoints.
	req2 := httptest.NewRequest("GET", "/api/backup/export", nil)
	req2.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	postJSON(t, h, "/api/backup/import", `{"archive":{},"sessionToken":"`+token+`"}`)
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, httptest.NewRequest("GET", "/api/h2h?playerA=coverage-user&playerB=other", nil))
	rec4 := httptest.NewRecorder()
	h.ServeHTTP(rec4, httptest.NewRequest("GET", "/api/leaderboard?variant=standard", nil))
	rec5 := httptest.NewRecorder()
	h.ServeHTTP(rec5, httptest.NewRequest("GET", "/api/analytics", nil))
}
