package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestCanceledAnalysisRequestsReturnPromptly(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	fen := "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"
	tests := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/api/analyze", `{"pgn":"1. e4 e5 2. Nf3 Nc6","budgetMs":200}`},
		{http.MethodPost, "/api/analyze/position", `{"fen":"` + fen + `","variant":"standard","multiPv":3,"budgetMs":200}`},
		{http.MethodGet, "/api/eval?fen=" + url.QueryEscape(fen), ""},
	}
	for _, tc := range tests {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)).WithContext(ctx)
		rec := httptest.NewRecorder()
		start := time.Now()
		h.ServeHTTP(rec, req)
		if time.Since(start) > 500*time.Millisecond {
			t.Fatalf("%s: canceled request took %v", tc.path, time.Since(start))
		}
		if rec.Code != 499 {
			t.Fatalf("%s: status = %d, want 499; %s", tc.path, rec.Code, rec.Body.String())
		}
	}
}
