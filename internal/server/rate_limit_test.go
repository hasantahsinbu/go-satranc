package server

import (
	"net/http"
	"strconv"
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

func rateGetRequest(h http.Handler, ip, credential, path string) int {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.RemoteAddr = ip + ":1234"
	if credential != "" {
		req.Header.Set("X-Client-Id", credential)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestAPIRateLimiterBucketCountIsBounded(t *testing.T) {
	l := newAPIRateLimiter()
	for i := 0; i < 10000; i++ {
		l.allow("192.0.2.99", "client:"+strconv.Itoa(i), false)
	}
	if len(l.buckets) > maxRateBuckets {
		t.Fatalf("bucket count = %d, want <= %d", len(l.buckets), maxRateBuckets)
	}
	l.mu.Lock()
	longKey := ""
	for key := range l.buckets {
		if len(key) > len(longKey) {
			longKey = key
		}
	}
	l.mu.Unlock()
	if len(longKey) > maxRateKeyLen {
		t.Fatalf("key length = %d, want <= %d", len(longKey), maxRateKeyLen)
	}
}

func TestAPIRateLimiterTiersHaveIndependentBuckets(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	for i := 0; i < apiStrictIPLimit+5; i++ {
		if code := rateGetRequest(h, "192.0.2.30", "", "/api/config"); code != http.StatusOK {
			t.Fatalf("normal request %d unexpectedly limited: %d", i, code)
		}
	}
	if code := rateRequest(h, "192.0.2.30", "", "/api/new"); code != http.StatusOK {
		t.Fatalf("strict request after normal traffic = %d, want 200", code)
	}

	mgr = NewManagerWithConfig("internal", "")
	h = APIHandler(mgr)
	for i := 0; i < apiStrictIPLimit; i++ {
		if code := rateRequest(h, "192.0.2.31", "", "/api/new"); code != http.StatusOK {
			t.Fatalf("strict request %d unexpectedly limited: %d", i, code)
		}
	}
	if code := rateGetRequest(h, "192.0.2.31", "", "/api/config"); code != http.StatusOK {
		t.Fatalf("normal request after strict traffic = %d, want 200", code)
	}

	mgr = NewManagerWithConfig("internal", "")
	h = APIHandler(mgr)
	for i := 0; i < apiStrictCredLimit+5; i++ {
		if code := rateGetRequest(h, "192.0.2.32", "shared", "/api/config"); code != http.StatusOK {
			t.Fatalf("normal credential request %d unexpectedly limited: %d", i, code)
		}
	}
	if code := rateRequest(h, "192.0.2.32", "shared", "/api/new"); code != http.StatusOK {
		t.Fatalf("strict request after normal credential traffic = %d, want 200", code)
	}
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
