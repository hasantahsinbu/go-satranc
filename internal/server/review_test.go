package server

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

func completedReviewGame(t *testing.T, mgr *Manager) (*Game, string) {
	t.Helper()
	g, id := mgr.Create(Settings{TimeControl: "casual", Variant: "standard", Difficulty: "1"})
	g.mu.Lock()
	g.multiplayer = true
	g.whiteID, g.blackID = "white-user", "black-user"
	for _, token := range []string{"f2f3", "e7e5", "g2g4", "d8h4"} {
		mv, ok := parseUCIMove(&g.pos, token)
		if !ok || !g.applyMove(mv) {
			g.mu.Unlock()
			t.Fatalf("could not create completed game at %s", token)
		}
	}
	g.mu.Unlock()
	return g, id
}

func reviewRequest(t *testing.T, handler http.Handler, method, id, token string) (int, GameReviewResponse) {
	t.Helper()
	req := httptest.NewRequest(method, "/api/game/"+id+"/review?sessionToken="+token, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	var response GameReviewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("invalid review response %d: %s", rec.Code, rec.Body.String())
	}
	return rec.Code, response
}

func waitReviewJob(t *testing.T, mgr *Manager, revision string) *reviewJob {
	t.Helper()
	job := mgr.currentReviewJob(revision)
	if job == nil {
		t.Fatal("review job was not started")
	}
	select {
	case <-job.done:
	case <-time.After(8 * time.Second):
		t.Fatal("review job did not finish")
	}
	return job
}

func TestGameReviewOwnershipCacheAndRestart(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	mgr := newTestManager()
	mgr.SetStore(store)
	_, id := completedReviewGame(t, mgr)
	white, _ := mgr.Sessions().Issue("white-user", "")
	black, _ := mgr.Sessions().Issue("black-user", "")
	spectator, _ := mgr.Sessions().Issue("spectator", "")
	handler := APIHandler(mgr)

	status, response := reviewRequest(t, handler, http.MethodGet, id, spectator.Token)
	if status != http.StatusForbidden || response.OK {
		t.Fatalf("spectator review = %d %+v", status, response)
	}
	status, response = reviewRequest(t, handler, http.MethodPost, id, white.Token)
	if status != http.StatusAccepted || response.Status != "running" {
		t.Fatalf("start review = %d %+v", status, response)
	}
	job := waitReviewJob(t, mgr, response.Revision)
	if job.status != "complete" {
		t.Fatalf("review failed: %s", job.err)
	}
	status, first := reviewRequest(t, handler, http.MethodGet, id, black.Token)
	if status != http.StatusOK || first.Review == nil || len(first.Review.Plies) != 4 {
		t.Fatalf("black participant review = %d %+v", status, first)
	}
	if first.Review.Summary.WhiteAccuracy == nil || first.Review.Summary.BlackAccuracy == nil {
		t.Fatal("played sides must have accuracy")
	}
	events, _ := store.GameEvents(id)
	countComplete := func() int {
		n := 0
		for _, ev := range events {
			if ev.Type == "review.complete" {
				n++
			}
		}
		return n
	}
	before := countComplete()
	for i := 0; i < 3; i++ {
		status, again := reviewRequest(t, handler, http.MethodPost, id, white.Token)
		if status != http.StatusOK || again.Status != "complete" {
			t.Fatalf("cache request = %d %+v", status, again)
		}
	}
	events, _ = store.GameEvents(id)
	if got := countComplete(); got != before {
		t.Fatalf("duplicate review records: before=%d after=%d", before, got)
	}
	if status, stale := reviewRequest(t, handler, http.MethodGet, id+"?revision=bad", white.Token); status != http.StatusNotFound || stale.Error == "" {
		// The query is part of the id in this helper, so it is a missing game.
		t.Fatalf("invalid id behavior = %d %+v", status, stale)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/game/"+id+"/review?sessionToken="+white.Token+"&revision=stale", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("stale revision status = %d", rec.Code)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	restored := newTestManager()
	restored.SetStore(reopened)
	if err := restored.RestoreGames(); err != nil {
		t.Fatal(err)
	}
	// The old session token is durable and remains valid in the new manager.
	status, persisted := reviewRequest(t, APIHandler(restored), http.MethodGet, id, white.Token)
	if status != http.StatusOK || persisted.Review == nil || persisted.Review.Revision != first.Review.Revision {
		t.Fatalf("restart cache = %d %+v", status, persisted)
	}
}

func TestGameReviewRejectsUnfinishedMissingAndBadIDs(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)
	session, _ := mgr.Sessions().Issue("owner", "")
	g, id := mgr.Create(Settings{TimeControl: "casual"})
	g.mu.Lock()
	g.setOwnerLocked("owner")
	g.mu.Unlock()
	handler := APIHandler(mgr)
	if status, _ := reviewRequest(t, handler, http.MethodPost, id, session.Token); status != http.StatusConflict {
		t.Fatalf("unfinished status = %d", status)
	}
	if status, _ := reviewRequest(t, handler, http.MethodPost, "missing", session.Token); status != http.StatusNotFound {
		t.Fatalf("missing status = %d", status)
	}
	if status, _ := reviewRequest(t, handler, http.MethodPost, "../bad", session.Token); status != http.StatusBadRequest {
		t.Fatalf("bad id status = %d", status)
	}
}

func TestReviewCancellationDoesNotPersistAndCanRetry(t *testing.T) {
	mgr := newTestManager()
	_, id := completedReviewGame(t, mgr)
	original := gameReviewSearch
	started := make(chan struct{})
	var calls atomic.Int32
	gameReviewSearch = func(pos chess.Position, cfg ai.Level, deadline time.Time, cancel <-chan struct{}) (ai.Evaluation, ai.SearchResult) {
		if calls.Add(1) == 1 {
			close(started)
		}
		<-cancel
		return ai.Evaluation{}, ai.SearchResult{}
	}
	defer func() { gameReviewSearch = original }()
	data := func() reviewGameData {
		g, _ := mgr.Get(id)
		g.mu.Lock()
		defer g.mu.Unlock()
		return g.reviewDataLocked()
	}()
	revision := gameReviewRevision(data)
	job := mgr.startReview(data, revision)
	<-started
	job.cancel()
	waitReviewJob(t, mgr, revision)
	if job.status != "failed" || job.review != nil {
		t.Fatalf("cancelled job = %+v", job)
	}
	gameReviewSearch = original
	retry := mgr.startReview(data, revision)
	if retry == job {
		t.Fatal("failed job was not retryable")
	}
	waitReviewJob(t, mgr, revision)
	if retry.status != "complete" {
		t.Fatalf("retry failed: %s", retry.err)
	}
}

func TestReviewWinProbabilityAccuracyAndClassificationBoundaries(t *testing.T) {
	values := []float64{reviewWinProbability(0, 0), reviewWinProbability(100, 0), reviewWinProbability(400, 0), reviewWinProbability(1000000, 0)}
	if values[0] != 50 || !(values[0] < values[1] && values[1] < values[2] && values[2] < values[3]) {
		t.Fatalf("non-monotonic probabilities: %v", values)
	}
	if reviewWinProbability(0, 1) != 100 || reviewWinProbability(0, -1) != 0 || math.IsNaN(values[3]) {
		t.Fatal("mate/bounds conversion is invalid")
	}
	if got := accuracyFromWinLoss(nil); got != nil {
		t.Fatalf("empty side accuracy = %v, want null", *got)
	}
	if got := accuracyFromWinLoss([]float64{0, 10, 20}); got == nil || *got != 75 {
		t.Fatalf("accuracy = %v, want 75", got)
	}
	pos := chess.NewGame()
	played := chess.GenerateLegalMoves(&pos)[0]
	cases := []struct {
		loss float64
		want string
	}{
		{2, "Good"}, {2.01, "Inaccuracy ?!"}, {6, "Inaccuracy ?!"},
		{6.01, "Mistake ?"}, {15, "Mistake ?"}, {15.01, "Blunder ??"},
	}
	for _, tc := range cases {
		post := pos.Clone()
		chess.MakeMove(&post, played)
		got := reviewClassification(tc.loss, chess.Move{}, chess.Move{}, &pos, &post,
			GameReviewEvaluation{}, GameReviewEvaluation{Depth: 2}, chess.White)
		if got != tc.want {
			t.Errorf("loss %.2f = %q, want %q", tc.loss, got, tc.want)
		}
	}
}

func TestGenerateReviewDeterministicAndEmptySides(t *testing.T) {
	mgr := newTestManager()
	g, _ := completedReviewGame(t, mgr)
	g.mu.Lock()
	data := g.reviewDataLocked()
	g.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	first, err := generateGameReview(ctx, data, gameReviewRevision(data))
	if err != nil {
		t.Fatal(err)
	}
	second, err := generateGameReview(ctx, data, gameReviewRevision(data))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first.Plies, second.Plies) || !reflect.DeepEqual(first.Summary, second.Summary) {
		t.Fatal("identical review inputs produced different analysis")
	}
	initial := chess.NewGame()
	empty := reviewGameData{id: "empty", initialFEN: initial.FEN(), variant: "standard", result: chess.Draw("test")}
	review, err := generateGameReview(context.Background(), empty, "revision")
	if err != nil {
		t.Fatal(err)
	}
	if review.Summary.WhiteAccuracy != nil || review.Summary.BlackAccuracy != nil || len(review.Plies) != 0 {
		t.Fatalf("empty review summary = %+v", review.Summary)
	}
	if !strings.HasSuffix(review.PGN, "\n") && review.PGN != "" {
		t.Fatal("authoritative PGN must retain its final newline")
	}
}
