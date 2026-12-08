package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/chess/custom"
	"go-satranc/internal/storage"
)

func TestLeagueWeekKeyAndSettlementIdempotence(t *testing.T) {
	monday := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	sunday := monday.AddDate(0, 0, 6).Add(23*time.Hour + 59*time.Minute)
	if WeekKey(monday) != WeekKey(sunday) {
		t.Fatalf("Monday/Sunday week keys differ: %s %s", WeekKey(monday), WeekKey(sunday))
	}
	if WeekKey(monday) == WeekKey(monday.AddDate(0, 0, 7)) {
		t.Fatal("next Monday has the same week key")
	}
	if got := WeekKey(time.Date(2027, 1, 3, 12, 0, 0, 0, time.UTC)); got != "2026-W53" {
		t.Fatalf("year-end week key = %s, want 2026-W53", got)
	}
	repo := &leagueMemory{byID: map[string]storage.LeagueMembership{}, weeks: map[string]storage.LeagueWeek{}}
	svc := NewLeagueService()
	svc.SetRepository(repo)
	svc.now = func() time.Time { return monday }
	for i := 0; i < 10; i++ {
		uid := "u" + string(rune('0'+i))
		repo.byID[uid] = storage.LeagueMembership{UserID: uid, Tier: 1, Points: 10 - i,
			WeekKey: WeekKey(monday.AddDate(0, 0, -7)), WeekWins: 1, JoinedAt: monday}
	}
	now := monday
	if err := svc.Settle(now); err != nil {
		t.Fatal(err)
	}
	week, ok, _ := repo.GetLeagueWeek(WeekKey(now.AddDate(0, 0, -7)), 1)
	if !ok || len(week.Entries) != 10 || week.EntriesHash == "" {
		t.Fatalf("settlement missing: %+v", week)
	}
	promoted, demoted := 0, 0
	for _, e := range week.Entries {
		if e.Promoted {
			promoted++
		}
		if e.Demoted {
			demoted++
		}
	}
	if promoted != 2 || demoted != 2 {
		t.Fatalf("promoted/demoted = %d/%d, want 2/2", promoted, demoted)
	}
	// A second run must not double-promote or rewrite the week.
	before := map[string]int{}
	for id, m := range repo.byID {
		before[id] = m.Tier
	}
	if err := svc.Settle(now); err != nil {
		t.Fatal(err)
	}
	for id, tier := range before {
		if repo.byID[id].Tier != tier {
			t.Fatalf("second settlement changed %s tier %d -> %d", id, tier, repo.byID[id].Tier)
		}
	}
}

func TestQuestsDeterministicAndClaimOnce(t *testing.T) {
	a := DailyQuest("alice", "2026-12-07")
	b := DailyQuest("alice", "2026-12-07")
	if len(a) != 3 || len(b) != 3 {
		t.Fatalf("want 3 quests, got %d/%d", len(a), len(b))
	}
	for i := range a {
		if a[i].ID != b[i].ID {
			t.Fatal("same user/day produced different quests")
		}
	}
	if c := DailyQuest("bob", "2026-12-07"); c[0].ID == a[0].ID && c[1].ID == a[1].ID && c[2].ID == a[2].ID {
		t.Fatal("different users received an identical quest set")
	}
	repo := &questMemory{m: map[string]storage.QuestProgress{}}
	svc := NewQuestService(nil)
	svc.SetRepository(repo)
	svc.now = func() time.Time { return time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC) }
	svc.RecordEvent("alice", a[0].Metric, a[0].Target)
	reward, err := svc.Claim("alice", a[0].ID)
	if err != nil || reward != 2 {
		t.Fatalf("claim: reward=%d err=%v", reward, err)
	}
	if _, err := svc.Claim("alice", a[0].ID); err != errQuestClaimed {
		t.Fatalf("duplicate claim error = %v", err)
	}
}

func TestVariantHTTPCreateShareAndPlay(t *testing.T) {
	h := APIHandler(newTestManager())
	spec := custom.VariantSpec{SchemaVersion: 1, Name: "Altılı", Board: custom.BoardSpec{Width: 6, Height: 6},
		StartFEN:       "r3kr/pppppp/6/6/PPPPPP/R3KR w - - 0 1",
		WinConditions:  []custom.WinCondition{{Type: "checkmate"}},
		DrawConditions: []custom.DrawCond{{Type: "stalemate"}},
		Promotion:      custom.PromotionSpec{Enabled: true, Ranks: []int{6}, Pieces: []string{"Q", "R", "B", "N"}}}
	body, _ := json.Marshal(map[string]any{"spec": spec, "public": true})
	created := postJSON(t, h, "/api/variant/create", string(body))
	if created.Code != http.StatusOK {
		t.Fatalf("create %d: %s", created.Code, created.Body.String())
	}
	var out struct{ ID, ShareCode string }
	if err := json.Unmarshal(created.Body.Bytes(), &out); err != nil || out.ID == "" || out.ShareCode == "" {
		t.Fatalf("create response: %v %s", err, created.Body.String())
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/variant/get?id="+out.ID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("get %d: %s", rec.Code, rec.Body.String())
	}
	game := postJSON(t, h, "/api/variant-game/new", `{"shareCode":"`+out.ShareCode+`","side":"white","difficulty":"1"}`)
	if game.Code != http.StatusOK {
		t.Fatalf("game new %d: %s", game.Code, game.Body.String())
	}
	var st CustomGameState
	if err := json.Unmarshal(game.Body.Bytes(), &st); err != nil || len(st.Board) != 36 || len(st.LegalMoves) == 0 {
		t.Fatalf("state: %v %+v", err, st)
	}
	mv := st.LegalMoves[0]
	moved := postJSON(t, h, "/api/variant-game/move", `{"gameId":"`+st.GameID+`","from":"`+mv[0:2]+`","to":"`+mv[2:4]+`","promo":"q"}`)
	if moved.Code != http.StatusOK {
		t.Fatalf("move %d: %s", moved.Code, moved.Body.String())
	}
}

func TestCoachReportHandlerOwnerGame(t *testing.T) {
	mgr := newTestManager()
	g, id := mgr.Create(Settings{TimeControl: "unlimited", Side: "white", Difficulty: "easy"})
	start := chess.NewGame()
	pos := start
	ucis := []string{"f2f3", "e7e5", "g2g4", "d8h4"}
	g.mu.Lock()
	g.initialFEN = pos.FEN()
	g.history = nil
	g.san = nil
	for _, uci := range ucis {
		var mv chess.Move
		for _, m := range chess.GenerateLegalMoves(&pos) {
			if chess.SquareName(m.From)+chess.SquareName(m.To) == uci {
				mv = m
				break
			}
		}
		g.san = append(g.san, chess.MoveToSAN(&pos, mv))
		g.history = append(g.history, mv)
		chess.MakeMove(&pos, mv)
	}
	g.mu.Unlock()
	h := APIHandler(mgr)
	rec := postJSON(t, h, "/api/coach/report", `{"gameId":"`+id+`","locale":"tr"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("coach report %d: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		OK      bool     `json:"ok"`
		Version string   `json:"version"`
		Summary []string `json:"summary"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || !out.OK || out.Version != "tr-1" || len(out.Summary) == 0 {
		t.Fatalf("coach response: %v %s", err, rec.Body.String())
	}
}

func TestStudioCodeAndInvalidFEN(t *testing.T) {
	rec := storage.VariantRecord{FEN: "4k3/8/8/8/8/8/8/4K2R w - - 0 1", Solution: []string{"e1e2"},
		Title: "Test", Theme: "mate", Public: true}
	code := studioCode(rec)
	draft, err := decodeStudioCode(code)
	if err != nil || draft.FEN != rec.FEN || draft.Title != "Test" {
		t.Fatalf("studio code: %v %+v", err, draft)
	}
	if _, err := decodeStudioCode(code[:len(code)-1] + "0"); err == nil {
		t.Fatal("tampered studio code accepted")
	}
	h := APIHandler(newTestManager())
	bad := postJSON(t, h, "/api/puzzle-studio/validate", `{"fen":"not a fen","solution":["e2e4"],"title":"x"}`)
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("invalid FEN status %d", bad.Code)
	}
}

func TestSinglePlayerWinDoesNotAwardLeaguePoints(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := NewManagerWithConfig("internal", "")
	mgr.SetStore(store)
	user, _, err := mgr.Accounts().Register("league-guard", "Password123!", "guard@example.test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.League().Join(user.ID); err != nil {
		t.Fatal(err)
	}
	mgr.recordAccountProgress(user.ID, chess.White, chess.Win(chess.White, "checkmate"), "", false)
	m, ok := mgr.League().Membership(user.ID)
	if !ok || m.Points != 0 {
		t.Fatalf("single-player win awarded league points: %+v", m)
	}
	mgr.recordAccountProgress(user.ID, chess.White, chess.Win(chess.White, "checkmate"), "opponent", true)
	m, _ = mgr.League().Membership(user.ID)
	if m.Points != 3 {
		t.Fatalf("rated win points = %d, want 3", m.Points)
	}
}
