package server

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/storage"
)

func TestAuditRushDerivesOutcomeFromLegalMove(t *testing.T) {
	problem, ok := ai.PuzzleByID("tk01")
	if !ok || len(problem.Solution) == 0 {
		t.Fatal("tk01 fixture is unavailable")
	}
	for _, tc := range []struct {
		name    string
		uci     string
		want    string
		wantErr bool
	}{
		{name: "correct move", uci: problem.Solution[0], want: "solved"},
		{name: "legal wrong move", uci: "a1a2", want: "failed"},
		{name: "illegal move", uci: "a1h1", wantErr: true},
		{name: "malformed move", uci: "zzzz", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			from, to, promo := tc.uci[:2], tc.uci[2:4], ""
			if len(tc.uci) == 5 {
				promo = tc.uci[4:]
			}
			got, err := verifyPuzzleEvent(problem.ID, problem.FEN, from, to, promo)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("outcome = %q, want rejection", got)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("outcome = %q, err=%v, want %q", got, err, tc.want)
			}
		})
	}
	if _, err := verifyPuzzleEvent("missing", "", "a1", "a2", ""); err == nil {
		t.Fatal("unknown puzzle was accepted")
	}
}

func TestAuditRushHandlerIgnoresClaimedOutcome(t *testing.T) {
	mgr := newTestManager()
	h := APIHandler(mgr)
	problem, _ := ai.PuzzleByID("tk01")
	for _, tc := range []struct {
		name        string
		uci         string
		claimed     string
		wantScore   int
		wantStrikes int
	}{
		{name: "correct cannot be claimed failed", uci: problem.Solution[0], claimed: "failed", wantScore: 12},
		{name: "wrong cannot be claimed solved", uci: "a1a2", claimed: "solved", wantStrikes: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start := postJSON(t, h, "/api/rush/start", `{"mode":"rush","durationSec":180,"clientId":"rush-audit"}`)
			var started RushResponse
			if err := json.Unmarshal(start.Body.Bytes(), &started); err != nil || !started.OK {
				t.Fatalf("start: %d %s", start.Code, start.Body.String())
			}
			payload, _ := json.Marshal(RushEventRequest{
				SessionID: started.SessionID, EventID: "event-1", PuzzleID: problem.ID,
				Outcome: tc.claimed, FEN: problem.FEN, From: tc.uci[:2], To: tc.uci[2:4],
			})
			rec := postJSON(t, h, "/api/rush/event", string(payload))
			if rec.Code != http.StatusOK {
				t.Fatalf("event: %d %s", rec.Code, rec.Body.String())
			}
			var response RushResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if response.Score != tc.wantScore || response.Strikes != tc.wantStrikes {
				t.Fatalf("score/strikes = %d/%d, want %d/%d: %s", response.Score, response.Strikes, tc.wantScore, tc.wantStrikes, rec.Body.String())
			}
		})
	}
}

func TestAuditRushRejectsLateEventsAndRestores(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	mgr.Rush().now = func() time.Time { return now }
	session, err := mgr.Rush().Start("owner", "rush", RushDuration3Min)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.Rush().Record(session.ID, "before", "p1", "solved", time.Time{}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(RushDuration3Min*time.Second + time.Nanosecond)
	if _, err := mgr.Rush().Record(session.ID, "late", "p1", "solved", time.Time{}); err == nil {
		t.Fatal("event after the authoritative deadline was accepted")
	}
	// An exact idempotent replay does not add a new event or change the score.
	replayed, err := mgr.Rush().Record(session.ID, "before", "p1", "solved", time.Time{})
	if err != nil || len(replayed.Events) != 1 || replayed.Score != 12 {
		t.Fatalf("idempotent replay changed the run: %+v, %v", replayed, err)
	}

	restarted := newTestManager()
	restarted.SetStore(store)
	restored, found := restarted.Rush().Get(session.ID)
	if !found || restored.Score != 12 || len(restored.Events) != 1 || restored.OwnerID != "owner" {
		t.Fatalf("session was not restored: %+v, found=%v", restored, found)
	}
	restored.Events[0].EventID = "caller-mutation"
	again, _ := restarted.Rush().Get(session.ID)
	if again.Events[0].EventID != "before" {
		t.Fatal("Get exposed mutable internal session history")
	}
}

func TestAuditRushRejectsEmptyEventID(t *testing.T) {
	mgr := newTestManager()
	session, err := mgr.Rush().Start("owner", "survival", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.Rush().Record(session.ID, " ", "p1", "failed", time.Time{}); err == nil {
		t.Fatal("empty event id accepted")
	}
	if _, err := mgr.Rush().Record(session.ID, "valid", "p1", "failed", time.Time{}); err != nil {
		t.Fatal(err)
	}
	got, _ := mgr.Rush().Get(session.ID)
	if got.Strikes != 1 || len(got.Events) != 1 {
		t.Fatalf("valid event after rejected id was not recorded: %+v", got)
	}
}
