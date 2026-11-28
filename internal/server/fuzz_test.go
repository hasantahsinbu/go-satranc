package server

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func FuzzDecodeGamePayload(f *testing.F) {
	for _, seed := range []string{`{}`, `{"moves":["e2e4"]}`, `{"fen":"bad fen"}`, `not json`} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, body string) {
		var req AnalyzeRequest
		r := httptest.NewRequest("POST", "/api/analyze", strings.NewReader(body))
		_ = decode(r, &req)
	})
}
