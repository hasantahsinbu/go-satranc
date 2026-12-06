package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

func TestProgressAggregationAuthorizationAndEmptyHistory(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, user := range []storage.User{{ID: "owner", Username: "owner"}, {ID: "opponent", Username: "opponent"}, {ID: "other", Username: "other"}, {ID: "empty", Username: "empty"}} {
		if err := store.PutUser(user); err != nil {
			t.Fatal(err)
		}
	}
	mgr := newTestManager()
	mgr.SetStore(store)
	session, _ := mgr.Sessions().Issue("owner", "")
	otherSession, _ := mgr.Sessions().Issue("other", "")
	emptySession, _ := mgr.Sessions().Issue("empty", "")
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	games := []storage.GameRecord{
		{ID: "g1", WhiteID: "owner", BlackID: "opponent", Variant: "standard", Result: "1-0", UpdatedAt: base.Add(2 * time.Hour)},
		{ID: "g2", WhiteID: "opponent", BlackID: "owner", Variant: "chess960", Result: "1-0", UpdatedAt: base.Add(time.Hour)},
		{ID: "g3", WhiteID: "owner", BlackID: "opponent", Variant: "standard", Result: "1/2-1/2", UpdatedAt: base.Add(3 * time.Hour)},
		{ID: "aborted", WhiteID: "owner", BlackID: "opponent", Variant: "atomic", Result: "1/2-1/2", UpdatedAt: base.Add(4 * time.Hour)},
		{ID: "foreign", WhiteID: "other", BlackID: "opponent", Variant: "standard", Result: "1-0", UpdatedAt: base},
		{ID: "guest", WhiteID: "owner", BlackID: "guest", Variant: "standard", Result: "1-0", UpdatedAt: base},
		{ID: "unfinished", WhiteID: "owner", BlackID: "opponent", Variant: "koth", Result: "*", UpdatedAt: base},
	}
	aborted, _ := json.Marshal(struct {
		Result chess.Result
	}{Result: chess.Draw("game aborted")})
	games[3].SnapshotJSON = string(aborted)
	for _, game := range games {
		if err := store.PutGame(game); err != nil {
			t.Fatal(err)
		}
	}
	point, _ := json.Marshal(ratingHistoryEvent{OwnerID: "owner", Variant: "standard", Rating: 1512, Deviation: 70, At: base.Add(2 * time.Hour)})
	if err := store.AppendGameEvent(storage.GameEvent{GameID: "g1", Type: "rating.history", Payload: string(point), CreatedAt: base}); err != nil {
		t.Fatal(err)
	}
	foreignPoint, _ := json.Marshal(ratingHistoryEvent{OwnerID: "other", Variant: "standard", Rating: 1800, At: base})
	_ = store.AppendGameEvent(storage.GameEvent{GameID: "g1", Type: "rating.history", Payload: string(foreignPoint), CreatedAt: base})

	request := func(token string) (int, ProgressResponse) {
		rec := httptest.NewRecorder()
		APIHandler(mgr).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/progress?token="+token, nil))
		var response ProgressResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		return rec.Code, response
	}
	status, response := request(session.Token)
	if status != http.StatusOK || !response.OK || response.Results.Games != 3 || response.Results.Wins != 1 || response.Results.Draws != 1 || response.Results.Losses != 1 {
		t.Fatalf("unexpected aggregate: %d %+v", status, response)
	}
	if len(response.Variants) != 2 || response.Variants[1].Variant != "standard" || response.Variants[1].WinRate != 50 {
		t.Fatalf("unexpected variants: %+v", response.Variants)
	}
	if len(response.RatingHistory) != 1 || response.RatingHistory[0].Rating != 1512 || response.RatingHistory[0].GameID != "g1" {
		t.Fatalf("unexpected rating history: %+v", response.RatingHistory)
	}
	status, empty := request(otherSession.Token)
	if status != http.StatusOK || empty.Results.Games != 1 || len(empty.RatingHistory) != 0 || len(empty.Variants) != 1 {
		t.Fatalf("own/foreign data was mixed: %d %+v", status, empty)
	}
	status, noHistory := request(emptySession.Token)
	if status != http.StatusOK || noHistory.Results.Games != 0 || len(noHistory.RatingHistory) != 0 || len(noHistory.Variants) != 0 {
		t.Fatalf("empty history = %d %+v", status, noHistory)
	}
	if err := store.PutRating(storage.Rating{UserID: "other", Variant: "standard", Rating: 1500, Deviation: 80, UpdatedAt: base}); err != nil {
		t.Fatal(err)
	}
	_, current := request(otherSession.Token)
	if len(current.RatingHistory) != 1 || !current.RatingHistory[0].Current {
		t.Fatalf("current-only fallback = %+v", current.RatingHistory)
	}
	rec := httptest.NewRecorder()
	APIHandler(mgr).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/progress", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status = %d", rec.Code)
	}
}

func TestRatingHistoryWrittenOnlyForRatedResults(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, id := range []string{"host", "guest"} {
		if err := store.PutUser(storage.User{ID: id, Username: id}); err != nil {
			t.Fatal(err)
		}
	}
	mgr := newTestManager()
	mgr.SetStore(store)
	room := &Room{ID: "rated-room", Host: &Seat{ID: "host", Color: chess.White}, Guest: &Seat{ID: "guest", Color: chess.Black}, Settings: Settings{Variant: "standard"}}
	mgr.Ratings().RecordRoomResult(room, chess.Win(chess.White, "checkmate"))
	events, _ := store.GameEvents(room.ID)
	count := 0
	for _, event := range events {
		if event.Type == "rating.history" {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("rating history events = %d, want 2", count)
	}
	mgr.Ratings().RecordRoomResult(room, chess.Draw("game aborted"))
	after, _ := store.GameEvents(room.ID)
	if len(after) != len(events) {
		t.Fatal("aborted game changed rating history")
	}
}
