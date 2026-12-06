package server

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"go-satranc/internal/storage"
)

func TestOpeningStats(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	start := "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"
	for i, result := range []string{"1-0", "0-1", "1/2-1/2"} {
		if err := store.PutGame(storage.GameRecord{
			ID: string(rune('g' + i)), Variant: "standard", Result: result,
			PGN: "1. e4 e5 2. Nf3 Nc6 3. Bc4 Bc5 1-0", CreatedAt: time.Now(), UpdatedAt: time.Now(),
		}); err != nil {
			t.Fatal(err)
		}
	}
	mgr := newTestManager()
	mgr.SetStore(store)
	srv := newServerForTest(t, mgr)
	defer srv.Close()

	rec := httptest.NewRecorder()
	srv.Config.Handler.ServeHTTP(rec, httptest.NewRequest("GET", "/api/opening/explorer?fen="+url.QueryEscape(start), nil))
	var resp OpeningExplorerResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || !resp.OK {
		t.Fatalf("explorer failed: %s (%v)", rec.Body.String(), err)
	}
	if resp.SampleSize != 3 {
		t.Fatalf("sample size %d want 3", resp.SampleSize)
	}
	found := false
	for _, move := range resp.Moves {
		if move.UCI == "e2e4" {
			found = true
			if move.Games != 3 || move.White != 1 || move.Black != 1 || move.Draw != 1 {
				t.Fatalf("bad W/D/L aggregation: %+v", move)
			}
			if len(move.Continuations) == 0 || move.Continuations[0].Games == 0 {
				t.Fatalf("continuation aggregate missing: %+v", move.Continuations)
			}
			if strings.Contains(rec.Body.String(), "gameIds") {
				t.Fatal("public explorer leaked private game identifiers")
			}
		}
	}
	if !found {
		t.Fatalf("no e2e4 statistic: %+v", resp.Moves)
	}
}

func TestExplorerCacheInvalidation(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)
	srv := newServerForTest(t, mgr)
	defer srv.Close()
	start := "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"
	request := func() OpeningExplorerResponse {
		rec := httptest.NewRecorder()
		srv.Config.Handler.ServeHTTP(rec, httptest.NewRequest("GET", "/api/opening/explorer?fen="+url.QueryEscape(start), nil))
		var out OpeningExplorerResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := request().SampleSize; got != 0 {
		t.Fatalf("initial sample %d", got)
	}
	if err := store.PutGame(storage.GameRecord{
		ID: "new", Result: "1-0", PGN: "1. d4 d5 1-0", CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	if got := request().SampleSize; got != 1 {
		t.Fatalf("stale cache after new game: sample %d", got)
	}
	if len(explorerCache) > 64 {
		t.Fatalf("unbounded explorer cache: %d", len(explorerCache))
	}
}
