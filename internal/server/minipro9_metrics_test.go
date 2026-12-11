package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// MINIPRO-9: /api/metrics carries runtime gauges (goroutines, heap, GC
// cycles, open FDs) so load tests can watch the server process itself and
// verify goroutine counts return to baseline after load stops.
func TestMinipro9MetricsRuntimeGauges(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	snap := mgr.Metrics().Snapshot()
	if snap.Goroutines <= 0 {
		t.Fatalf("goroutines = %d, want > 0", snap.Goroutines)
	}
	if snap.HeapAllocMB < 0 {
		t.Fatalf("heapAllocMB = %d, want >= 0", snap.HeapAllocMB)
	}
	// The endpoint shape round-trips the new fields.
	rec := httptest.NewRecorder()
	APIHandler(mgr).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics status %d", rec.Code)
	}
	var m MetricsSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if m.Goroutines <= 0 {
		t.Fatalf("endpoint goroutines = %d, want > 0", m.Goroutines)
	}
}
