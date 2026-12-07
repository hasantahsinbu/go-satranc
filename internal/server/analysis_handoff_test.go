package server

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestAnalysisMoveSequenceAndPositionMetadata(t *testing.T) {
	h := APIHandler(NewManagerWithConfig("internal", ""))
	rec := postJSON(t, h, "/api/analysis/move", `{"moves":["e4","e5","Nf3"],"variant":"standard"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var resp AnalysisMoveResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK || resp.SAN != "Nf3" || resp.UCI != "g1f3" || resp.Turn != "b" || resp.Status != "playing" || resp.Result != "*" {
		t.Fatalf("unexpected sequence state: %+v", resp)
	}
	if len(resp.LegalMoves) == 0 {
		t.Fatal("active position has no legal moves")
	}
}

func TestAnalysisMoveCustomTurnAndCheckmateStatus(t *testing.T) {
	h := APIHandler(NewManagerWithConfig("internal", ""))
	custom := "r1bqkb1r/pppp1ppp/2n2n2/4p3/2B1P3/5N2/PPPP1PPP/RNBQK2R b KQkq - 4 4"
	rec := postJSON(t, h, "/api/analysis/move", `{"fen":"`+custom+`"}`)
	var active AnalysisMoveResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &active); err != nil {
		t.Fatal(err)
	}
	if active.Turn != "b" || active.Status != "playing" || active.Result != "*" {
		t.Fatalf("custom position was misreported: %+v", active)
	}

	rec = postJSON(t, h, "/api/analysis/move", `{"moves":["f3","e5","g4","Qh4#"]}`)
	var mate AnalysisMoveResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &mate); err != nil {
		t.Fatal(err)
	}
	if mate.Status != "black_won" || mate.Result != "0-1" || mate.ResultReason != "checkmate" || !mate.InCheck || len(mate.LegalMoves) != 0 {
		t.Fatalf("terminal position was misreported: %+v", mate)
	}
}

func TestAnalysisMoveHonoursExplicitVariantForPlainFEN(t *testing.T) {
	h := APIHandler(NewManagerWithConfig("internal", ""))
	rec := postJSON(t, h, "/api/analysis/move", `{"variant":"koth"}`)
	var resp AnalysisMoveResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Variant != "koth" || resp.Turn != "w" || resp.Status != "playing" {
		t.Fatalf("explicit variant lost: %+v", resp)
	}
}

func TestAnalysisMoveRejectsIllegalSequencePly(t *testing.T) {
	h := APIHandler(NewManagerWithConfig("internal", ""))
	rec := postJSON(t, h, "/api/analysis/move", `{"moves":["e4","e4"]}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400: %s", rec.Code, rec.Body.String())
	}
}
