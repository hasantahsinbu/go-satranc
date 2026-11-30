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

// FuzzPuzzleMovePayload asserts decoder safety for the puzzle endpoints
// (V21-39: server payload invariant target).
func FuzzPuzzleMovePayload(f *testing.F) {
	for _, seed := range []string{`{}`, `{"id":"nope","fen":"bad"}`, `{"id":"nope","from":"e2","to":"e4"}`} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, body string) {
		var req PuzzleMoveRequest
		r := httptest.NewRequest("POST", "/api/puzzle/move", strings.NewReader(body))
		if err := decode(r, &req); err != nil {
			return
		}
		if len(req.ID) > 4096 || len(req.FEN) > 4096 {
			t.Fatal("decoder accepted an oversized puzzle payload")
		}
	})
}
