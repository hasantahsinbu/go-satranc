package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func rateRequest(h http.Handler, ip, credential, path string) int {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
	req.RemoteAddr = ip + ":1234"
	if credential != "" {
		req.Header.Set("X-Client-Id", credential)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestAPIRateLimiterStrictIPBudget(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	for i := 0; i < 30; i++ {
		if code := rateRequest(h, "192.0.2.10", "", "/api/new"); code == http.StatusTooManyRequests {
			t.Fatalf("request %d rate-limited too early: %d", i, code)
		}
	}
	req := httptest.NewRequest(http.MethodPost, "/api/new", strings.NewReader(`{}`))
	req.RemoteAddr = "192.0.2.10:1234"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429; %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "rate limit") {
		t.Fatalf("non-JSON error body: %s", rec.Body.String())
	}
}

func TestAPIRateLimiterPerCredential(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	for i := 0; i < 30; i++ {
		if code := rateRequest(h, "192.0.2.20", "alice", "/api/new"); code == http.StatusTooManyRequests {
			t.Fatalf("alice request %d rate-limited too early", i)
		}
	}
	if code := rateRequest(h, "192.0.2.21", "alice", "/api/new"); code != http.StatusTooManyRequests {
		t.Fatalf("alice from new IP status = %d, want 429", code)
	}
	if code := rateRequest(h, "192.0.2.21", "bob", "/api/new"); code == http.StatusTooManyRequests {
		t.Fatalf("bob unexpectedly rate-limited: %d", code)
	}
}
