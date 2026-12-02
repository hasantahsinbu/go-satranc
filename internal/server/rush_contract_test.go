package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go-satranc/internal/storage"
)

// TestRushContract is the V30-01 regression: a forged client score, strike
// count and timestamp can never influence the server verdict.
func TestRushContract(t *testing.T) {
	mgr := newTestManager()
	base := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	mgr.Rush().now = func() time.Time { return base }
	srv := newServerForTest(t, mgr)
	defer srv.Close()

	start := postJSON(t, srv.Config.Handler, "/api/rush/start", `{"mode":"rush","durationSec":180,"clientId":"c1"}`)
	var started RushResponse
	if err := json.Unmarshal(start.Body.Bytes(), &started); err != nil || !started.OK || started.SessionID == "" {
		t.Fatalf("bad start response: %d %s (%v)", start.Code, start.Body.String(), err)
	}
	if started.DurationSec != RushDuration3Min {
		t.Fatalf("server did not own duration: %d", started.DurationSec)
	}

	// A forged solved event for a non-existent puzzle must be rejected.
	forged := postJSON(t, srv.Config.Handler, "/api/rush/event", `{"sessionId":"`+started.SessionID+`","eventId":"e1","puzzleId":"no-such-puzzle","outcome":"solved","score":99999,"strikes":0,"timestamp":9999999999999}`)
	if forged.Code != http.StatusBadRequest {
		t.Fatalf("forged event accepted: %d %s", forged.Code, forged.Body.String())
	}

	// A verified legal wrong move is a failed event; the claimed outcome and
	// client score are both ignored in favour of server verification.
	ev := postJSON(t, srv.Config.Handler, "/api/rush/event", `{"sessionId":"`+started.SessionID+`","eventId":"e2","puzzleId":"tk01","outcome":"solved","fen":"6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1","from":"a1","to":"a2","score":99999,"timestamp":1}`)
	if ev.Code != http.StatusOK {
		t.Fatalf("event status %d: %s", ev.Code, ev.Body.String())
	}
	var after RushResponse
	_ = json.Unmarshal(ev.Body.Bytes(), &after)
	if after.Score != 0 || after.Strikes != 1 {
		t.Fatalf("client fields leaked into verdict: %+v", after)
	}

	finish := postJSON(t, srv.Config.Handler, "/api/rush/finish", `{"sessionId":"`+started.SessionID+`","score":99999,"strikes":0,"timestamp":1}`)
	var verdict RushResponse
	if err := json.Unmarshal(finish.Body.Bytes(), &verdict); err != nil {
		t.Fatal(err)
	}
	if !verdict.OK || verdict.Score != 0 || verdict.Strikes != 1 || verdict.Status != "finished" {
		t.Fatalf("forged finish verdict: %+v", verdict)
	}
}

func TestRushScoreFixtures(t *testing.T) {
	fixtures := []struct {
		name    string
		events  []storage.RushEvent
		score   int
		strikes int
	}{
		{"empty", nil, 0, 0},
		{"first solve", []storage.RushEvent{{EventID: "a", Outcome: "solved"}}, 12, 0},
		{"boundary streak", []storage.RushEvent{
			{EventID: "1", Outcome: "solved"}, {EventID: "2", Outcome: "solved"},
			{EventID: "3", Outcome: "solved"}, {EventID: "4", Outcome: "solved"},
		}, 12 + 14 + 16 + 18, 0},
		{"reset", []storage.RushEvent{
			{EventID: "1", Outcome: "solved"}, {EventID: "2", Outcome: "failed"},
			{EventID: "3", Outcome: "solved"},
		}, 24, 1},
		{"duplicate ignored", []storage.RushEvent{
			{EventID: "1", Outcome: "solved"}, {EventID: "1", Outcome: "solved"},
		}, 12, 0},
	}
	for _, tc := range fixtures {
		t.Run(tc.name, func(t *testing.T) {
			score, strikes := ScoreRushEvents(tc.events)
			if score != tc.score || strikes != tc.strikes {
				t.Fatalf("score=%d strikes=%d, want %d/%d", score, strikes, tc.score, tc.strikes)
			}
		})
	}
}

func TestRushTiming(t *testing.T) {
	mgr := newTestManager()
	base := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	now := base
	mgr.Rush().now = func() time.Time { return now }
	for _, duration := range []int{RushDuration3Min, RushDuration5Min} {
		session, err := mgr.Rush().Start("u1", "rush", duration)
		if err != nil {
			t.Fatal(err)
		}
		// The client claims to be ten minutes ahead; the server clock is not.
		now = base.Add(10 * time.Minute)
		if _, err := mgr.Rush().Record(session.ID, "e"+session.ID, "p1", "failed", now); err == nil {
			t.Fatal("post-deadline event was accepted")
		}
		finished, err := mgr.Rush().Finish(session.ID)
		if err != nil {
			t.Fatal(err)
		}
		if finished.Status != "expired" {
			t.Fatalf("duration %d: status %s, want expired (client clock must not extend the run)", duration, finished.Status)
		}
		now = base
	}
}

func TestRushSurvivalTerminal(t *testing.T) {
	mgr := newTestManager()
	base := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	mgr.Rush().now = func() time.Time { return base }
	session, err := mgr.Rush().Start("u1", "survival", 9999)
	if err != nil {
		t.Fatalf("survival start: %v", err)
	}
	if session.DurationSec != 0 {
		t.Fatalf("survival must not use a wall-clock deadline: %d", session.DurationSec)
	}
	for i := 0; i < RushSurvivalStrikes; i++ {
		if _, err := mgr.Rush().Record(session.ID, string(rune('a'+i)), "p1", "failed", base); err != nil {
			t.Fatalf("strike %d: %v", i, err)
		}
	}
	if _, err := mgr.Rush().Record(session.ID, "after", "p1", "solved", base); err == nil {
		t.Fatal("event accepted after terminal strike")
	}
	finished, err := mgr.Rush().Finish(session.ID)
	if err != nil || finished.Strikes != RushSurvivalStrikes {
		t.Fatalf("bad terminal session: %+v %v", finished, err)
	}
}

func TestRushBestPersistence(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)
	base := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	mgr.Rush().now = func() time.Time { return base }
	session, err := mgr.Rush().Start("u1", "rush", RushDuration3Min)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		_, _ = mgr.Rush().Record(session.ID, string(rune('a'+i)), "p1", "solved", base)
	}
	if _, err := mgr.Rush().Finish(session.ID); err != nil {
		t.Fatal(err)
	}
	best, found, err := store.GetRushBest("u1", "rush")
	if err != nil || !found || best.Score != 12+14+16 || best.SessionID != session.ID {
		t.Fatalf("bad persisted best: %+v %v %v", best, found, err)
	}
	// Replay must not inflate the stored best.
	_, _ = mgr.Rush().Record(session.ID, "a", "p1", "solved", base)
	if _, err := mgr.Rush().Finish(session.ID); err != nil {
		t.Fatal(err)
	}
	best2, _, _ := store.GetRushBest("u1", "rush")
	if best2.Score != best.Score {
		t.Fatalf("replay inflated best: %d -> %d", best.Score, best2.Score)
	}
}

func newServerForTest(t *testing.T, mgr *Manager) *httptestServer {
	t.Helper()
	return httptest.NewServer(APIHandler(mgr))
}

// httptestServer keeps the call sites above short while preserving the
// standard library type.
type httptestServer = httptest.Server
