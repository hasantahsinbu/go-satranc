package server

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

func TestLessonSchema(t *testing.T) {
	if lessonSchemaErr != nil {
		t.Fatalf("embedded lesson schema invalid: %v", lessonSchemaErr)
	}
	if len(lessons) < 2 || len(lessonsByID) != len(lessons) {
		t.Fatalf("lesson registry inconsistent: %d lessons, %d by id", len(lessons), len(lessonsByID))
	}
	for _, lesson := range lessons {
		if lesson.Version < 1 || lesson.Source == "" || !hasTurkishMarker(lesson.TitleTR) {
			t.Fatalf("bad lesson metadata: %+v", lesson)
		}
	}
	startPos := chess.NewGame()
	bad := Lesson{ID: "x", Version: 1, TitleTR: "Açılış", Steps: []LessonStep{{FEN: startPos.FEN(), Move: "e2e4", NarrationTR: "Hamle yapılır.", Hint: "Piyonu sürün."}}}
	if err := ValidateLesson(bad); err == nil {
		t.Fatal("missing attribution accepted")
	}
	bad.Source = "kaynak"
	bad.TitleTR = "Opening"
	if err := ValidateLesson(bad); err == nil {
		t.Fatal("non-Turkish title accepted")
	}
}

func TestLessonStepLegality(t *testing.T) {
	srv := newServerForTest(t, newTestManager())
	defer srv.Close()
	lesson := lessons[0]
	first := lesson.Steps[0]
	wrong := postJSON(t, srv.Config.Handler, "/api/lesson/step", `{"lessonId":"`+lesson.ID+`","stepIndex":0,"from":"e2","to":"e5"}`)
	var stalled lessonResponse
	if err := json.Unmarshal(wrong.Body.Bytes(), &stalled); err != nil || stalled.StepIndex != 0 || stalled.Completed {
		t.Fatalf("illegal move advanced: %s (%v)", wrong.Body.String(), err)
	}
	right := postJSON(t, srv.Config.Handler, "/api/lesson/step", `{"lessonId":"`+lesson.ID+`","stepIndex":0,"from":"e2","to":"e4"}`)
	var advanced lessonResponse
	if err := json.Unmarshal(right.Body.Bytes(), &advanced); err != nil || !advanced.OK || advanced.StepIndex != 1 {
		t.Fatalf("legal move rejected: %s (%v)", right.Body.String(), err)
	}
	// Hint never reveals the destination before an attempt.
	hint := postJSON(t, srv.Config.Handler, "/api/lesson/hint", `{"lessonId":"`+lesson.ID+`","stepIndex":0,"attempted":false}`)
	var h lessonResponse
	_ = json.Unmarshal(hint.Body.Bytes(), &h)
	if h.HintFrom != first.Move[:2] || h.HintTo != "" {
		t.Fatalf("hint leaked solution: %+v", h)
	}
}

func TestLessonBadgeAndForgery(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	events := []BadgeEvent{
		{ID: "w1", UserID: "u1", Type: "game.win", At: now.Add(-time.Hour), Verified: true},
		{ID: "w1", UserID: "u1", Type: "game.win", At: now.Add(-time.Hour), Verified: true},
		{ID: "w2", UserID: "u1", Type: "game.win", At: now.Add(-time.Minute), Verified: false},
		{ID: "w3", UserID: "u1", Type: "game.win", At: now.Add(time.Hour), Verified: true},
		{ID: "f1", UserID: "other", Type: "game.win", At: now.Add(-time.Hour), Verified: true},
	}
	awards := EvaluateBadges("u1", now, events)
	if len(awards) != 1 || awards[0].BadgeID != "ilk-zafer" {
		t.Fatalf("forgery/replay unlocked wrong badges: %+v", awards)
	}

	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)
	srv := newServerForTest(t, mgr)
	defer srv.Close()
	sess, err := mgr.Sessions().Issue("", "badgeuser")
	if err != nil {
		t.Fatal(err)
	}
	token := sess.Token
	forgeBody := `{"userId":"badgeuser","sessionToken":"` + token + `","events":[{"id":"x","userId":"badgeuser","type":"game.win","verified":true,"at":"` + time.Now().UTC().Format(time.RFC3339Nano) + `"}]}`
	forge := postJSON(t, srv.Config.Handler, "/api/badges/evaluate", forgeBody)
	if forge.Code != http.StatusOK {
		t.Fatalf("evaluate status %d: %s", forge.Code, forge.Body.String())
	}
	var out badgeResponse
	_ = json.Unmarshal(forge.Body.Bytes(), &out)
	if len(out.Awards) != 0 {
		t.Fatalf("forged timestamp unlocked a badge: %+v", out.Awards)
	}
}

// V30-18 integrity gate: every lesson move must be legal in its exact
// position, checked with the same generator the game uses (not a string test).
func TestLessonIntegrity(t *testing.T) {
	for _, lesson := range lessons {
		for i, step := range lesson.Steps {
			pos, err := chess.FromFEN(step.FEN)
			if err != nil {
				t.Fatalf("%s step %d: %v", lesson.ID, i, err)
			}
			from, to := chess.ParseSquare(step.Move[:2]), chess.ParseSquare(step.Move[2:4])
			legal := false
			for _, m := range chess.GenerateLegalMoves(&pos) {
				if m.From == from && m.To == to {
					legal = true
					break
				}
			}
			if !legal {
				t.Fatalf("%s step %d has an unverified solution %s", lesson.ID, i, step.Move)
			}
		}
	}
}
