package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/storage"
)

func TestTacticsMotifLabels(t *testing.T) {
	want := map[string]string{
		"fork":             "Çatal",
		"pin":              "Açmaz",
		"skewer":           "Şiş",
		"discoveredCheck":  "Ara şah",
		"smotheredMate":    "Boğmaca matı",
		"corridorMate":     "Koridor matı",
		"sacrificialMate":  "Fedalı mat",
		"backRankMate":     "Arka sıra matı",
		"mateInN":          "Mat ağı",
		"discoveredAttack": "Açılış saldırısı",
		"tactic":           "Taktik",
	}
	if len(TurkishMotifs) != len(want) {
		t.Fatalf("motif label count = %d, want %d", len(TurkishMotifs), len(want))
	}
	for key, label := range want {
		if TurkishMotifs[key] != label {
			t.Errorf("motif %q label = %q, want %q", key, TurkishMotifs[key], label)
		}
	}
}

// TestPuzzleRatingProgression fixes the rating transition: the same result
// sequence is deterministic and replaying a solved puzzle cannot inflate it.
func TestPuzzleRatingProgression(t *testing.T) {
	day := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	sequence := []struct {
		id      string
		rating  float64
		correct bool
	}{
		{"p1", 1200, true}, {"p2", 1400, true}, {"p3", 1000, false}, {"p4", 1300, true},
	}
	run := func() storage.PuzzleProgressRecord {
		progress := storage.PuzzleProgressRecord{UserID: "u"}
		for _, step := range sequence {
			progress = applyPuzzleResult(progress, step.id, step.rating, step.correct, day)
		}
		return progress
	}
	first, second := run(), run()
	if first.Rating != second.Rating || first.Streak != second.Streak {
		t.Fatalf("rating progression is not deterministic: %+v vs %+v", first, second)
	}
	if first.Rating <= defaultPuzzleRating {
		t.Fatalf("two wins and one loss did not raise rating: %v", first.Rating)
	}
	replayed := applyPuzzleResult(first, "p1", 1200, true, day)
	if replayed.Rating != first.Rating || replayed.Streak != first.Streak {
		t.Fatalf("duplicate puzzle inflated rating: %v -> %v", first.Rating, replayed.Rating)
	}
}

// TestPuzzleStreakReset checks consecutive-day advancement, wrong-answer and
// gap resets, and the bounded solved ledger used for duplicate protection.
func TestPuzzleStreakReset(t *testing.T) {
	progress := storage.PuzzleProgressRecord{UserID: "u"}
	d1 := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	progress = applyPuzzleResult(progress, "a", 1200, true, d1)
	if progress.Streak != 1 {
		t.Fatalf("first win streak = %d", progress.Streak)
	}
	progress = applyPuzzleResult(progress, "b", 1200, true, d1.AddDate(0, 0, 1))
	if progress.Streak != 2 || progress.BestStreak != 2 {
		t.Fatalf("consecutive-day streak = %d/%d", progress.Streak, progress.BestStreak)
	}
	progress = applyPuzzleResult(progress, "c", 1200, false, d1.AddDate(0, 0, 2))
	if progress.Streak != 0 {
		t.Fatalf("wrong answer did not reset streak: %d", progress.Streak)
	}
	progress = applyPuzzleResult(progress, "d", 1200, true, d1.AddDate(0, 0, 5))
	if progress.Streak != 1 {
		t.Fatalf("gap did not reset streak: %d", progress.Streak)
	}
	for i := 0; i < maxSolvedLedger+25; i++ {
		progress = applyPuzzleResult(progress, "bulk-"+itoa(i), 1200, true, d1.AddDate(0, 0, 6+i))
	}
	if len(progress.SolvedIDs) > maxSolvedLedger {
		t.Fatalf("solved ledger exceeded bound: %d", len(progress.SolvedIDs))
	}
}

func TestPuzzleProgressEndpoints(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr.SetStore(store)
	h := APIHandler(mgr)

	problem, _ := ai.PuzzleByID("bm01")
	move := problem.Solution[0]
	payload, _ := json.Marshal(PuzzleResultRequest{PuzzleID: problem.ID, FEN: problem.FEN, From: move[:2], To: move[2:4], Correct: false})
	rec := postJSON(t, h, "/api/tactics/result", string(payload))
	var result PuzzleProgressResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || !result.OK || result.Rating <= 0 || result.Streak != 1 {
		t.Fatalf("result: %v %s", err, rec.Body.String())
	}
	// Replaying the same solved puzzle must not move the persisted rating.
	rating := result.Rating
	rec = postJSON(t, h, "/api/tactics/result", string(payload))
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || result.Rating != rating {
		t.Fatalf("replay changed stored rating: %v %s", err, rec.Body.String())
	}

	for i := 0; i < 25; i++ {
		postJSON(t, h, "/api/repertoire/review", `{"repertoireId":"r","moveUci":"m`+itoa(i)+`","grade":0}`)
	}
	progressRec := httptest.NewRecorder()
	h.ServeHTTP(progressRec, httptest.NewRequest(http.MethodGet, "/api/tactics/progress", nil))
	var progress PuzzleProgressResponse
	if err := json.Unmarshal(progressRec.Body.Bytes(), &progress); err != nil || !progress.OK || progress.Progress == nil {
		t.Fatalf("progress: %v %s", err, progressRec.Body.String())
	}
	if len(progress.Progress.ReviewQueue) > maxReviewQueue {
		t.Fatalf("review queue not bounded: %d", len(progress.Progress.ReviewQueue))
	}
	if progress.Progress.Rating != rating {
		t.Fatalf("stored rating changed: %v want %v", progress.Progress.Rating, rating)
	}
}

func TestTacticsThemeFiltering(t *testing.T) {
	h := APIHandler(NewManagerWithConfig("internal", ""))
	motifRec := httptest.NewRecorder()
	h.ServeHTTP(motifRec, httptest.NewRequest(http.MethodGet, "/api/tactics/motifs", nil))
	if motifRec.Code != http.StatusOK {
		t.Fatalf("motifs status = %d", motifRec.Code)
	}
	var motifs TacticsResponse
	if err := json.Unmarshal(motifRec.Body.Bytes(), &motifs); err != nil || !motifs.OK || len(motifs.Motifs) != 11 {
		t.Fatalf("motifs: %v %s", err, motifRec.Body.String())
	}

	puzzleRec := httptest.NewRecorder()
	h.ServeHTTP(puzzleRec, httptest.NewRequest(http.MethodGet, "/api/tactics/puzzles?motif=fork", nil))
	if puzzleRec.Code != http.StatusOK {
		t.Fatalf("fork status = %d", puzzleRec.Code)
	}
	var filtered TacticsResponse
	if err := json.Unmarshal(puzzleRec.Body.Bytes(), &filtered); err != nil || !filtered.OK {
		t.Fatalf("fork puzzles: %v %s", err, puzzleRec.Body.String())
	}
	foundMF01 := false
	for _, p := range filtered.Puzzles {
		if p.Motif != ai.MotifFork {
			t.Fatalf("fork filter returned non-fork %+v", filtered.Puzzles)
		}
		if p.ID == "mf01" {
			foundMF01 = true
		}
	}
	if len(filtered.Puzzles) == 0 || !foundMF01 {
		t.Fatalf("fork filter returned %+v", filtered.Puzzles)
	}

	bad := httptest.NewRecorder()
	h.ServeHTTP(bad, httptest.NewRequest(http.MethodGet, "/api/tactics/puzzles?motif=unknown", nil))
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("unknown motif status = %d, want 400", bad.Code)
	}

	// Every tagged puzzle must have a verified, unique first solution move;
	// an unverified tag would be a fabricated motif.
	tagged := 0
	for _, p := range ai.Puzzles {
		if p.Motif == "" {
			continue
		}
		tagged++
		if _, ok := TurkishMotifs[p.Motif]; !ok {
			t.Errorf("puzzle %s has unknown motif %q", p.ID, p.Motif)
		}
		if err := ai.VerifyPuzzleUnique(p); err != nil {
			t.Errorf("puzzle %s motif %q is not verified: %v", p.ID, p.Motif, err)
		}
	}
	if tagged == 0 {
		t.Fatal("no puzzles carry a verified motif tag")
	}
}
