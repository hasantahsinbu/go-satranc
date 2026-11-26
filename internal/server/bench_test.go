package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"go-satranc/internal/chess"
)

func BenchmarkGameStateJSON(b *testing.B) {
	mgr := NewManagerWithConfig("internal", "")
	g, id := mgr.Create(Settings{BaseSeconds: 180, IncrementSeconds: 2, TimeControl: "3+2", Difficulty: "easy", Side: "white"})
	g.mu.Lock()
	st := g.stateLocked()
	g.mu.Unlock()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		data, err := json.Marshal(GameResponse{OK: true, ID: id, State: &st})
		if err != nil || len(data) == 0 {
			b.Fatal("empty json")
		}
	}
}

func BenchmarkAPIHandlerConfig(b *testing.B) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/config", nil))
		if rec.Code != http.StatusOK {
			b.Fatalf("status %d", rec.Code)
		}
	}
}

func BenchmarkLegalMoveScan(b *testing.B) {
	p := chess.NewGame()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if len(chess.GenerateLegalMoves(&p)) != 20 {
			b.Fatal("unexpected legal move count")
		}
	}
}
