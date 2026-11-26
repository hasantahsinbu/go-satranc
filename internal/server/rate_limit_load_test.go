package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func burstRequest(h http.Handler, ip, credential, path string) (int, string) {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
	req.RemoteAddr = ip + ":5000"
	if credential != "" {
		req.Header.Set("X-Client-Id", credential)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func TestRateLimitBurstPerIPEnforcesStrictBudget(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	const bursts = 200
	var accepted, rejected, malformed int64
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < bursts; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			code, body := burstRequest(h, "198.51.100.7", "", "/api/new")
			switch code {
			case http.StatusOK:
				atomic.AddInt64(&accepted, 1)
			case http.StatusTooManyRequests:
				atomic.AddInt64(&rejected, 1)
				var apiErr APIError
				if err := json.Unmarshal([]byte(body), &apiErr); err != nil || apiErr.Error != "rate limit exceeded" {
					atomic.AddInt64(&malformed, 1)
				}
			default:
				t.Errorf("unexpected status %d: %s", code, body)
			}
		}()
	}
	close(start)
	wg.Wait()
	if accepted != apiStrictIPLimit {
		t.Fatalf("accepted %d requests, want %d", accepted, apiStrictIPLimit)
	}
	if rejected != bursts-apiStrictIPLimit {
		t.Fatalf("rejected %d requests, want %d", rejected, bursts-apiStrictIPLimit)
	}
	if malformed != 0 {
		t.Fatalf("%d malformed 429 JSON bodies", malformed)
	}
}

func TestRateLimitBurstIsolatesDistinctIPsAndCredentials(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	var limited int64
	var wg sync.WaitGroup
	for ip := 0; ip < 20; ip++ {
		for req := 0; req < apiStrictIPLimit; req++ {
			wg.Add(1)
			go func(ip int) {
				defer wg.Done()
				address := fmt.Sprintf("203.0.113.%d", ip+1)
				code, _ := burstRequest(h, address, "", "/api/new")
				if code == http.StatusTooManyRequests {
					atomic.AddInt64(&limited, 1)
				}
			}(ip)
		}
	}
	wg.Wait()
	if limited != 0 {
		t.Fatalf("%d requests wrongly limited across 20 independent IPs", limited)
	}
	// A single credential is capped even when spread across many IPs.
	var credLimited int64
	for req := 0; req < apiStrictCredLimit+10; req++ {
		wg.Add(1)
		go func(req int) {
			defer wg.Done()
			address := fmt.Sprintf("192.0.2.%d", 100+req%10)
			code, _ := burstRequest(h, address, "shared-client", "/api/new")
			if code == http.StatusTooManyRequests {
				atomic.AddInt64(&credLimited, 1)
			}
		}(req)
	}
	wg.Wait()
	if credLimited != 10 {
		t.Fatalf("shared credential cap: limited=%d, want 10", credLimited)
	}
}

func TestRateLimitStrictAndNormalBudgetsDiffer(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	strictOK, strictLimited := 0, 0
	for i := 0; i < apiStrictIPLimit+5; i++ {
		code, _ := burstRequest(h, "10.0.0.1", "", "/api/new")
		if code == http.StatusTooManyRequests {
			strictLimited++
		} else {
			strictOK++
		}
	}
	if strictOK != apiStrictIPLimit || strictLimited != 5 {
		t.Fatalf("strict budget: ok=%d limited=%d", strictOK, strictLimited)
	}
	normalOK, normalLimited := 0, 0
	for i := 0; i < apiStrictIPLimit+5; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
		req.RemoteAddr = "10.0.0.2:5000"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			normalLimited++
		} else {
			normalOK++
		}
	}
	if normalLimited != 0 || normalOK != apiStrictIPLimit+5 {
		t.Fatalf("normal budget wrongly strict: ok=%d limited=%d", normalOK, normalLimited)
	}
}

func BenchmarkRateLimiterConcurrent(b *testing.B) {
	limiter := newAPIRateLimiter()
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			limiter.allow("198.51.100.9", "bench-client", true)
		}
	})
}
