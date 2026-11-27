package server

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAnalyzePreservesDecisiveResult(t *testing.T) {
	cases := []struct {
		name       string
		pgn        string
		moves      []string
		wantResult string
	}{
		{
			name:       "white_wins_by_tag",
			pgn:        "[Event \"Archive\"]\n[Result \"1-0\"]\n\n1. e4 e5 2. Qh5 Nc6 3. Bc4 Nf6 4. Qxf7#",
			wantResult: "1-0",
		},
		{
			name:       "black_wins_by_tag",
			pgn:        "[Event \"Archive\"]\n[Result \"0-1\"]\n\n1. f3 e5 2. g4 Qh4#",
			wantResult: "0-1",
		},
		{
			name:       "white_mate_without_tag",
			moves:      []string{"e2e4", "e7e5", "d1h5", "b8c6", "f1c4", "g8f6", "h5f7"},
			wantResult: "1-0",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/api/analyze", strings.NewReader("{}"))
			resp, status := analyzeGame(r, AnalyzeRequest{PGN: tc.pgn, Moves: tc.moves, Variant: "standard", BudgetMS: 20})
			if status != 200 || !resp.OK {
				t.Fatalf("analyze failed: status=%d resp=%+v", status, resp)
			}
			if resp.Result != tc.wantResult {
				t.Fatalf("result = %q, want %q", resp.Result, tc.wantResult)
			}
		})
	}
}
