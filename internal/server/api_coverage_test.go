package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// apiRouteCase ties one routed /api/ case to a test that exercises it. The
// inventory test below fails if a route is removed from the router or if its
// covering test is deleted, so coverage cannot silently rot.
type apiRouteCase struct {
	name     string // human-readable method + path pattern
	fragment string // unique fragment of the dispatch call in handlers.go
	test     string // covering test function
}

var apiRouteCases = []apiRouteCase{
	{"POST /api/new + /api/newgame", "handleNewGame(w, r, mgr)", "TestNewGameAliasStillWorks"},
	{"POST /api/move", "handleMove(w, r, mgr)", "TestQuietMateAtHalfmove100IsNotDraw"},
	{"GET /api/state", "handleState(w, r, mgr)", "TestGetStateDoesNotMutateGame"},
	{"GET /api/pgn", "handlePGN(w, r, mgr)", "TestPGNEndpointReturnsPGN"},
	{"GET /api/eval", "handleEval(w, r, mgr)", "TestEvalFENEndpointReturnsBestMove"},
	{"POST /api/rematch", "handleRematch(w, r, mgr)", "TestRematchClearsBerserkFlags"},
	{"POST /api/abort", "handleAbort(w, r, mgr)", "TestAbortEndpoint"},
	{"POST /api/claim", "handleClaimDraw(w, r, mgr)", "TestThreefoldIsClaimableFivefoldAutomatic"},
	{"GET /api/puzzles/random", "handleRandomPuzzle(w, r, mgr)", "TestRandomPuzzleEndpointServesVerifiedPuzzle"},
	{"GET /api/puzzles/generated", "handleGeneratedPuzzles(w, r, mgr)", "TestGeneratedPuzzleEndpoints"},
	{"DELETE /api/puzzles/generated", "handleGeneratedPuzzleDelete(w, r, mgr)", "TestGeneratedPuzzleEndpoints"},
	{"POST /api/puzzle/move", "handlePuzzleMove(w, r, mgr)", "TestPuzzleEndpoints"},
	{"POST /api/puzzle/hint", "handlePuzzleHint(w, r, mgr)", "TestPuzzleEndpoints"},
	{"GET /api/arenas", "handleArenaList(w, r, mgr)", "TestArenasListEndpoint"},
	{"POST /api/arena/create", "handleArenaCreate(w, r, mgr)", "TestArenaCreateStateAndLeaveEndpoints"},
	{"POST /api/arena/join", "handleArenaJoin(w, r, mgr)", "TestArenaSeatHTTPRequiresIdentity"},
	{"GET /api/arena/state", "handleArenaState(w, r, mgr)", "TestTournamentHostAuthorization"},
	{"GET /api/arena/events", "handleArenaEvents(w, r, mgr)", "TestSSELiveAllEndpoints"},
	{"POST /api/arena/seat", "handleArenaSeat(w, r, mgr)", "TestArenaSeatHTTPRequiresIdentity"},
	{"POST /api/tournaments", "handleTournamentCreate(w, r, mgr)", "TestTournamentCreateRejectsUnauthenticatedHost"},
	{"POST /api/tournaments/{id}/settings", "handleTournamentSettings(w, r, mgr)", "TestTournamentHostAuthorization"},
	{"POST /api/tournaments/{id}/{action}", "handleTournamentAction(w, r, mgr)", "TestTournamentCreateSettingsAndActions"},
	{"POST /api/arenas/{id}/leave", "handleArenaLeave(w, r, mgr)", "TestArenaCreateStateAndLeaveEndpoints"},
	{"POST /api/editor/validate-fen", "handleValidateFEN(w, r)", "TestEditorValidateFENEndpoint"},
	{"POST /api/editor/start-from-fen", "handleStartFromFEN(w, r, mgr)", "TestEditorRoomClampsClockSettings"},
	{"POST /api/analyze/graph", "handleAnalysisGraph(w, r, mgr)", "TestAnalysisGraphEndpoint"},
	{"POST /api/analyze", "handleAnalyze(w, r)", "TestAnalyzeEndpoint"},
	{"POST /api/analyze/position", "handleAnalyzePosition(w, r)", "TestAnalyzePositionEndpointMultiPV"},
	{"POST /api/analyze/mistakes", "handleAnalyzeMistakes(w, r)", "TestAnalyzeMistakesEndpointReplaysBlunder"},
	{"GET /api/opening/explorer", "handleOpeningExplorer(w, r, mgr)", "TestOpeningExplorerEndpoint"},
	{"GET /api/endgame/drills", "handleEndgameDrills(w, r)", "TestEndgameDrillsEndpointFiltersVariant"},
	{"POST /api/endgame/verify", "handleEndgameVerify(w, r)", "TestEndgameVerifyEndpointSolvesDrill"},
	{"POST /api/auth/register", "handleAuthRegister(w, r, mgr)", "TestAuthRegisterLoginMeLogoutHTTP"},
	{"POST /api/auth/login", "handleAuthLogin(w, r, mgr)", "TestAuthRegisterLoginMeLogoutHTTP"},
	{"POST /api/auth/me", "handleAuthMe(w, r, mgr)", "TestAuthRegisterLoginMeLogoutHTTP"},
	{"POST /api/auth/logout", `"/api/auth/logout"`, "TestLogoutAlwaysClearsCookieAndReportsGuest"},
	{"POST /api/logout", `"/api/logout"`, "TestAJAXLogoutEndpointClearsCookieAndGuestState"},
	{"GET /api/me", "handleMe(w, r, mgr)", "TestAuthRegisterLoginMeLogoutHTTP"},
	{"POST /api/ratings/me", "handleRatingsMe(w, r, mgr)", "TestRatingsAPIExposure"},
	{"GET /api/ratings", "handleRatingsPublic(w, r, mgr)", "TestRatingsAPIExposure"},
	{"POST /api/matchmaking/join", "handleMatchmakingJoin(w, r, mgr)", "TestMatchmakingAPIJoinsAndPairsPlayers"},
	{"POST /api/matchmaking/leave", "handleMatchmakingLeave(w, r, mgr)", "TestMatchmakingAPILeaveCancelsSearch"},
	{"POST /api/matchmaking/poll", "handleMatchmakingPoll(w, r, mgr)", "TestMatchmakingAPIJoinsAndPairsPlayers"},
	{"POST /api/analysis/move", "handleAnalysisMove(w, r)", "TestAnalysisMoveEndpoint"},
	{"POST /api/games/{id}/berserk", "handleBerserk(w, r, mgr)", "TestBerserkEndpoint"},
	{"GET /api/config", "handleConfig(w, r, mgr)", "TestConfigAndTokenEndpoints"},
	{"GET /api/metrics", "handleMetrics(w, r, mgr)", "TestHealthAndMetricsEndpoints"},
	{"GET /api/ably-token", "handleAblyToken(w, r, mgr)", "TestAblyTokenCapabilitiesAreScoped"},
	{"POST /api/room/create", "handleRoomCreate(w, r, mgr)", "TestRoomAPIEndpoints"},
	{"POST /api/room/join", "handleRoomJoin(w, r, mgr)", "TestRoomAPIEndpoints"},
	{"POST /api/room/start", "handleRoomStart(w, r, mgr)", "TestRoomAPIEndpoints"},
	{"POST /api/room/move", "handleRoomMove(w, r, mgr)", "TestRoomAPIEndpoints"},
	{"POST /api/room/action", "handleRoomAction(w, r, mgr)", "TestRoomAPIEndpoints"},
	{"POST /api/room/ping", "handleRoomPing(w, r, mgr)", "TestRoomPingSignalStateLeaveEndpoints"},
	{"POST /api/room/reclaim", "handleRoomReclaim(w, r, mgr)", "TestRoomSeatCredentialsRequired"},
	{"POST /api/room/signal", "handleRoomSignal(w, r, mgr)", "TestRoomPingSignalStateLeaveEndpoints"},
	{"POST /api/rooms/{id}/leave", "handleRoomLeave(w, r, mgr)", "TestRoomPingSignalStateLeaveEndpoints"},
	{"GET /api/room/state", "handleRoomState(w, r, mgr)", "TestRoomPingSignalStateLeaveEndpoints"},
	{"GET /api/rooms", "handleLobbyList(w, r, mgr)", "TestLobbyListsPublicRoomsOnly"},
	{"POST /api/rooms/{id}/spectate", "handleSpectate(w, r, mgr)", "TestSpectatorIsReadOnlyAndCleanedUp"},
	{"PATCH /api/game/{id}/difficulty", "handleSetDifficulty(w, r, mgr)", "TestDifficultyPatchContract"},
	{"POST /api/rooms/{id}/chat", "handleChat(w, r, mgr)", "TestChatSuccessResponseHasNoEmptyFields"},
	{"POST /api/rooms/{id}/gift-time", "handleGiftTime(w, r, mgr)", "TestGiftTimeRequiresActiveRoom"},
	{"GET /api/room/events", "handleRoomEvents(w, r, mgr)", "TestRoomEventsSSE"},
	{"GET /api/rooms/{id}/stream", "handleRoomStream(w, r, mgr)", "TestRoomStreamEndpoint"},
	{"GET /api/analytics", "handleAnalytics(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"POST /api/auth/logout (router arm)", `"/api/auth/logout"`, "TestAPIRouteCoverageRequests"},
	{"GET /api/export", "handleExport(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"GET /api/tactics/motifs", "handleTacticsMotifs(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"GET /api/tactics/puzzles", "handleTacticsPuzzles(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"POST /api/tactics/result", "handlePuzzleResult(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"GET /api/tactics/progress", "handlePuzzleProgress(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"GET /api/repertoire", "handleRepertoireList(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"POST /api/repertoire", "handleRepertoireSave(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"POST /api/repertoire/import", "handleRepertoireImport(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"GET /api/repertoire/export", "handleRepertoireExport(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"POST /api/repertoire/delete", "handleRepertoireDelete(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"POST /api/repertoire/review", "handleReviewSubmit(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"GET /api/repertoire/review", "handleReviewList(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"GET /api/repertoire/hint", "handleReviewHint(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"GET /api/study", "handleStudyList(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"GET /api/study/get", "handleStudyGet(w, r, mgr)", "TestStudyGetChapterTreeAndBounds"},
	{"POST /api/study", "handleStudySave(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"POST /api/study/share", "handleStudyShare(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"GET /api/study/shared", "handleStudyShared(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"POST /api/study/delete", "handleStudyDelete(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"POST /api/room/premove", "handleRoomPremove(w, r, mgr, false)", "TestAPIRouteCoverageRequests"},
	{"POST /api/room/premove/cancel", "handleRoomPremove(w, r, mgr, true)", "TestAPIRouteCoverageRequests"},
	{"POST /api/room/takeback", "handleRoomTakeback(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"GET /api/tv/featured", "handleTVFeatured(w, r, mgr)", "TestTVSelectionAndSnapshotPrivacy"},
	{"GET /api/tv/events", "handleTVEvents(w, r, mgr)", "TestTVSSEFramesAndReactionIsolation"},
	{"POST /api/tv/reaction", "handleTVReaction(w, r, mgr)", "TestTVSSEFramesAndReactionIsolation"},
	{"GET /api/tablebase/tb5/status", "HandleTB5Status(w, r)", "TestAPIRouteCoverageRequests"},
	{"POST /api/tablebase/tb5/generate", "HandleTB5Generate(w, r)", "TestAPIRouteCoverageRequests"},
	{"POST /api/variant/validate", "HandleVariantValidate(w, r)", "TestAPIRouteCoverageRequests"},
	{"POST /api/variant/create", "HandleVariantCreate(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"GET /api/variant/get", "HandleVariantGet(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"GET /api/variants", "HandleVariantsList(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"POST /api/variant/delete", "HandleVariantDelete(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"POST /api/variant/encode", "HandleVariantEncode(w, r)", "TestAPIRouteCoverageRequests"},
	{"POST /api/variant/decode", "HandleVariantDecode(w, r)", "TestAPIRouteCoverageRequests"},
	{"POST /api/variant-game/new", "HandleVariantGameNew(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"POST /api/variant-game/move", "HandleVariantGameMove(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"GET /api/variant-game/state", "HandleVariantGameState(w, r, mgr)", "TestAPIRouteCoverageRequests"},
	{"GET /api/cluster/status", "HandleClusterStatus(mgr.Cluster())", "TestAPIRouteCoverageRequests"},
	{"GET /api/cluster/jobs", "/api/cluster/jobs", "TestAPIRouteCoverageRequests"},
	{"GET /api/lan/peers", "HandleLANPeers(mgr.LAN())", "TestAPIRouteCoverageRequests"},
	{"GET /api/lan/status", "HandleLANStatus(mgr.LAN())", "TestAPIRouteCoverageRequests"},
	{"POST /api/coach/report", "HandleCoachReport(mgr)", "TestAPIRouteCoverageRequests"},
	{"POST /api/scanner/classify", "HandleScannerClassify(w, r)", "TestAPIRouteCoverageRequests"},
	{"GET /api/leagues/me", "HandleLeagueMe(mgr)", "TestAPIRouteCoverageRequests"},
	{"GET /api/leagues/standings", "HandleLeagueStandings(mgr)", "TestAPIRouteCoverageRequests"},
	{"POST /api/leagues/join", "HandleLeagueJoin(mgr)", "TestAPIRouteCoverageRequests"},
	{"GET /api/leagues/history", "HandleLeagueHistory(mgr)", "TestAPIRouteCoverageRequests"},
	{"GET /api/leagues/config", "HandleLeagueConfig(mgr)", "TestAPIRouteCoverageRequests"},
	{"GET /api/quests/today", "HandleQuestsToday(mgr)", "TestAPIRouteCoverageRequests"},
	{"POST /api/quests/claim", "HandleQuestsClaim(mgr)", "TestAPIRouteCoverageRequests"},
	{"POST /api/puzzle-studio/validate", "HandleStudioValidate(mgr)", "TestAPIRouteCoverageRequests"},
	{"POST /api/puzzle-studio/publish", "HandleStudioPublish(mgr)", "TestAPIRouteCoverageRequests"},
	{"GET /api/puzzle-studio/mine", "HandleStudioMine(mgr)", "TestAPIRouteCoverageRequests"},
	{"GET /api/puzzle-studio/get", "HandleStudioGet(mgr)", "TestAPIRouteCoverageRequests"},
	{"POST /api/puzzle-studio/delete", "HandleStudioDelete(mgr)", "TestAPIRouteCoverageRequests"},
}

var reTestFunc = regexp.MustCompile(`(?m)^func (Test[A-Za-z0-9_]+)\(`)

// TestAPIRouteCoverageRequests closes V21-38: every routed /api/ endpoint is
// actually reachable through the HTTP multiplexer. A handler may answer 4xx
// for missing state, but the router must never answer "unknown endpoint".
func TestAPIRouteCoverageRequests(t *testing.T) {
	h := APIHandler(newTestManager())
	requests := []struct{ method, path, body string }{
		{http.MethodGet, "/api/analytics", ""},
		{http.MethodPost, "/api/auth/logout", `{}`},
		{http.MethodGet, "/api/export", ""},
		{http.MethodGet, "/api/tactics/motifs", ""},
		{http.MethodGet, "/api/tactics/puzzles", ""},
		{http.MethodPost, "/api/tactics/result", `{}`},
		{http.MethodGet, "/api/tactics/progress", ""},
		{http.MethodGet, "/api/repertoire", ""},
		{http.MethodPost, "/api/repertoire", `{}`},
		{http.MethodPost, "/api/repertoire/import", `{}`},
		{http.MethodGet, "/api/repertoire/export", ""},
		{http.MethodPost, "/api/repertoire/delete", `{}`},
		{http.MethodPost, "/api/repertoire/review", `{}`},
		{http.MethodGet, "/api/repertoire/review", ""},
		{http.MethodGet, "/api/repertoire/hint", ""},
		{http.MethodGet, "/api/study", ""},
		{http.MethodGet, "/api/study/get?id=x", ""},
		{http.MethodPost, "/api/study", `{}`},
		{http.MethodPost, "/api/study/share", `{}`},
		{http.MethodGet, "/api/study/shared", ""},
		{http.MethodPost, "/api/study/delete", `{}`},
		{http.MethodPost, "/api/room/premove", `{}`},
		{http.MethodPost, "/api/room/premove/cancel", `{}`},
		{http.MethodPost, "/api/room/takeback", `{}`},
		{http.MethodGet, "/api/tv/featured", ""},
		{http.MethodGet, "/api/puzzles/generated", ""},
		{http.MethodDelete, "/api/puzzles/generated?id=x", ""},
		{http.MethodPost, "/api/tv/reaction", `{}`},
		{http.MethodGet, "/api/tablebase/tb5/status", ""},
		{http.MethodPost, "/api/tablebase/tb5/generate", `{}`},
		{http.MethodPost, "/api/variant/validate", `{}`},
		{http.MethodPost, "/api/variant/create", `{}`},
		{http.MethodGet, "/api/variant/get?id=x", ""},
		{http.MethodGet, "/api/variants", ""},
		{http.MethodPost, "/api/variant/delete", `{}`},
		{http.MethodPost, "/api/variant/encode", `{}`},
		{http.MethodPost, "/api/variant/decode", `{}`},
		{http.MethodPost, "/api/variant-game/new", `{}`},
		{http.MethodPost, "/api/variant-game/move", `{}`},
		{http.MethodGet, "/api/variant-game/state?gameId=x", ""},
		{http.MethodGet, "/api/cluster/status", ""},
		{http.MethodGet, "/api/cluster/jobs", ""},
		{http.MethodGet, "/api/lan/peers", ""},
		{http.MethodGet, "/api/lan/status", ""},
		{http.MethodPost, "/api/coach/report", `{}`},
		{http.MethodPost, "/api/scanner/classify", `{}`},
		{http.MethodGet, "/api/leagues/me", ""},
		{http.MethodGet, "/api/leagues/standings?tier=0", ""},
		{http.MethodPost, "/api/leagues/join", `{}`},
		{http.MethodGet, "/api/leagues/history", ""},
		{http.MethodGet, "/api/leagues/config", ""},
		{http.MethodGet, "/api/quests/today", ""},
		{http.MethodPost, "/api/quests/claim", `{}`},
		{http.MethodPost, "/api/puzzle-studio/validate", `{}`},
		{http.MethodPost, "/api/puzzle-studio/publish", `{}`},
		{http.MethodGet, "/api/puzzle-studio/mine", ""},
		{http.MethodGet, "/api/puzzle-studio/get?id=x", ""},
		{http.MethodPost, "/api/puzzle-studio/delete", `{}`},
	}
	for _, tc := range requests {
		var rec *httptest.ResponseRecorder
		if tc.body == "" {
			rec = httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		} else {
			rec = postJSON(t, h, tc.path, tc.body)
		}
		if strings.Contains(rec.Body.String(), "unknown endpoint") {
			t.Errorf("%s %s was not routed", tc.method, tc.path)
		}
	}
}

// TestAPIRouteInventory is the coverage gate: every /api/ case must still be
// routed and must still have a named request test in this package.
func TestAPIRouteInventory(t *testing.T) {
	router, err := os.ReadFile("handlers.go")
	if err != nil {
		t.Fatal(err)
	}
	routerSrc := string(router)

	testNames := map[string]bool{}
	files, err := filepath.Glob("*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		body, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range reTestFunc.FindAllSubmatch(body, -1) {
			testNames[string(m[1])] = true
		}
	}

	seen := map[string]bool{}
	for _, c := range apiRouteCases {
		if seen[c.name] {
			t.Errorf("duplicate inventory case %q", c.name)
		}
		seen[c.name] = true
		if !strings.Contains(routerSrc, c.fragment) {
			t.Errorf("route %s is not wired: missing %q in handlers.go", c.name, c.fragment)
		}
		if !testNames[c.test] {
			t.Errorf("route %s has no covering test %s", c.name, c.test)
		}
	}
	if len(apiRouteCases) < 60 {
		t.Fatalf("inventory lists only %d cases; expected coverage of all API routes", len(apiRouteCases))
	}
}

// The tests below close the gaps the inventory exposed: routes that had no
// dedicated HTTP request test at audit time.

func TestPGNEndpointReturnsPGN(t *testing.T) {
	h := APIHandler(newTestManager())
	created := postJSON(t, h, "/api/new", `{"timeControl":"unlimited","side":"white","difficulty":"easy"}`)
	var game GameResponse
	if err := json.Unmarshal(created.Body.Bytes(), &game); err != nil || !game.OK || game.State == nil {
		t.Fatalf("create: %v %s", err, created.Body.String())
	}
	// Play a move first: previously this test relied on the date header
	// ("2026.11.30") containing "1." and broke when the calendar changed.
	moved := postJSON(t, h, "/api/move", `{"gameId":"`+game.ID+`","from":"e2","to":"e4","promo":""}`)
	if moved.Code != http.StatusOK {
		t.Fatalf("move = %d %s", moved.Code, moved.Body.String())
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/pgn?gameId="+game.ID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("pgn status = %d: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		PGN string `json:"pgn"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body.PGN, "1.") {
		t.Fatalf("unexpected PGN %q", body.PGN)
	}
}

func TestArenasListEndpoint(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	token := issueHostSession(t, mgr, "host")
	created := postJSON(t, h, "/api/tournaments", `{"name":"Coverage","durationMinutes":15,"baseSeconds":180,"maxPlayers":4,"isPublic":true,"sessionToken":"`+token+`"}`)
	var arena ArenaResponse
	if err := json.Unmarshal(created.Body.Bytes(), &arena); err != nil || !arena.OK {
		t.Fatalf("create: %v %s", err, created.Body.String())
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/arenas", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("arenas status = %d: %s", rec.Code, rec.Body.String())
	}
	var body ArenaResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !body.OK || len(body.Arenas) == 0 {
		t.Fatalf("empty arena list: %s", rec.Body.String())
	}
	found := false
	for _, st := range body.Arenas {
		if st.ID == arena.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("created arena %s missing from list", arena.ID)
	}
}

func TestArenaCreateStateAndLeaveEndpoints(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	token := issueHostSession(t, mgr, "host")
	created := postJSON(t, h, "/api/arena/create", `{"name":"Coverage","durationMinutes":15,"baseSeconds":180,"maxPlayers":4,"isPublic":true,"playerId":"host","sessionToken":"`+token+`"}`)
	var arena ArenaResponse
	if err := json.Unmarshal(created.Body.Bytes(), &arena); err != nil || !arena.OK {
		t.Fatalf("create: %v %s", err, created.Body.String())
	}

	stateRec := httptest.NewRecorder()
	h.ServeHTTP(stateRec, httptest.NewRequest(http.MethodGet, "/api/arena/state?id="+arena.ID, nil))
	if stateRec.Code != http.StatusOK || !strings.Contains(stateRec.Body.String(), arena.ID) {
		t.Fatalf("arena state = %d %s", stateRec.Code, stateRec.Body.String())
	}

	left := postJSON(t, h, "/api/arenas/"+arena.ID+"/leave", `{"playerId":"host","sessionToken":"`+token+`"}`)
	var leftBody ArenaResponse
	if err := json.Unmarshal(left.Body.Bytes(), &leftBody); err != nil || !leftBody.OK {
		t.Fatalf("leave: %v %s (%d)", err, left.Body.String(), left.Code)
	}
}

func TestEditorValidateFENEndpoint(t *testing.T) {
	h := APIHandler(newTestManager())
	valid := postJSON(t, h, "/api/editor/validate-fen", `{"fen":"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"}`)
	var ok ValidateFENResponse
	if err := json.Unmarshal(valid.Body.Bytes(), &ok); err != nil || !ok.OK || ok.Variant != "standard" {
		t.Fatalf("valid FEN: %v %s", err, valid.Body.String())
	}
	invalid := postJSON(t, h, "/api/editor/validate-fen", `{"fen":"not a fen"}`)
	var bad ValidateFENResponse
	if err := json.Unmarshal(invalid.Body.Bytes(), &bad); err != nil || bad.OK || bad.Error == "" {
		t.Fatalf("invalid FEN: %v %s", err, invalid.Body.String())
	}
}

func TestRoomPingSignalStateLeaveEndpoints(t *testing.T) {
	mgr := newTestManager()
	h := APIHandler(mgr)
	created := postJSON(t, h, "/api/room/create", `{"side":"white","timeControl":"unlimited","isPublic":true}`)
	room := decodeRoomResponse(t, created)
	token := room.SeatToken

	pingBody := fmt.Sprintf(`{"roomId":%q,"clientId":%q}`, room.RoomID, token)
	if rec := postJSON(t, h, "/api/room/ping", pingBody); !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("ping = %d %s", rec.Code, rec.Body.String())
	}

	signalBody := fmt.Sprintf(`{"roomId":%q,"clientId":%q,"type":"reaction","data":{}}`, room.RoomID, token)
	if rec := postJSON(t, h, "/api/room/signal", signalBody); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("signal = %d %s", rec.Code, rec.Body.String())
	}

	stateRec := httptest.NewRecorder()
	stateURL := fmt.Sprintf("/api/room/state?roomId=%s&clientId=%s", room.RoomID, token)
	h.ServeHTTP(stateRec, httptest.NewRequest(http.MethodGet, stateURL, nil))
	if stateRec.Code != http.StatusOK || !strings.Contains(stateRec.Body.String(), `"ok":true`) {
		t.Fatalf("state = %d %s", stateRec.Code, stateRec.Body.String())
	}

	leaveBody := fmt.Sprintf(`{"roomId":%q,"clientId":%q}`, room.RoomID, token)
	if rec := postJSON(t, h, "/api/rooms/"+room.RoomID+"/leave", leaveBody); !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("leave = %d %s", rec.Code, rec.Body.String())
	}
}
