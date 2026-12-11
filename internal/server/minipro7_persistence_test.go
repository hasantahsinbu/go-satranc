package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

// MINIPRO-7 §4: a finished game round-trips through the durable store
// byte-for-byte, its PGN replays to the identical final position, and a
// crash (no Close, snapshot removed) still recovers the game from the log
// with clock and result intact.
func TestMinipro7GameRecordRoundTripAndReplay(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)
	g, id := mgr.Create(Settings{
		TimeControl: "5+2", BaseSeconds: 180, IncrementSeconds: 2,
		Side: "white", Difficulty: "easy", Variant: "standard",
	})
	// Disable the AI reply: this fixture plays BOTH sides deterministically
	// (an AI reply racing the loop would move first under load).
	g.mu.Lock()
	g.multiplayer = true
	g.mu.Unlock()
	// Fool's mate: f3 e5 g4 Qh4#.
	moves := []string{"f2f3", "e7e5", "g2g4", "d8h4"}
	for _, uci := range moves {
		g.mu.Lock()
		mv, ok := findMove(g.pos, uci[:2], uci[2:])
		if !ok {
			fen := g.pos.FEN()
			g.mu.Unlock()
			t.Fatalf("fixture move %s not legal in %s", uci, fen)
		}
		played := g.applyMove(mv)
		g.mu.Unlock()
		if !played {
			t.Fatalf("move %s rejected", uci)
		}
	}
	g.mu.Lock()
	finalFEN := g.pos.FEN()
	finalSAN := append([]string(nil), g.san...)
	finalResult := g.result
	g.mu.Unlock()
	if !finalResult.Over || finalResult.Winner != chess.Black || finalResult.Reason != "checkmate" {
		t.Fatalf("fixture game not mate: %+v", finalResult)
	}

	rec, found, err := store.GetGame(id)
	if err != nil || !found {
		t.Fatalf("finished game not persisted: found=%v err=%v", found, err)
	}
	if rec.Result != "0-1" || rec.Variant != "standard" || rec.PGN == "" || rec.SnapshotJSON == "" {
		t.Fatalf("unexpected persisted record: result=%q variant=%q pgn=%.40q", rec.Result, rec.Variant, rec.PGN)
	}
	var snap gameSnapshot
	if err := json.Unmarshal([]byte(rec.SnapshotJSON), &snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.Moves) != len(moves) || len(snap.SAN) != len(finalSAN) {
		t.Fatalf("snapshot ply counts: moves=%d san=%d want %d", len(snap.Moves), len(snap.SAN), len(moves))
	}
	for i, want := range finalSAN {
		if snap.SAN[i] != want {
			t.Fatalf("SAN[%d]=%q want %q", i, snap.SAN[i], want)
		}
	}
	if !snap.Result.Over || snap.Result.Winner != chess.Black {
		t.Fatalf("snapshot result mismatch: %+v", snap.Result)
	}
	if snap.Settings.BaseSeconds != 180 || snap.Settings.IncrementSeconds != 2 {
		t.Fatalf("snapshot settings lost: %+v", snap.Settings)
	}

	// PGN replay through the rule engine must land on the identical FEN.
	parsed, err := chess.ParsePGN(rec.PGN)
	if err != nil {
		t.Fatalf("persisted PGN does not parse: %v", err)
	}
	if len(parsed.Moves) != len(moves) {
		t.Fatalf("PGN replay plies=%d want %d", len(parsed.Moves), len(moves))
	}
	pos := chess.NewGame()
	if parsed.StartFEN != "" {
		startPos, err := chess.FromFEN(parsed.StartFEN)
		if err != nil {
			t.Fatalf("PGN start FEN invalid: %v", err)
		}
		pos = startPos
	}
	for _, mv := range parsed.Moves {
		chess.MakeMove(&pos, mv)
	}
	if pos.FEN() != finalFEN {
		t.Fatalf("PGN replay final FEN mismatch:\n got %s\nwant %s", pos.FEN(), finalFEN)
	}

	// Crash simulation: the snapshot file is gone and the original store was
	// never Closed; the append-only log alone must rebuild the game.
	removeSnapshot(t, dir)
	reopened, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	restarted := newTestManager()
	restarted.SetStore(reopened)
	if err := restarted.RestoreGames(); err != nil {
		t.Fatal(err)
	}
	restored, ok := restarted.Get(id)
	if !ok {
		t.Fatal("game missing after crash recovery")
	}
	restored.mu.Lock()
	gotFEN := restored.pos.FEN()
	gotSAN := append([]string(nil), restored.san...)
	gotResult := restored.result
	gotRemaining := restored.clock.Remaining
	restored.mu.Unlock()
	if gotFEN != finalFEN {
		t.Fatalf("recovered FEN mismatch:\n got %s\nwant %s", gotFEN, finalFEN)
	}
	if len(gotSAN) != len(finalSAN) {
		t.Fatalf("recovered SAN count=%d want %d", len(gotSAN), len(finalSAN))
	}
	if !gotResult.Over || gotResult.Winner != chess.Black || gotResult.Reason != "checkmate" {
		t.Fatalf("recovered result mismatch: %+v", gotResult)
	}
	if gotRemaining != snap.Clock.Remaining {
		t.Fatalf("recovered clock remaining changed: got %v want %v", gotRemaining, snap.Clock.Remaining)
	}
}

// removeSnapshot deletes snapshot.json from a store directory (crash sim).
func removeSnapshot(t *testing.T, dir string) {
	t.Helper()
	if err := os.Remove(dir + "/snapshot.json"); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

// MINIPRO-7 §4/§6: concurrent repertoire saves carrying the same expected
// version must not both win (check-then-put TOCTOU). Exactly one lands and
// the version advances exactly once.
func TestMinipro7RepertoireConcurrentSaveSingleWinner(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := NewManagerWithConfig("internal", "")
	mgr.SetStore(store)
	h := APIHandler(mgr)

	status, created := postRepertoire(t, h, "/api/repertoire",
		`{"color":"white","name":"Base","pgn":"1. e4 *"}`)
	if status != http.StatusOK || created.Repertoire == nil {
		t.Fatalf("create: %d %+v", status, created)
	}
	id := created.Repertoire.ID
	const racers = 8
	start := make(chan struct{})
	var wg sync.WaitGroup
	codes := make(chan int, racers)
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			body := fmt.Sprintf(`{"id":%q,"color":"white","name":"Racer%d","pgn":"1. d4 *","version":1}`, id, i)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/repertoire", strings.NewReader(body)))
			codes <- rec.Code
		}(i)
	}
	close(start)
	wg.Wait()
	close(codes)
	wins, conflicts := 0, 0
	for code := range codes {
		switch code {
		case http.StatusOK:
			wins++
		case http.StatusConflict:
			conflicts++
		default:
			t.Fatalf("unexpected save status %d", code)
		}
	}
	if wins != 1 || conflicts != racers-1 {
		t.Fatalf("concurrent same-version saves: wins=%d conflicts=%d, want 1/%d", wins, conflicts, racers-1)
	}
	rec, found, err := store.GetRepertoire(id)
	if err != nil || !found || rec.Version != 2 {
		t.Fatalf("final repertoire version=%d found=%v err=%v, want version 2", rec.Version, found, err)
	}
}

// MINIPRO-7 §4/§6: concurrent puzzle results for the same user must not lose
// updates. Every distinct solved puzzle lands in the ledger exactly once.
func TestMinipro7PuzzleProgressConcurrentNoLostUpdate(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)
	h := APIHandler(mgr)

	// Collect independently solvable bank puzzles via the same verification
	// the handler applies.
	type job struct{ body string }
	jobs := []job{}
	wantIDs := map[string]bool{}
	for _, p := range ai.Puzzles {
		if len(jobs) >= 16 {
			break
		}
		if len(p.Solution) == 0 {
			continue
		}
		move := p.Solution[0]
		if _, err := verifyPuzzleEventFor(p, p.FEN, move[:2], move[2:4], ""); err != nil {
			continue
		}
		payload, _ := json.Marshal(PuzzleResultRequest{
			PuzzleID: p.ID, FEN: p.FEN, From: move[:2], To: move[2:4],
		})
		jobs = append(jobs, job{body: string(payload)})
		wantIDs[p.ID] = true
	}
	if len(jobs) < 8 {
		t.Fatalf("fixture: only %d usable puzzles", len(jobs))
	}

	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan error, len(jobs))
	for _, jb := range jobs {
		wg.Add(1)
		go func(body string) {
			defer wg.Done()
			<-start
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/tactics/result", strings.NewReader(body)))
			if rec.Code != http.StatusOK {
				errs <- fmt.Errorf("status %d: %s", rec.Code, rec.Body.String())
			}
		}(jb.body)
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	progress, found, err := store.GetPuzzleProgress("guest")
	if err != nil || !found {
		t.Fatalf("progress missing: found=%v err=%v", found, err)
	}
	if len(progress.SolvedIDs) != len(wantIDs) {
		t.Fatalf("lost updates: solved=%d want %d (%v)", len(progress.SolvedIDs), len(wantIDs), progress.SolvedIDs)
	}
	for id := range wantIDs {
		seen := false
		for _, got := range progress.SolvedIDs {
			if got == id {
				seen = true
			}
		}
		if !seen {
			t.Fatalf("solved puzzle %s missing from ledger %v", id, progress.SolvedIDs)
		}
	}
}

// MINIPRO-7 §4/§6: concurrent analysis saves with the same expected
// version produce exactly one winner; the version advances once.
func TestMinipro7AnalysisConcurrentSaveSingleWinner(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)
	h := APIHandler(mgr)
	sess, err := mgr.Sessions().Issue("", "analysis-racer")
	if err != nil {
		t.Fatal(err)
	}
	save := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/analysis/save", strings.NewReader(body)))
		return rec
	}
	first := save(fmt.Sprintf(`{"name":"Base","tree":"{}","sessionToken":%q}`, sess.Token))
	var created analysisSaveResponse
	if err := json.Unmarshal(first.Body.Bytes(), &created); err != nil || !created.OK || created.Record == nil {
		t.Fatalf("create: %d %s", first.Code, first.Body.String())
	}
	id := created.Record.ID
	const racers = 8
	start := make(chan struct{})
	var wg sync.WaitGroup
	codes := make(chan int, racers)
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			body := fmt.Sprintf(`{"id":%q,"name":"Racer","tree":"{\"i\":%d}","expectedVersion":1,"sessionToken":%q}`, id, i, sess.Token)
			codes <- save(body).Code
		}(i)
	}
	close(start)
	wg.Wait()
	close(codes)
	wins, conflicts := 0, 0
	for code := range codes {
		switch code {
		case http.StatusOK:
			wins++
		case http.StatusConflict:
			conflicts++
		default:
			t.Fatalf("unexpected save status %d", code)
		}
	}
	if wins != 1 || conflicts != racers-1 {
		t.Fatalf("concurrent same-version analysis saves: wins=%d conflicts=%d want 1/%d", wins, conflicts, racers-1)
	}
	rec, found, err := store.GetAnalysis(id)
	if err != nil || !found || rec.Version != 2 {
		t.Fatalf("final analysis version=%d found=%v err=%v, want 2", rec.Version, found, err)
	}
}

// MINIPRO-7: SM-2 interval growth must be capped. Uncapped, repeated
// perfect grades overflow time.Time's marshalable range and every later
// PutReview fails with a JSON year error (found via the concurrent test).
func TestMinipro7SM2IntervalCapped(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	card := storage.ReviewRecord{ID: "c", OwnerID: "guest", Easiness: defaultEasiness}
	for i := 0; i < 200; i++ {
		card = ApplySM2(card, 5, now)
		if card.IntervalDays > 36500 {
			t.Fatalf("interval %d exceeds cap at step %d", card.IntervalDays, i)
		}
		if card.DueAt.Year() > 9999 {
			t.Fatalf("due year overflow at step %d: %v", i, card.DueAt)
		}
		if _, err := json.Marshal(card); err != nil {
			t.Fatalf("card unmarshalable at step %d: %v", i, err)
		}
	}
	if card.Attempts != 200 {
		t.Fatalf("attempts=%d want 200", card.Attempts)
	}
}

// MINIPRO-7 §4/§6: concurrent SM-2 submissions for one card must each count
// exactly once (Attempts), not collapse into the last writer's snapshot.
func TestMinipro7ReviewConcurrentSubmitCountsAttempts(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)
	h := APIHandler(mgr)

	const racers = 24
	start := make(chan struct{})
	var wg sync.WaitGroup
	codes := make(chan string, racers)
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/repertoire/review",
				strings.NewReader(`{"repertoireId":"rep-7","moveUci":"e2e4","grade":4}`)))
			codes <- fmt.Sprintf("%d %s", rec.Code, rec.Body.String())
		}()
	}
	close(start)
	wg.Wait()
	close(codes)
	for code := range codes {
		if !strings.HasPrefix(code, "200") {
			t.Fatalf("review submit: %s", code)
		}
	}
	records, err := store.ListReviews("guest")
	if err != nil || len(records) != 1 {
		t.Fatalf("want exactly 1 card, got %d (%v)", len(records), err)
	}
	if records[0].Attempts != racers {
		t.Fatalf("lost review updates: attempts=%d want %d", records[0].Attempts, racers)
	}
}
