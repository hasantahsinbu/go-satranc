package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
)

func TestBattleDeterministicAndScoreAuthority(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	created := postJSON(t, h, "/api/battle/create", `{"durationSec":180}`)
	var c BattleCreateResponse
	if err := json.Unmarshal(created.Body.Bytes(), &c); err != nil || !c.OK {
		t.Fatalf("create: %v %s", err, created.Body.String())
	}
	joined := postJSON(t, h, "/api/battle/join", `{"battleId":"`+c.BattleID+`","name":"Rakip"}`)
	var j BattleJoinResponse
	if err := json.Unmarshal(joined.Body.Bytes(), &j); err != nil || !j.OK {
		t.Fatalf("join: %v %s", err, joined.Body.String())
	}
	started := postJSON(t, h, "/api/battle/start", `{"battleId":"`+c.BattleID+`","seatToken":"`+c.SeatToken+`"}`)
	var s BattleCreateResponse
	if err := json.Unmarshal(started.Body.Bytes(), &s); err != nil || !s.OK {
		t.Fatalf("start: %v %s", err, started.Body.String())
	}
	hostState, _ := mgr.Battles().Snapshot(c.BattleID, c.SeatToken)
	guestState, _ := mgr.Battles().Snapshot(c.BattleID, j.SeatToken)
	if hostState.Puzzle == nil || guestState.Puzzle == nil || hostState.Puzzle.ID != guestState.Puzzle.ID {
		t.Fatalf("seats received different puzzles: %+v %+v", hostState.Puzzle, guestState.Puzzle)
	}
	p, _ := ai.PuzzleByID(hostState.Puzzle.ID)
	first := p.Solution[0]
	body := `{"battleId":"` + c.BattleID + `","seatToken":"` + c.SeatToken + `","puzzleId":"` +
		hostState.Puzzle.ID + `","fen":"` + hostState.Puzzle.FEN + `","from":"` + first[:2] +
		`","to":"` + first[2:4] + `","score":999999,"strikes":0}`
	rec := postJSON(t, h, "/api/battle/answer", body)
	var ans BattleAnswerResult
	if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil || !ans.OK || !ans.Correct {
		t.Fatalf("answer: %v %s", err, rec.Body.String())
	}
	if ans.Score != 100 {
		t.Fatalf("client-forged score accepted: %+v", ans)
	}
	// Late/forged answers cannot move the opponent's score.
	late := postJSON(t, h, "/api/battle/answer", `{"battleId":"`+c.BattleID+`","seatToken":"bogus","puzzleId":"x","fen":"x","from":"a1","to":"a2"}`)
	if late.Code != http.StatusBadRequest {
		t.Fatalf("forged seat status %d", late.Code)
	}
}

func TestSimulBoardsAndAuthorization(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	s := mgr.Simuls().Create("Host", 4, "standard", 300, 0)
	if len(s.Boards) != 4 {
		t.Fatalf("boards = %d", len(s.Boards))
	}
	tokens := make(map[string]string)
	for i := 0; i < 4; i++ {
		b, err := mgr.Simuls().Join(s.ID, "P"+string(rune('A'+i)))
		if err != nil {
			t.Fatal(err)
		}
		tokens[b.ID] = b.SeatToken
	}
	if _, err := mgr.Simuls().Join(s.ID, "extra"); err == nil {
		t.Fatal("fifth join accepted on a four-board simul")
	}
	if err := mgr.Simuls().Start(s.ID, s.HostToken); err != nil {
		t.Fatal(err)
	}
	hostState, err := mgr.Simuls().Snapshot(s.ID, s.HostToken)
	if err != nil || len(hostState.Boards) != 4 {
		t.Fatalf("host snapshot: %v %+v", err, hostState)
	}
	var active SimulBoardView
	for _, b := range hostState.Boards {
		if b.Active {
			active = b
			break
		}
	}
	if active.ID == "" {
		t.Fatal("no host-turn board")
	}
	// Host plays a legal opening move on the active board.
	pos, err := chess.FromFEN(active.FEN)
	if err != nil {
		t.Fatal(err)
	}
	mv := chess.GenerateLegalMoves(&pos)[0]
	if err := mgr.Simuls().Move(s.ID, active.ID, s.HostToken,
		chess.SquareName(mv.From), chess.SquareName(mv.To), "", ""); err != nil {
		t.Fatalf("host move: %v", err)
	}
	// An opponent token for another board cannot act on this board.
	var other string
	for id := range tokens {
		if id != active.ID {
			other = id
			break
		}
	}
	if err := mgr.Simuls().Move(s.ID, active.ID, tokens[other], "e2", "e4", "", ""); err == nil {
		t.Fatal("cross-board opponent move accepted")
	}
	// Opponent projection contains only their own board.
	opp, _ := mgr.Simuls().Snapshot(s.ID, tokens[active.ID])
	if len(opp.Boards) != 1 || opp.Boards[0].ID != active.ID || opp.YourRole != "opponent" {
		t.Fatalf("opponent projection leaked boards: %+v", opp)
	}
}

func TestFairPlayTimingTelemetryAndVerdict(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	g, _ := mgr.Create(Settings{TimeControl: "unlimited", Side: "white", Difficulty: "medium", Variant: "standard"})
	g.mu.Lock()
	g.multiplayer = true
	g.moveTimes = []int64{1200, 1300, 1100, 1250, 1180, 1220, 1190}
	g.applyMove(chess.Move{From: chess.ParseSquare("e2"), To: chess.ParseSquare("e4")})
	g.applyMove(chess.Move{From: chess.ParseSquare("e7"), To: chess.ParseSquare("e5")})
	g.mu.Unlock()
	mgr.FairPlay().RecordTelemetry(g, FairPlayTelemetryUpdate{Blurs: 2, HiddenMs: 5000, FocusReturns: 2})
	r := mgr.FairPlay().Analyze(g)
	if !r.OK || r.GameID != g.ID || r.Plies != 2 {
		t.Fatalf("bad report: %+v", r)
	}
	if r.Timing.Samples != len(g.moveTimes) || r.Telemetry.TabBlurs != 2 {
		t.Fatalf("timing/telemetry mismatch: %+v", r)
	}
	if r.Verdict != "clean" && r.Verdict != "watch" && r.Verdict != "review" {
		t.Fatalf("unknown verdict: %q", r.Verdict)
	}
	if r.Confidence < 0 || r.Confidence > 100 {
		t.Fatalf("confidence out of range: %d", r.Confidence)
	}
}

func TestOpeningDrillAndTablebaseEndpoints(t *testing.T) {
	h := APIHandler(NewManagerWithConfig("internal", ""))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/openings/drills?side=white", nil))
	var drills OpeningDrillResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &drills); err != nil || !drills.OK || len(drills.Drills) == 0 {
		t.Fatalf("drills: %v %s", err, rec.Body.String())
	}
	body, _ := json.Marshal(map[string]any{"id": drills.Drills[0].ID, "moves": []string{}, "elapsedMs": 1000})
	verify := postJSON(t, h, "/api/openings/drills/verify", string(body))
	var v ai.OpeningDrillValidation
	if err := json.Unmarshal(verify.Body.Bytes(), &v); err != nil || !v.OK || v.NextExpected == "" {
		t.Fatalf("verify: %v %s", err, verify.Body.String())
	}
	bad := postJSON(t, h, "/api/tablebase/probe", `{"fen":"not a fen"}`)
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("invalid tablebase FEN status %d", bad.Code)
	}
	ok := postJSON(t, h, "/api/tablebase/probe", `{"fen":"8/8/8/8/8/8/4k3/4K3 w - - 0 1"}`)
	if ok.Code != http.StatusOK {
		t.Fatalf("unsupported tablebase status %d: %s", ok.Code, ok.Body.String())
	}
	_ = time.Now
}

func TestPremoveQueueLimitAndCancel(t *testing.T) {
	m := newTestManager()
	room, hostID := m.Rooms().Create(Settings{TimeControl: "unlimited", Side: "white"}, chess.White)
	guest, _ := m.Rooms().Join(room.ID, "")
	if err := m.Rooms().Start(room.ID, hostID); err != nil {
		t.Fatal(err)
	}
	// Host is white and it is White's turn; queue premoves for the next turns.
	for i := 0; i < 3; i++ {
		if err := m.Rooms().QueuePremove(room.ID, hostID, "", "e2", "e4", ""); err != nil {
			t.Fatalf("queue %d: %v", i, err)
		}
	}
	if err := m.Rooms().QueuePremove(room.ID, hostID, "", "d2", "d4", ""); err == nil {
		t.Fatal("fourth premove accepted")
	}
	snap, _ := m.Rooms().Snapshot(room.ID, hostID)
	if len(snap.PremoveQueue) != 3 {
		t.Fatalf("queue snapshot = %+v", snap.PremoveQueue)
	}
	if err := m.Rooms().CancelPremove(room.ID, hostID, ""); err != nil {
		t.Fatal(err)
	}
	snap, _ = m.Rooms().Snapshot(room.ID, hostID)
	if len(snap.PremoveQueue) != 0 {
		t.Fatalf("cancel left premoves: %+v", snap.PremoveQueue)
	}
	// Queue two legal premoves, then consume exactly one after the opponent move.
	if err := m.Rooms().Move(room.ID, hostID, "e2", "e4", ""); err != nil {
		t.Fatal(err)
	}
	if err := m.Rooms().QueuePremove(room.ID, hostID, "", "d2", "d4", ""); err != nil {
		t.Fatal(err)
	}
	if err := m.Rooms().QueuePremove(room.ID, hostID, "", "b1", "c3", ""); err != nil {
		t.Fatal(err)
	}
	if err := m.Rooms().Move(room.ID, guest.ID, "e7", "e5", ""); err != nil {
		t.Fatal(err)
	}
	snap, _ = m.Rooms().Snapshot(room.ID, hostID)
	if len(snap.PremoveQueue) != 1 {
		t.Fatalf("expected one premove left, got %+v", snap.PremoveQueue)
	}
}
