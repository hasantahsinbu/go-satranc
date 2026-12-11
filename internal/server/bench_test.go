package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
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
	// MINIPRO-9: the API rate limiter allows 600 requests/min per source IP,
	// so a benchmark hammering /api/config from httptest's single default
	// RemoteAddr (192.0.2.1) trips 429 after 600 iterations and fails. The
	// 200 assertion stays; each iteration rotates through precomputed
	// distinct source addresses, mirroring real distributed clients, so the
	// benchmark measures the handler instead of the limiter's window.
	addrs := make([]string, 2048)
	for i := range addrs {
		addrs[i] = "198.51.100." + strconv.Itoa(i%250) + ":" + strconv.Itoa(1024+i/250)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
		req.RemoteAddr = addrs[i%len(addrs)]
		h.ServeHTTP(rec, req)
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
