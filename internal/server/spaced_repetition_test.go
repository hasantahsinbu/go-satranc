package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go-satranc/internal/storage"
)

func TestSpacedRepetitionSM2Grades(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	base := storage.ReviewRecord{ID: "c", Easiness: defaultEasiness, IntervalDays: 6, Repetitions: 2}
	for grade := 0; grade <= 5; grade++ {
		got := ApplySM2(base, grade, now)
		again := ApplySM2(base, grade, now)
		if got != again {
			t.Fatalf("grade %d is not deterministic: %+v vs %+v", grade, got, again)
		}
		if got.Easiness < minEasiness {
			t.Fatalf("grade %d easiness below floor: %v", grade, got.Easiness)
		}
		if got.IntervalDays < 1 || got.LastGrade != grade || got.Attempts != 1 {
			t.Fatalf("grade %d bad card: %+v", grade, got)
		}
		if !got.DueAt.After(now) {
			t.Fatalf("grade %d due date not in the future", grade)
		}
		if grade < 3 {
			if got.Repetitions != 0 || got.IntervalDays != 1 {
				t.Fatalf("grade %d should reset the card: %+v", grade, got)
			}
		} else if got.Repetitions != base.Repetitions+1 {
			t.Fatalf("grade %d did not increase repetitions: %+v", grade, got)
		}
	}
	// A failed card relearns from one day even after a long interval.
	failed := ApplySM2(storage.ReviewRecord{Easiness: 2.5, IntervalDays: 90, Repetitions: 8}, 1, now)
	if failed.IntervalDays != 1 || failed.Repetitions != 0 {
		t.Fatalf("lapse did not reset the schedule: %+v", failed)
	}
	outOfRange := ApplySM2(base, 99, now)
	if outOfRange.LastGrade != 5 {
		t.Fatalf("grade was not clamped to 5: %+v", outOfRange)
	}
}

func TestSpacedRepetitionQueueAndHint(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr.SetStore(store)
	h := APIHandler(mgr)

	submit := func(move string, grade int) (int, ReviewResponse) {
		rec := postJSON(t, h, "/api/repertoire/review",
			`{"repertoireId":"rep","moveUci":"`+move+`","grade":`+itoa(grade)+`}`)
		var resp ReviewResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		return rec.Code, resp
	}

	// An attempt with grade 0 makes the card due immediately.
	status, first := submit("e2e4", 0)
	if status != http.StatusOK || !first.OK || first.Card == nil || first.Card.Attempts != 1 {
		t.Fatalf("first review: %d %+v", status, first)
	}
	// Re-submitting the same move updates one card, it does not duplicate it.
	if _, second := submit("e2e4", 0); second.Card == nil || second.Card.Attempts != 2 {
		t.Fatalf("duplicate card created: %+v", second)
	}
	for i := 0; i < 25; i++ {
		submit("move"+itoa(i), 0)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/repertoire/review", nil))
	var list ReviewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || !list.OK {
		t.Fatalf("queue: %v %s", err, rec.Body.String())
	}
	if len(list.Cards) > maxReviewQueue {
		t.Fatalf("queue exceeded its bound: %d", len(list.Cards))
	}
	seen := map[string]bool{}
	for _, card := range list.Cards {
		if seen[card.MoveUCI] {
			t.Fatalf("duplicate review entry %s", card.MoveUCI)
		}
		seen[card.MoveUCI] = true
	}

	// No hint before an attempt; the attempted card exposes one.
	hintRec := httptest.NewRecorder()
	h.ServeHTTP(hintRec, httptest.NewRequest(http.MethodGet,
		"/api/repertoire/hint?repertoireId=rep&moveUci=never-attempted", nil))
	var noHint ReviewResponse
	if err := json.Unmarshal(hintRec.Body.Bytes(), &noHint); err != nil || noHint.Hint != "" {
		t.Fatalf("hint before attempt: %v %s", err, hintRec.Body.String())
	}
	hintRec2 := httptest.NewRecorder()
	h.ServeHTTP(hintRec2, httptest.NewRequest(http.MethodGet,
		"/api/repertoire/hint?repertoireId=rep&moveUci=e2e4", nil))
	var withHint ReviewResponse
	if err := json.Unmarshal(hintRec2.Body.Bytes(), &withHint); err != nil || withHint.Hint != "e2e4" {
		t.Fatalf("hint after attempt: %v %s", err, hintRec2.Body.String())
	}
}
