package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"go-satranc/internal/chess"
)

func TestPolyglotBookSurfacing(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	start := chess.NewGame()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/openings/lookup?fen="+url.QueryEscape(start.FEN()), nil))
	var lookup OpeningsLookupResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &lookup); err != nil {
		t.Fatal(err)
	}
	if lookup.Book == nil || !lookup.Book.Found || len(lookup.Book.Moves) < 2 {
		t.Fatalf("book missing on lookup: %+v", lookup.Book)
	}
	if lookup.Book.Source == "" || lookup.Book.Entries <= 0 || lookup.Book.TotalWeight <= 0 {
		t.Fatalf("book metadata = %+v", lookup.Book)
	}
	var probability float64
	for _, move := range lookup.Book.Moves {
		if move.UCI == "" || move.SAN == "" || move.Weight <= 0 || move.Probability <= 0 {
			t.Fatalf("bad book move = %+v", move)
		}
		probability += move.Probability
	}
	if probability < 0.99 || probability > 1.01 {
		t.Fatalf("probabilities sum to %v", probability)
	}

	// Non-standard variants never fabricate a Polyglot key.
	c960 := chess.Chess960StartPosition(518)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/openings/lookup?fen="+url.QueryEscape(c960.FEN()), nil))
	var unsupported OpeningsLookupResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &unsupported); err != nil {
		t.Fatal(err)
	}
	if unsupported.Book == nil || unsupported.Book.Found || unsupported.Book.Reason == "" {
		t.Fatalf("variant book payload = %+v", unsupported.Book)
	}

	// Analysis endpoints and explorer surface the same book.
	analyze := postJSON(t, h, "/api/analyze/position", `{"fen":"`+start.FEN()+`","multiPv":2,"budgetMs":30}`)
	var analyzed AnalyzePositionResponse
	if err := json.Unmarshal(analyze.Body.Bytes(), &analyzed); err != nil || !analyzed.OK {
		t.Fatalf("analyze: %v %s", err, analyze.Body.String())
	}
	if analyzed.Book == nil || !analyzed.Book.Found {
		t.Fatalf("analyze book = %+v", analyzed.Book)
	}
	moveRec := postJSON(t, h, "/api/analysis/move", `{"fen":"`+start.FEN()+`","from":"e2","to":"e4"}`)
	var moved AnalysisMoveResponse
	if err := json.Unmarshal(moveRec.Body.Bytes(), &moved); err != nil || !moved.OK {
		t.Fatalf("analysis move: %v %s", err, moveRec.Body.String())
	}
	if moved.Book == nil || !moved.Book.Found {
		t.Fatalf("analysis move book = %+v", moved.Book)
	}
	explorerRec := httptest.NewRecorder()
	h.ServeHTTP(explorerRec, httptest.NewRequest(http.MethodGet, "/api/opening/explorer?fen="+url.QueryEscape(start.FEN()), nil))
	var explorer OpeningExplorerResponse
	if err := json.Unmarshal(explorerRec.Body.Bytes(), &explorer); err != nil || !explorer.OK {
		t.Fatalf("explorer: %v %s", err, explorerRec.Body.String())
	}
	if explorer.Book == nil || !explorer.Book.Found || len(explorer.Book.Moves) < 2 {
		t.Fatalf("explorer book = %+v", explorer.Book)
	}
	foundWeighted := false
	for _, move := range explorer.Moves {
		if move.BookWeight > 0 && move.BookSource != "" {
			foundWeighted = true
		}
	}
	if !foundWeighted {
		t.Fatalf("explorer moves missing book weights: %+v", explorer.Moves)
	}

	// Config advertises the seven rating pools and book state.
	cfgRec := httptest.NewRecorder()
	h.ServeHTTP(cfgRec, httptest.NewRequest(http.MethodGet, "/api/config", nil))
	var cfg ConfigResponse
	if err := json.Unmarshal(cfgRec.Body.Bytes(), &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Variants) != 7 || !cfg.TVEnabled {
		t.Fatalf("config variants/tv = %+v", cfg)
	}
	if cfg.BookSource == "" || cfg.BookEntries <= 0 || !cfg.OwnBook {
		t.Fatalf("config book = %+v", cfg)
	}
	foundAntichess := false
	for _, variant := range cfg.Variants {
		if variant == string(chess.VariantAntichess) {
			foundAntichess = true
		}
	}
	if !foundAntichess {
		t.Fatalf("antichess missing from config variants: %+v", cfg.Variants)
	}
}
