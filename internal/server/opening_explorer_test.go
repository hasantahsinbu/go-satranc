package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

func TestOpeningExplorerUsesCache(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	start := chess.NewGame()
	fen := start.FEN()
	call := func() OpeningExplorerResponse {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/opening/explorer?fen="+url.QueryEscape(fen), nil))
		var out OpeningExplorerResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	first, second := call(), call()
	if !first.OK || !second.OK || len(first.Moves) != len(second.Moves) {
		t.Fatalf("cached response differs: %+v vs %+v", first, second)
	}
	explorerMu.Lock()
	count := len(explorerCache)
	explorerMu.Unlock()
	if count == 0 {
		t.Fatal("explorer cache not populated")
	}
}

func TestOpeningExplorerEndpoint(t *testing.T) {
	st, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.PutGame(storage.GameRecord{
		ID: "g1", Variant: "standard", Result: "1-0",
		PGN: "[Result \"1-0\"]\n\n1. e4 e5 2. Nf3 Nc6 1-0",
	}); err != nil {
		t.Fatal(err)
	}
	mgr := NewManagerWithConfig("internal", "")
	mgr.SetStore(st)
	h := APIHandler(mgr)
	req := httptest.NewRequest(http.MethodGet, "/api/opening/explorer?fen="+url.QueryEscape(func() string { p := chess.NewGame(); return p.FEN() }()), nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	var resp OpeningExplorerResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK || len(resp.Moves) == 0 {
		t.Fatalf("empty explorer response: %s", rec.Body.String())
	}
	found := false
	for _, m := range resp.Moves {
		if m.UCI == "e2e4" && m.Games > 0 && m.White == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("saved game stats not aggregated: %+v", resp.Moves)
	}
}
