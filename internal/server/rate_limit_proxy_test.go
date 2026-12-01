package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestExtractClientIP(t *testing.T) {
	makeReq := func(remote string, headers map[string]string) *http.Request {
		req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
		req.RemoteAddr = remote
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		return req
	}
	cases := []struct {
		name    string
		trust   string
		remote  string
		headers map[string]string
		want    string
	}{
		{"cloudflare", "", "10.0.0.1:1234", map[string]string{"CF-Connecting-IP": "198.51.100.7"}, "198.51.100.7"},
		{"xff leftmost public", "", "10.0.0.1:1234", map[string]string{"X-Forwarded-For": "10.1.2.3, 203.0.113.9, 198.51.100.2"}, "203.0.113.9"},
		{"xff malformed skipped", "", "10.0.0.1:1234", map[string]string{"X-Forwarded-For": "not-an-ip, 198.51.100.4"}, "198.51.100.4"},
		{"real ip", "", "10.0.0.1:1234", map[string]string{"X-Real-IP": "192.0.2.44"}, "192.0.2.44"},
		{"cf wins", "", "10.0.0.1:1234", map[string]string{"CF-Connecting-IP": "192.0.2.1", "X-Forwarded-For": "198.51.100.1"}, "192.0.2.1"},
		{"trust disabled", "false", "192.0.2.10:1234", map[string]string{"CF-Connecting-IP": "198.51.100.7"}, "192.0.2.10"},
		{"public peer cannot spoof xff by default", "", "192.0.2.10:1234", map[string]string{"X-Forwarded-For": "198.51.100.7"}, "192.0.2.10"},
		{"fallback", "", "192.0.2.10:1234", nil, "192.0.2.10"},
		{"malformed remote", "", "not-a-addr", nil, "not-a-addr"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.trust != "" {
				t.Setenv("TRUST_PROXY", tc.trust)
			} else {
				t.Setenv("TRUST_PROXY", "")
			}
			if got := extractClientIP(makeReq(tc.remote, tc.headers)); got != tc.want {
				t.Fatalf("extractClientIP = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRateLimiterDistinctProxyClients(t *testing.T) {
	t.Setenv("TRUST_PROXY", "true")
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	request := func(clientIP string) int {
		req := httptest.NewRequest(http.MethodPost, "/api/new", strings.NewReader(`{}`))
		req.RemoteAddr = "10.0.0.1:1234" // one proxy for every client
		req.Header.Set("CF-Connecting-IP", clientIP)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	for i := 0; i < apiStrictIPLimit; i++ {
		if code := request("198.51.100.10"); code != http.StatusOK {
			t.Fatalf("client A request %d = %d, want 200", i, code)
		}
	}
	if code := request("198.51.100.10"); code != http.StatusTooManyRequests {
		t.Fatalf("client A over budget = %d, want 429", code)
	}
	if code := request("198.51.100.11"); code != http.StatusOK {
		t.Fatalf("client B behind same proxy = %d, want independent bucket", code)
	}
}

func TestRateLimiterJanitorStopsWithContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	l := newAPIRateLimiter(ctx)
	if l.janitorDone == nil {
		t.Fatal("janitor not started")
	}
	// Age a bucket artificially and let the janitor logic remove it.
	l.mu.Lock()
	l.buckets["stale"] = &rateWindow{start: time.Now().Add(-2 * apiRateWindow), lastSeen: time.Now()}
	l.mu.Unlock()
	if removed := l.sweepExpired(time.Now()); removed != 1 {
		t.Fatalf("sweep removed %d buckets, want 1", removed)
	}
	cancel()
	select {
	case <-l.janitorDone:
	case <-time.After(time.Second):
		t.Fatal("janitor goroutine leaked after context cancellation")
	}
}
