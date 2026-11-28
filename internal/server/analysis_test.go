package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestAnalyzeBudgetIsBounded(t *testing.T) {
	h := APIHandler(NewManagerWithConfig("internal", ""))
	moves := make([]string, 0, 400)
	for i := 0; i < 100; i++ {
		moves = append(moves, "g1f3", "g8f6", "f3g1", "f6g8")
	}
	body, _ := json.Marshal(AnalyzeRequest{Moves: moves, Variant: "standard", BudgetMS: 500})
	start := time.Now()
	rec := postJSON(t, h, "/api/analyze", string(body))
	elapsed := time.Since(start)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var resp AnalyzeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK || len(resp.Plies) == 0 || len(resp.Plies) >= len(moves) {
		t.Fatalf("analysis not truncated: ok=%v plies=%d", resp.OK, len(resp.Plies))
	}
	if !resp.Truncated {
		t.Fatal("truncated flag missing")
	}
	if elapsed > 8*time.Second {
		t.Fatalf("analysis took %s, want bounded under 8s", elapsed)
	}
}

func TestAnalyzeShortRequestCompletesQuickly(t *testing.T) {
	h := APIHandler(NewManagerWithConfig("internal", ""))
	start := time.Now()
	rec := postJSON(t, h, "/api/analyze", `{"moves":["e2e4","e7e5","g1f3"],"variant":"standard","budgetMs":500}`)
	elapsed := time.Since(start)
	if rec.Code != http.StatusOK || elapsed > 4*time.Second {
		t.Fatalf("status %d elapsed %s: %s", rec.Code, elapsed, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("bad response: %s", rec.Body.String())
	}
}
