package server

import (
	"encoding/json"
	"testing"
)

func TestAnalyzePositionEndpointMultiPV(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	for _, n := range []int{1, 2, 3} {
		body := `{"fen":"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1","variant":"standard","multiPv":` + itoa(n) + `,"budgetMs":120}`
		rec := postJSON(t, h, "/api/analyze/position", body)
		var resp AnalyzePositionResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if !resp.OK || len(resp.Lines) != n {
			t.Fatalf("multiPv=%d -> %d lines: %s", n, len(resp.Lines), rec.Body.String())
		}
		seen := map[string]bool{}
		for _, line := range resp.Lines {
			if line.Move == "" || line.SAN == "" {
				t.Fatalf("empty candidate: %+v", line)
			}
			if seen[line.Move] {
				t.Fatalf("duplicate candidate %s", line.Move)
			}
			seen[line.Move] = true
		}
	}
}

func TestAnalysisMoveEndpoint(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	rec := postJSON(t, h, "/api/analysis/move", `{"fen":"","from":"","to":""}`)
	var start AnalysisMoveResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &start); err != nil {
		t.Fatal(err)
	}
	if !start.OK || start.FEN == "" || len(start.LegalMoves) != 20 {
		t.Fatalf("bad start state: %+v", start)
	}
	rec = postJSON(t, h, "/api/analysis/move", `{"fen":"`+start.FEN+`","from":"e2","to":"e4"}`)
	var moved AnalysisMoveResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &moved); err != nil {
		t.Fatal(err)
	}
	if !moved.OK || moved.SAN != "e4" || len(moved.LegalMoves) == 0 {
		t.Fatalf("bad move response: %+v", moved)
	}
}

func TestAnalysisMoveEndpointSAN(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	rec := postJSON(t, h, "/api/analysis/move", `{"fen":"","from":"","to":""}`)
	var start AnalysisMoveResponse
	json.Unmarshal(rec.Body.Bytes(), &start)
	rec = postJSON(t, h, "/api/analysis/move", `{"fen":"`+start.FEN+`","san":"Nf3"}`)
	var moved AnalysisMoveResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &moved); err != nil {
		t.Fatal(err)
	}
	if !moved.OK || moved.SAN != "Nf3" || moved.UCI != "g1f3" {
		t.Fatalf("SAN move failed: %+v", moved)
	}
}

func TestAnalyzePositionEndpointInvalidFEN(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	rec := postJSON(t, h, "/api/analyze/position", `{"fen":"not a fen","variant":"standard","multiPv":3}`)
	if rec.Code != 400 {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
