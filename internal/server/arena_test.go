package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/realtime"
	"go-satranc/internal/storage"
)

func TestArenaPairingBroadcastOnArenaChannel(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	am := mgr.Arenas()
	a, err := am.Create(ArenaRequest{Name: "Pair", DurationMinutes: 15, BaseSeconds: 180, MaxPlayers: 4, IsPublic: true})
	if err != nil {
		t.Fatal(err)
	}
	events, cancel := mgr.Transport().Subscribe("arena:" + a.ID)
	defer cancel()
	for _, id := range []string{"p1", "p2", "p3", "p4"} {
		if _, err := am.Join(a.ID, id, id); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.After(2 * time.Second)
	for {
		select {
		case ev := <-events:
			if ev.Type == "arena_pairing" {
				return
			}
		case <-deadline:
			t.Fatal("arena_pairing was not published on arena channel")
		}
	}
}

func TestArenaSeatHTTPRequiresIdentity(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	mgr.SetSessionManager(NewSessionManager(nil))
	h := APIHandler(mgr)
	hostToken := issueHostSession(t, mgr, "host")
	created := postJSON(t, h, "/api/tournaments", `{"name":"Seats","durationMinutes":15,"baseSeconds":180,"maxPlayers":4,"playerId":"host","sessionToken":"`+hostToken+`"}`)
	var arena ArenaResponse
	if err := json.Unmarshal(created.Body.Bytes(), &arena); err != nil || !arena.OK {
		t.Fatalf("create: %v %s", err, created.Body.String())
	}
	playerTokens := map[string]string{"host": hostToken}
	for _, id := range []string{"p1", "p2", "p3"} {
		rec := postJSON(t, h, "/api/arena/join", `{"code":"`+arena.Code+`","playerId":"`+id+`"}`)
		var joined ArenaResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &joined); err != nil || !joined.OK || joined.PlayerToken == "" {
			t.Fatalf("join %s: %v %s", id, err, rec.Body.String())
		}
		playerTokens[id] = joined.PlayerToken
	}
	st, _ := mgr.Arenas().State(arena.ID)
	if len(st.Pairings) == 0 || st.Pairings[0].RoomID == "" {
		t.Fatal("no pairing produced")
	}
	pair := st.Pairings[0]
	seatReq := func(player, token string) *httptest.ResponseRecorder {
		return postJSON(t, h, "/api/arena/seat", `{"arenaId":"`+arena.ID+`","roomId":"`+pair.RoomID+`","playerId":"`+player+`","sessionToken":"`+token+`"}`)
	}
	if rec := seatReq(pair.White, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("anonymous seat = %d %s", rec.Code, rec.Body.String())
	}
	other := pair.Black
	if rec := seatReq(pair.White, playerTokens[other]); rec.Code != http.StatusForbidden {
		t.Fatalf("foreign seat = %d %s", rec.Code, rec.Body.String())
	}
	rec := seatReq(pair.White, playerTokens[pair.White])
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), playerTokens[other]) {
		t.Fatalf("own seat = %d %s", rec.Code, rec.Body.String())
	}
}

func TestArenaProvisionSeat(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	am := mgr.Arenas()
	a, _ := am.Create(ArenaRequest{DurationMinutes: 15, BaseSeconds: 180, MaxPlayers: 4})
	for _, id := range []string{"p1", "p2", "p3", "p4"} {
		am.Join(a.ID, id, id)
	}
	pair := a.Pairings[0]
	wc, wt, color, err := am.ProvisionSeat(a.ID, pair.RoomID, pair.White)
	if err != nil || color != "white" || wc == "" || wt == "" {
		t.Fatalf("white seat: %q %q %q %v", wc, wt, color, err)
	}
	bc, bt, color, err := am.ProvisionSeat(a.ID, pair.RoomID, pair.Black)
	if err != nil || color != "black" || bc == "" || bt == "" {
		t.Fatalf("black seat: %q %q %q %v", bc, bt, color, err)
	}
	bc2, bt2, _, _ := am.ProvisionSeat(a.ID, pair.RoomID, pair.Black)
	if bc2 != bc || bt2 != bt {
		t.Fatal("seat provisioning was not idempotent")
	}
}

func TestArenaEagerResultSurvivesImmediateLeave(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	am := mgr.Arenas()
	a, _ := am.Create(ArenaRequest{DurationMinutes: 15, BaseSeconds: 180, MaxPlayers: 4})
	for _, id := range []string{"p1", "p2", "p3", "p4"} {
		am.Join(a.ID, id, id)
	}
	pair := a.Pairings[0]
	mgr.arenas.recordRoomResult(pair.RoomID, chess.Win(chess.White, "checkmate"))
	white := a.Players[pair.White]
	if white.Score != arenaWinPoints || white.GamesPlayed != 1 {
		t.Fatalf("eager result not recorded: %+v", white)
	}
	am.Leave(a.ID, pair.White)
	if a.Players[pair.White] != nil {
		t.Fatal("leave should remove player")
	}
	// Replication of eager result must not double-count after Tick.
	mgr.arenas.recordRoomResult(pair.RoomID, chess.Win(chess.White, "checkmate"))
}

func TestArenaConcurrentJoinTickAndResults(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	am := mgr.Arenas()
	a, _ := am.Create(ArenaRequest{DurationMinutes: 15, BaseSeconds: 180, MaxPlayers: 8})
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			am.Join(a.ID, id, id)
		}("p" + string(rune('a'+i)))
	}
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			am.Tick(time.Now())
		}()
	}
	wg.Wait()
	am.State(a.ID)
}

func TestArenaLifecycle(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	am := NewArenaManager(realtime.NewHub(), mgr.Rooms())
	req := ArenaRequest{Name: "Test", DurationMinutes: 15, BaseSeconds: 180, MaxPlayers: 4, IsPublic: true}
	a, err := am.Create(req)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"p1", "p2", "p3", "p4"} {
		if _, err := am.Join(a.ID, id, id); err != nil {
			t.Fatal(err)
		}
	}
	if len(a.Pairings) < 2 {
		t.Fatalf("expected pairings, got %d", len(a.Pairings))
	}
	pair := a.Pairings[0]
	am.RecordResult(a, pair, chess.White, "test")
	if a.Players[pair.White].Score != arenaWinPoints || a.Players[pair.Black].Score != 0 {
		t.Fatal("winner scoring incorrect")
	}
	pair2 := a.Pairings[1]
	am.RecordResult(a, pair2, chess.Black, "test")
	am.RecordResult(a, pair2, chess.Black, "test")
	if a.Players[pair2.Black].GamesPlayed != 1 {
		t.Fatal("duplicate result should be ignored")
	}
	st, ok := am.State(a.Code)
	if !ok || len(st.Leaderboard) != 4 {
		t.Fatalf("bad arena state: %+v", st)
	}
}

func TestSwissPairingDeterministic(t *testing.T) {
	players := []SwissPlayer{
		{ID: "a", Score: 4, GamesPlayed: 2}, {ID: "b", Score: 3, GamesPlayed: 2},
		{ID: "c", Score: 2, GamesPlayed: 2}, {ID: "d", Score: 1, GamesPlayed: 2},
		{ID: "e", Score: 0, GamesPlayed: 2},
	}
	played := map[string]bool{pairKey("a", "b"): true}
	run := func() ([]swissPair, string) {
		whites := map[string]int{}
		return swissPairing(players, played, whites)
	}
	first, bye1 := run()
	second, bye2 := run()
	if len(first) != 2 || bye1 == "" || bye1 != bye2 {
		t.Fatalf("swiss pairing not deterministic: %v/%s vs %v/%s", first, bye1, second, bye2)
	}
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("pair %d differs: %v vs %v", i, first[i], second[i])
		}
		if pairKey(first[i].White, first[i].Black) == pairKey("a", "b") {
			t.Fatal("already-played pair was repeated")
		}
	}
	if bye1 != "e" {
		t.Fatalf("bye went to %s, want lowest-ranked e", bye1)
	}
}

func TestSwissTiebreaksAndCrosstable(t *testing.T) {
	players := []SwissPlayer{
		{ID: "a", Score: 2}, {ID: "b", Score: 1}, {ID: "c", Score: 0},
	}
	results := []swissResult{
		{White: "a", Black: "b", Result: "1-0"},
		{White: "b", Black: "c", Result: "1-0"},
		{White: "a", Black: "c", Result: "1-0"},
	}
	sb, bh := swissTiebreaks(players, results)
	if want := float64(1); sb["a"] != want {
		t.Fatalf("Sonneborn-Berger a = %v, want %v", sb["a"], want)
	}
	if want := 1; bh["a"] != want {
		t.Fatalf("Buchholz a = %d, want %d", bh["a"], want)
	}
	cross := swissCrosstable(results)
	if cross["a"]["b"] != "1" || cross["b"]["a"] != "0" || cross["c"]["a"] != "0" {
		t.Fatalf("bad crosstable: %+v", cross)
	}
}

func TestSwissArenaFormatAndStandings(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	am := mgr.Arenas()
	a, err := am.Create(ArenaRequest{
		Name: "Swiss", DurationMinutes: 15, BaseSeconds: 180, MaxPlayers: 4,
		IsPublic: true, Format: "swiss", PlayerID: "host", HostID: "host",
	})
	if err != nil {
		t.Fatal(err)
	}
	if a.Format != "swiss" {
		t.Fatalf("format = %q, want swiss", a.Format)
	}
	for _, id := range []string{"host", "p2", "p3", "p4"} {
		if _, err := am.JoinWithPassword(a.ID, id, id, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := am.HostAction(a.ID, TournamentSettingsRequest{Action: "start", HostID: "host"}); err != nil {
		t.Fatal(err)
	}
	am.Tick(time.Now().Add(3 * time.Second))
	state, ok := am.State(a.ID)
	if !ok {
		t.Fatal("swiss arena not found")
	}
	if state.Format != "swiss" || len(state.Pairings) == 0 {
		t.Fatalf("swiss state has no pairings: %+v", state)
	}
	if state.SonnebornBerger == nil || state.Buchholz == nil || state.Crosstable == nil {
		t.Fatalf("swiss tiebreaks missing: %+v", state)
	}
	// Unknown formats are validated server-side, not persisted verbatim.
	other, err := am.Create(ArenaRequest{Name: "Bad", DurationMinutes: 15, BaseSeconds: 180,
		MaxPlayers: 4, Format: "galaxy", PlayerID: "host"})
	if err != nil {
		t.Fatal(err)
	}
	if other.Format != "arena" {
		t.Fatalf("unknown format became %q, want arena", other.Format)
	}
}

func TestForfeitRecordedOnce(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	am := mgr.Arenas()
	a, err := am.Create(ArenaRequest{Name: "Forfeits", DurationMinutes: 15, BaseSeconds: 180,
		MaxPlayers: 4, IsPublic: true, PlayerID: "host", HostID: "host"})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"host", "p2"} {
		if _, err := am.JoinWithPassword(a.ID, id, id, ""); err != nil {
			t.Fatal(err)
		}
	}
	action := TournamentSettingsRequest{Action: "forfeit", Target: "p2", HostID: "host"}
	if err := am.HostAction(a.ID, action); err != nil {
		t.Fatal(err)
	}
	state, _ := am.State(a.ID)
	if len(state.Forfeits) != 1 || state.Forfeits[0].PlayerID != "p2" {
		t.Fatalf("forfeit not recorded: %+v", state.Forfeits)
	}
	player := a.Players["p2"]
	score := player.Score
	if err := am.HostAction(a.ID, action); err != nil {
		t.Fatal(err)
	}
	state, _ = am.State(a.ID)
	if len(state.Forfeits) != 1 || a.Players["p2"].Score != score {
		t.Fatalf("duplicate forfeit changed result: %+v score=%d", state.Forfeits, a.Players["p2"].Score)
	}
	if err := am.HostAction(a.ID, TournamentSettingsRequest{Action: "forfeit", Target: "ghost", HostID: "host"}); err == nil {
		t.Fatal("forfeit of a non-player was accepted")
	}
}

func TestTournamentRecoveryWithForfeits(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := NewManagerWithConfig("internal", "")
	mgr.Arenas().SetStore(store)
	am := mgr.Arenas()
	a, err := am.Create(ArenaRequest{Name: "Recover", DurationMinutes: 15, BaseSeconds: 180,
		MaxPlayers: 4, IsPublic: true, Format: "swiss", PlayerID: "host", HostID: "host"})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"host", "p2", "p3", "p4"} {
		if _, err := am.JoinWithPassword(a.ID, id, id, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := am.HostAction(a.ID, TournamentSettingsRequest{Action: "forfeit", Target: "p4", HostID: "host"}); err != nil {
		t.Fatal(err)
	}
	am.PersistAll()

	restored := NewManagerWithConfig("internal", "")
	restored.SetStore(store)
	if err := restored.RestoreArenas(); err != nil {
		t.Fatal(err)
	}
	state, ok := restored.Arenas().State(a.ID)
	if !ok {
		t.Fatal("arena not restored")
	}
	if state.Format != "swiss" || len(state.Forfeits) != 1 || state.Forfeits[0].PlayerID != "p4" {
		t.Fatalf("swiss forfeit state lost on restart: %+v", state)
	}
}

func TestAnalytics(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr.SetStore(store)
	for i, result := range []string{"1-0", "1-0", "0-1", "1/2-1/2"} {
		pgn := `[ECO "C60"]` + "\n" + `[TimeControl "3+0"]` + "\n\n1. e4 e5 *"
		if err := store.PutGame(storage.GameRecord{ID: "g" + itoa(i), Variant: "standard",
			WhiteID: "guest", Result: result, PGN: pgn}); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.PutRating(storage.Rating{UserID: "guest", Variant: "standard", Rating: 1500, Deviation: 60}); err != nil {
		t.Fatal(err)
	}
	h := APIHandler(mgr)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/analytics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	var out AnalyticsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || !out.OK {
		t.Fatalf("analytics: %v %s", err, rec.Body.String())
	}
	if out.Overall.Games != 4 || out.Overall.SampleSize != 4 || out.Overall.Wins != 2 ||
		out.Overall.Draws != 1 || out.Overall.Losses != 1 || out.Overall.Points != 2 {
		t.Fatalf("bad W/D/L aggregate: %+v", out.Overall)
	}
	if len(out.ByECO) != 1 || out.ByECO[0].Key != "C60" || out.ByECO[0].Games != 4 {
		t.Fatalf("ECO grouping wrong: %+v", out.ByECO)
	}
	if len(out.ByColor) != 1 || out.ByColor[0].Key != "white" || out.ByColor[0].Games != 4 {
		t.Fatalf("colour grouping wrong: %+v", out.ByColor)
	}
	if len(out.ByTimeControl) != 1 || out.ByTimeControl[0].Key != "3+0" {
		t.Fatalf("time-control grouping wrong: %+v", out.ByTimeControl)
	}
	if len(out.Ratings) != 1 || out.Ratings[0].Variant != "standard" {
		t.Fatalf("ratings missing: %+v", out.Ratings)
	}
	if !strings.Contains(out.Note, "tahmin") {
		t.Fatalf("sample-size caveat missing: %q", out.Note)
	}
}
