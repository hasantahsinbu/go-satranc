package server

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"go-satranc/internal/rating"
	"go-satranc/internal/storage"
)

func TestHeadToHeadDedupe(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, rec := range []storage.GameRecord{
		{ID: "g1", WhiteID: "a", BlackID: "b", Result: "1-0", Variant: "standard", UpdatedAt: time.Now()},
		{ID: "g1", WhiteID: "a", BlackID: "b", Result: "1-0", Variant: "standard", UpdatedAt: time.Now()},
		{ID: "g2", WhiteID: "b", BlackID: "a", Result: "0-1", Variant: "standard", UpdatedAt: time.Now()},
		{ID: "g3", WhiteID: "a", BlackID: "b", Result: "1/2-1/2", Variant: "atomic", UpdatedAt: time.Now()},
	} {
		if err := store.PutGame(rec); err != nil {
			t.Fatal(err)
		}
	}
	mgr := newTestManager()
	mgr.SetStore(store)
	srv := newServerForTest(t, mgr)
	defer srv.Close()
	path := "/api/h2h?playerA=a&playerB=b&variant=standard"
	rec := httptest.NewRecorder()
	srv.Config.Handler.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	var out h2hResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Scorecard == nil {
		t.Fatalf("h2h failed: %s (%v)", rec.Body.String(), err)
	}
	if out.Scorecard.Games != 2 || out.Scorecard.WinsA != 2 || out.Scorecard.Draws != 0 {
		t.Fatalf("replay inflated scorecard: %+v", out.Scorecard)
	}
}

func TestLeaderboardRatings(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.PutUser(storage.User{ID: "u1", Username: "ali", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutUser(storage.User{ID: "u2", Username: "veli", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutRating(storage.Rating{UserID: "u1", Variant: "standard", Rating: 1600, Deviation: 40, UpdatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutRating(storage.Rating{UserID: "u2", Variant: "standard", Rating: 1400, Deviation: 120, UpdatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	mgr := newTestManager()
	mgr.SetStore(store)
	srv := newServerForTest(t, mgr)
	defer srv.Close()
	rec := httptest.NewRecorder()
	srv.Config.Handler.ServeHTTP(rec, httptest.NewRequest("GET", "/api/leaderboard?variant="+url.QueryEscape("standard"), nil))
	var out leaderboardResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.Entries) != 2 {
		t.Fatalf("leaderboard failed: %s (%v)", rec.Body.String(), err)
	}
	if out.Entries[0].UserID != "u1" || out.Entries[0].Rank != 1 || out.Entries[0].Provisional {
		t.Fatalf("bad leaderboard: %+v", out.Entries[0])
	}
	if !out.Entries[1].Provisional {
		t.Fatalf("small sample not flagged: %+v", out.Entries[1])
	}
	_ = rating.New()
}
