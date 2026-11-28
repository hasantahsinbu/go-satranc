package server

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestAnalysisGraphEndpoint(t *testing.T) {
	h := APIHandler(NewManagerWithConfig("internal", ""))
	body := `{"moves":["e2e4","e7e5","g1f3","b8c6"],"variant":"standard","budgetMs":5}`
	rec := postJSON(t, h, "/api/analyze/graph", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var resp AnalyzeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK || len(resp.Plies) != 4 {
		t.Fatalf("bad graph response: %+v", resp)
	}
}
