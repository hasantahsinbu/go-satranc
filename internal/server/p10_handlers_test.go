package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go-satranc/internal/lan"
	"go-satranc/internal/storage"
)

func cookieRequest(method, path, body, token string) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	}
	return req
}

func TestVariantHandlerFullSurface(t *testing.T) {
	h := APIHandler(newTestManager())
	spec := `{"schemaVersion":1,"name":"Altılı","board":{"width":6,"height":6},"pieces":[],"startFEN":"r3kr/pppppp/6/6/PPPPPP/R3KR w - - 0 1","winConditions":[{"type":"checkmate"}],"drawConditions":[{"type":"stalemate"}],"castling":{"enabled":false},"promotion":{"enabled":true,"ranks":[6],"pieces":["Q","R","B","N"]},"drop":false}`
	rec := postJSON(t, h, "/api/variant/validate", `{"spec":`+spec+`}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("validate %d", rec.Code)
	}
	rec = postJSON(t, h, "/api/variant/create", `{"public":true,"spec":`+spec+`}`)
	var created struct{ ID, ShareCode string }
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if rec.Code != http.StatusOK || created.ID == "" {
		t.Fatalf("create %d: %s", rec.Code, rec.Body.String())
	}
	for _, path := range []string{"/api/variants", "/api/variant/get?id=" + created.ID} {
		r := httptest.NewRecorder()
		h.ServeHTTP(r, httptest.NewRequest(http.MethodGet, path, nil))
		if r.Code != http.StatusOK {
			t.Fatalf("%s: %d", path, r.Code)
		}
	}
	rec = postJSON(t, h, "/api/variant/encode", spec)
	if rec.Code != http.StatusOK {
		t.Fatalf("encode %d", rec.Code)
	}
	var code struct{ ShareCode string }
	_ = json.Unmarshal(rec.Body.Bytes(), &code)
	rec = postJSON(t, h, "/api/variant/decode", `{"code":"`+code.ShareCode+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("decode %d: %s", rec.Code, rec.Body.String())
	}
	rec = postJSON(t, h, "/api/variant/delete", `{"id":"`+created.ID+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete %d: %s", rec.Code, rec.Body.String())
	}
}

func TestLeagueQuestAndCoachHTTPHandlers(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := NewManagerWithConfig("internal", "")
	mgr.SetStore(store)
	user, sess, err := mgr.Accounts().Register("http-league", "Password123!", "http@example.test")
	if err != nil {
		t.Fatal(err)
	}
	token := sess.Token
	join := HandleLeagueJoin(mgr)
	rec := httptest.NewRecorder()
	join(rec, cookieRequest(http.MethodPost, "/api/leagues/join", `{}`, token))
	if rec.Code != http.StatusOK {
		t.Fatalf("join %d: %s", rec.Code, rec.Body.String())
	}
	for name, fn := range map[string]http.HandlerFunc{
		"me":        HandleLeagueMe(mgr),
		"standings": HandleLeagueStandings(mgr),
		"history":   HandleLeagueHistory(mgr),
		"config":    HandleLeagueConfig(mgr),
		"quests":    HandleQuestsToday(mgr),
	} {
		rec := httptest.NewRecorder()
		fn(rec, cookieRequest(http.MethodGet, "/api/leagues/me", "", token))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	// Complete a deterministic quest through the authoritative hook, then
	// claim it over HTTP and reject the duplicate.
	today := mgr.Quests().Today(user.ID)
	if len(today) == 0 {
		t.Fatal("no quests")
	}
	qid, _ := today[0]["id"].(string)
	metric, _ := today[0]["metric"].(string)
	target, _ := today[0]["target"].(int)
	mgr.Quests().RecordEvent(user.ID, metric, target)
	claim := HandleQuestsClaim(mgr)
	rec = httptest.NewRecorder()
	claim(rec, cookieRequest(http.MethodPost, "/api/quests/claim", `{"questId":"`+qid+`"}`, token))
	if rec.Code != http.StatusOK {
		t.Fatalf("claim %d: %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	claim(rec, cookieRequest(http.MethodPost, "/api/quests/claim", `{"questId":"`+qid+`"}`, token))
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate claim %d", rec.Code)
	}
	// Coach error paths.
	coach := HandleCoachReport(mgr)
	for body, want := range map[string]int{
		`{}`:                   http.StatusBadRequest,
		`{"gameId":"missing"}`: http.StatusNotFound,
		`{"pgn":"zzz"}`:        http.StatusUnprocessableEntity,
	} {
		rec := httptest.NewRecorder()
		coach(rec, cookieRequest(http.MethodPost, "/api/coach/report", body, token))
		if rec.Code != want {
			t.Fatalf("coach body %s -> %d, want %d (%s)", body, rec.Code, want, rec.Body.String())
		}
	}
}

func TestStudioHTTPHandlersAndCodec(t *testing.T) {
	mgr := newTestManager()
	body := `{"fen":"7k/8/5KQ1/8/8/8/8/8 w - - 0 1","solution":["g6g7"],"title":"HTTP Studio","theme":"mateIn1","public":true}`
	validate := HandleStudioValidate(mgr)
	rec := httptest.NewRecorder()
	validate(rec, cookieRequest(http.MethodPost, "/api/puzzle-studio/validate", body, ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("validate %d: %s", rec.Code, rec.Body.String())
	}
	publish := HandleStudioPublish(mgr)
	rec = httptest.NewRecorder()
	publish(rec, cookieRequest(http.MethodPost, "/api/puzzle-studio/publish", body, ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("publish %d: %s", rec.Code, rec.Body.String())
	}
	var out struct{ ID string }
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	for name, fn := range map[string]http.HandlerFunc{
		"mine": HandleStudioMine(mgr),
		"get":  HandleStudioGet(mgr),
	} {
		path := "/api/puzzle-studio/mine"
		if name == "get" {
			path = "/api/puzzle-studio/get?id=" + out.ID
		}
		rec := httptest.NewRecorder()
		fn(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %d: %s", name, rec.Code, rec.Body.String())
		}
	}
	deleteStudio := HandleStudioDelete(mgr)
	rec = httptest.NewRecorder()
	deleteStudio(rec, cookieRequest(http.MethodPost, "/api/puzzle-studio/delete", `{"id":"`+out.ID+`"}`, ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("delete %d: %s", rec.Code, rec.Body.String())
	}
}

func TestScannerLANClusterTB5Handlers(t *testing.T) {
	tb5rec := httptest.NewRecorder()
	HandleTB5Status(tb5rec, httptest.NewRequest(http.MethodGet, "/api/tablebase/tb5/status", nil))
	if tb5rec.Code != http.StatusOK {
		t.Fatalf("tb5 status %d", tb5rec.Code)
	}
	lanRec := httptest.NewRecorder()
	HandleLANPeers(nil)(lanRec, httptest.NewRequest(http.MethodGet, "/api/lan/peers", nil))
	if lanRec.Code != http.StatusOK {
		t.Fatalf("lan peers %d", lanRec.Code)
	}
	statusRec := httptest.NewRecorder()
	HandleLANStatus(nil)(statusRec, httptest.NewRequest(http.MethodGet, "/api/lan/status", nil))
	if statusRec.Code != http.StatusOK {
		t.Fatalf("lan status %d", statusRec.Code)
	}
	clusterRec := httptest.NewRecorder()
	HandleClusterStatus(nil)(clusterRec, httptest.NewRequest(http.MethodGet, "/api/cluster/status", nil))
	if clusterRec.Code != http.StatusOK {
		t.Fatalf("cluster status %d", clusterRec.Code)
	}
}

func TestP10SmallErrorBranches(t *testing.T) {
	mgr := newTestManager()
	cases := []struct {
		name string
		fn   http.HandlerFunc
		req  *http.Request
		want int
	}{
		{"tb5 status method", HandleTB5Status, httptest.NewRequest(http.MethodPost, "/api/tablebase/tb5/status", nil), http.StatusMethodNotAllowed},
		{"tb5 generate method", HandleTB5Generate, httptest.NewRequest(http.MethodGet, "/api/tablebase/tb5/generate", nil), http.StatusMethodNotAllowed},
		{"tb5 generate remote", HandleTB5Generate, httptest.NewRequest(http.MethodPost, "/api/tablebase/tb5/generate", strings.NewReader(`{}`)), http.StatusForbidden},
		{"cluster method", HandleClusterStatus(nil), httptest.NewRequest(http.MethodPost, "/api/cluster/status", nil), http.StatusMethodNotAllowed},
		{"lan peers method", HandleLANPeers(nil), httptest.NewRequest(http.MethodPost, "/api/lan/peers", nil), http.StatusMethodNotAllowed},
		{"lan status method", HandleLANStatus(nil), httptest.NewRequest(http.MethodPost, "/api/lan/status", nil), http.StatusMethodNotAllowed},
		{"scanner method", HandleScannerClassify, httptest.NewRequest(http.MethodGet, "/api/scanner/classify", nil), http.StatusMethodNotAllowed},
		{"leagues tier", HandleLeagueStandings(mgr), httptest.NewRequest(http.MethodGet, "/api/leagues/standings?tier=9", nil), http.StatusBadRequest},
		{"leagues limit", HandleLeagueStandings(mgr), httptest.NewRequest(http.MethodGet, "/api/leagues/standings?limit=0", nil), http.StatusBadRequest},
		{"quest claim bad", HandleQuestsClaim(mgr), cookieRequest(http.MethodPost, "/api/quests/claim", `{}`, ""), http.StatusUnauthorized},
		{"studio get missing", HandleStudioGet(mgr), httptest.NewRequest(http.MethodGet, "/api/puzzle-studio/get", nil), http.StatusBadRequest},
		{"studio get unknown", HandleStudioGet(mgr), httptest.NewRequest(http.MethodGet, "/api/puzzle-studio/get?id=missing", nil), http.StatusNotFound},
		{"studio delete missing", HandleStudioDelete(mgr), cookieRequest(http.MethodPost, "/api/puzzle-studio/delete", `{}`, ""), http.StatusBadRequest},
		{"variant decode bad", http.HandlerFunc(HandleVariantDecode), cookieRequest(http.MethodPost, "/api/variant/decode", `{}`, ""), http.StatusBadRequest},
		{"variant validate bad", http.HandlerFunc(HandleVariantValidate), cookieRequest(http.MethodPost, "/api/variant/validate", `{}`, ""), http.StatusOK},
		{"variant game state missing", func(w http.ResponseWriter, r *http.Request) { HandleVariantGameState(w, r, mgr) }, httptest.NewRequest(http.MethodGet, "/api/variant-game/state", nil), http.StatusBadRequest},
		{"variant game state unknown", func(w http.ResponseWriter, r *http.Request) { HandleVariantGameState(w, r, mgr) }, httptest.NewRequest(http.MethodGet, "/api/variant-game/state?gameId=missing", nil), http.StatusNotFound},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		tc.fn(rec, tc.req)
		if rec.Code != tc.want {
			t.Errorf("%s: %d, want %d (%s)", tc.name, rec.Code, tc.want, rec.Body.String())
		}
	}
}

func TestStudioRejectsUnsafeTagsAndVariantMismatch(t *testing.T) {
	base := puzzleStudioRequest{
		FEN: "7k/8/5KQ1/8/8/8/8/8 w - - 0 1", Solution: []string{"g6g7"},
		Title: "Studio", Theme: "mateIn1", Variant: "standard",
	}
	if _, _, err := studioValidate(nil, "owner", base); err != nil {
		t.Fatalf("baseline studio puzzle: %v", err)
	}
	tooMany := base
	for i := 0; i < 13; i++ {
		tooMany.Tags = append(tooMany.Tags, "tag")
	}
	if _, _, err := studioValidate(nil, "owner", tooMany); err == nil {
		t.Fatal("thirteen tags accepted")
	}
	unsafe := base
	unsafe.Tags = []string{"<script>alert(1)</script>"}
	if _, _, err := studioValidate(nil, "owner", unsafe); err == nil {
		t.Fatal("markup tag accepted")
	}
	mismatch := base
	mismatch.Variant = "standard"
	mismatch.FEN = "7k/8/5KQ1/8/8/8/8/8 w - - 0 1 +atomic"
	if _, _, err := studioValidate(nil, "owner", mismatch); err == nil {
		t.Fatal("atomic FEN labelled standard accepted")
	}
	custom := base
	custom.Variant = "custom:10x8"
	if _, _, err := studioValidate(nil, "owner", custom); err == nil {
		t.Fatal("unknown custom variant accepted")
	}
}

func TestP10MoreHandlerBranches(t *testing.T) {
	// TB5 loopback token path.
	t.Setenv("GO_SATRANC_TB5_TOKEN", "local")
	req := httptest.NewRequest(http.MethodPost, "/api/tablebase/tb5/generate", strings.NewReader(`{"materials":["BAD"]}`))
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("X-TB5-Token", "local")
	rec := httptest.NewRecorder()
	HandleTB5Generate(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("tb5 generate unknown material %d: %s", rec.Code, rec.Body.String())
	}
	// LAN with a real (stopped) service covers the enabled projection.
	svc, err := lan.New(lan.Config{Name: "handler-test", Port: 8080, DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	rec = httptest.NewRecorder()
	HandleLANPeers(svc)(rec, httptest.NewRequest(http.MethodGet, "/api/lan/peers", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("lan peers %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	HandleLANStatus(svc)(rec, httptest.NewRequest(http.MethodGet, "/api/lan/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("lan status %d", rec.Code)
	}
	// Variant get/list/delete misses.
	mgr := newTestManager()
	for name, fn := range map[string]http.HandlerFunc{
		"get":  func(w http.ResponseWriter, r *http.Request) { HandleVariantGet(w, r, mgr) },
		"game": func(w http.ResponseWriter, r *http.Request) { HandleVariantGameMove(w, r, mgr) },
	} {
		rec := httptest.NewRecorder()
		fn(rec, cookieRequest(http.MethodGet, "/api/x", `{}`, ""))
		if rec.Code < 400 {
			t.Fatalf("%s unexpectedly succeeded: %d", name, rec.Code)
		}
	}
	// Studio unknown delete.
	rec = httptest.NewRecorder()
	HandleStudioDelete(mgr)(rec, cookieRequest(http.MethodPost, "/api/puzzle-studio/delete", `{"id":"missing"}`, ""))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("studio delete missing %d", rec.Code)
	}
	// League me for an authenticated but not-joined account.
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	m2 := NewManagerWithConfig("internal", "")
	m2.SetStore(store)
	_, sess, err := m2.Accounts().Register("not-joined", "Password123!", "nj@example.test")
	if err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	HandleLeagueMe(m2)(rec, cookieRequest(http.MethodGet, "/api/leagues/me", "", sess.Token))
	if rec.Code != http.StatusOK {
		t.Fatalf("league me not joined %d", rec.Code)
	}
}

func TestP10MethodAndMissingBranches(t *testing.T) {
	mgr := newTestManager()
	check := func(name string, fn http.HandlerFunc, req *http.Request, want int) {
		rec := httptest.NewRecorder()
		fn(rec, req)
		if rec.Code != want {
			t.Errorf("%s: %d want %d (%s)", name, rec.Code, want, rec.Body.String())
		}
	}
	check("variant delete missing", func(w http.ResponseWriter, r *http.Request) { HandleVariantDelete(w, r, mgr) },
		cookieRequest(http.MethodPost, "/api/variant/delete", `{"id":"missing"}`, ""), http.StatusNotFound)
	check("variant get empty", func(w http.ResponseWriter, r *http.Request) { HandleVariantGet(w, r, mgr) },
		httptest.NewRequest(http.MethodGet, "/api/variant/get", nil), http.StatusBadRequest)
	check("variant game new empty", func(w http.ResponseWriter, r *http.Request) { HandleVariantGameNew(w, r, mgr) },
		cookieRequest(http.MethodPost, "/api/variant-game/new", `{}`, ""), http.StatusBadRequest)
	check("studio mine method", HandleStudioMine(mgr), httptest.NewRequest(http.MethodPost, "/api/puzzle-studio/mine", nil), http.StatusMethodNotAllowed)
	check("coach method", HandleCoachReport(mgr), httptest.NewRequest(http.MethodGet, "/api/coach/report", nil), http.StatusMethodNotAllowed)
	check("league config method", HandleLeagueConfig(mgr), httptest.NewRequest(http.MethodPost, "/api/leagues/config", nil), http.StatusMethodNotAllowed)
	check("cluster jobs method", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The route arm itself is exercised through APIHandler in the inventory
		// test; this covers the nil-master projection.
		HandleClusterStatus(nil)(w, r)
	}), httptest.NewRequest(http.MethodGet, "/api/cluster/status", nil), http.StatusOK)
}

func TestP10SuccessAndValidationBranches(t *testing.T) {
	h := APIHandler(newTestManager())
	// Invalid variant create body.
	rec := postJSON(t, h, "/api/variant/create", `{}`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("variant create empty = %d", rec.Code)
	}
	// Invalid encode/decode.
	rec = postJSON(t, h, "/api/variant/encode", `{}`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("variant encode empty = %d", rec.Code)
	}
	// Encode/decode a valid share code and then read game state.
	spec := `{"schemaVersion":1,"name":"Altılı","board":{"width":6,"height":6},"pieces":[],"startFEN":"r3kr/pppppp/6/6/PPPPPP/R3KR w - - 0 1","winConditions":[{"type":"checkmate"}],"drawConditions":[],"castling":{"enabled":false},"promotion":{"enabled":true,"ranks":[6],"pieces":["Q","R","B","N"]},"drop":false}`
	rec = postJSON(t, h, "/api/variant/create", `{"public":true,"spec":`+spec+`}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("create valid = %d", rec.Code)
	}
	var code struct{ ShareCode string }
	_ = json.Unmarshal(rec.Body.Bytes(), &code)
	rec = postJSON(t, h, "/api/variant-game/new", `{"shareCode":"`+code.ShareCode+`","side":"white","difficulty":"1"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("variant game new = %d: %s", rec.Code, rec.Body.String())
	}
	var st CustomGameState
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if st.GameID == "" {
		t.Fatal("no custom game id")
	}
	stateRec := httptest.NewRecorder()
	HandleVariantGameState(stateRec, httptest.NewRequest(http.MethodGet, "/api/variant-game/state?gameId="+st.GameID, nil), newTestManager())
	if stateRec.Code != http.StatusOK {
		t.Errorf("variant state = %d", stateRec.Code)
	}
	// Studio get/delete wrong method and unknown id.
	mgr := newTestManager()
	rec = httptest.NewRecorder()
	HandleStudioGet(mgr)(rec, httptest.NewRequest(http.MethodPost, "/api/puzzle-studio/get?id=x", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("studio get method = %d", rec.Code)
	}
	// League join wrong method and history unauthenticated.
	rec = httptest.NewRecorder()
	HandleLeagueJoin(mgr)(rec, httptest.NewRequest(http.MethodGet, "/api/leagues/join", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("league join method = %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	HandleLeagueHistory(mgr)(rec, httptest.NewRequest(http.MethodGet, "/api/leagues/history", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("league history guest = %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	HandleQuestsClaim(mgr)(rec, cookieRequest(http.MethodPost, "/api/quests/claim", `{"questId":"missing"}`, ""))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("quest claim guest = %d", rec.Code)
	}
}

func TestVariantPrivateAuthorization(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := NewManagerWithConfig("internal", "")
	mgr.SetStore(store)
	_, ownerSess, err := mgr.Accounts().Register("variant-owner", "Password123!", "vo@example.test")
	if err != nil {
		t.Fatal(err)
	}
	_, otherSess, err := mgr.Accounts().Register("variant-other", "Password123!", "vx@example.test")
	if err != nil {
		t.Fatal(err)
	}
	h := APIHandler(mgr)
	spec := `{"schemaVersion":1,"name":"Gizli","board":{"width":6,"height":6},"pieces":[],"startFEN":"r3kr/pppppp/6/6/PPPPPP/R3KR w - - 0 1","winConditions":[{"type":"checkmate"}],"drawConditions":[],"castling":{"enabled":false},"promotion":{"enabled":true,"ranks":[6],"pieces":["Q"]},"drop":false}`
	rec := httptest.NewRecorder()
	req := cookieRequest(http.MethodPost, "/api/variant/create", `{"public":false,"spec":`+spec+`}`, ownerSess.Token)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("private create %d: %s", rec.Code, rec.Body.String())
	}
	var created struct{ ID string }
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	// Anonymous and foreign accounts cannot read the private draft.
	for _, token := range []string{"", otherSess.Token} {
		rec := httptest.NewRecorder()
		req := cookieRequest(http.MethodGet, "/api/variant/get?id="+created.ID, "", token)
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("private get token %q -> %d", token, rec.Code)
		}
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, cookieRequest(http.MethodGet, "/api/variant/get?id="+created.ID, "", ownerSess.Token))
	if rec.Code != http.StatusOK {
		t.Fatalf("owner get %d: %s", rec.Code, rec.Body.String())
	}
	// Foreign delete is forbidden.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, cookieRequest(http.MethodPost, "/api/variant/delete", `{"id":"`+created.ID+`"}`, otherSess.Token))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("foreign delete %d", rec.Code)
	}
}
