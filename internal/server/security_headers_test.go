package server

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestForgedForwardedProtoIgnored(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	req.RemoteAddr = "198.51.100.9:1234"
	req.Header.Set("X-Forwarded-Proto", "https")
	SecurityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})).ServeHTTP(rec, req)
	if got := rec.Header().Get("Strict-Transport-Security"); got != "" {
		t.Fatalf("forged proxy header produced HSTS: %q", got)
	}
}

func securityRequest(t *testing.T, proto string, isTLS bool, path string) *httptest.ResponseRecorder {
	t.Helper()
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<html></html>"))
	})
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.RemoteAddr = "127.0.0.1:1234"
	if proto != "" {
		req.Header.Set("X-Forwarded-Proto", proto)
	}
	if isTLS {
		req.TLS = &tls.ConnectionState{}
	}
	rec := httptest.NewRecorder()
	SecurityHeaders(next).ServeHTTP(rec, req)
	return rec
}

func TestSecurityHeadersOnAllPages(t *testing.T) {
	pages := []string{"/", "/analysis", "/puzzles", "/tournaments", "/editor", "/archive", "/settings", "/endgame", "/sw.js"}
	for _, path := range pages {
		rec := securityRequest(t, "", false, path)
		csp := rec.Header().Get("Content-Security-Policy")
		for _, directive := range []string{
			"default-src 'self'", "script-src 'self'", "style-src 'self' 'unsafe-inline'",
			"img-src 'self' data: blob:", "connect-src 'self'", "media-src 'self' blob:",
			"worker-src 'self'", "object-src 'none'", "base-uri 'self'", "frame-ancestors 'none'",
		} {
			if !strings.Contains(csp, directive) {
				t.Errorf("%s: CSP missing %q: %s", path, directive, csp)
			}
		}
		if strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
			t.Errorf("%s: inline scripts allowed by CSP", path)
		}
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("%s: X-Content-Type-Options = %q", path, got)
		}
		if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
			t.Errorf("%s: X-Frame-Options = %q", path, got)
		}
		if got := rec.Header().Get("Referrer-Policy"); got != "strict-origin-when-cross-origin" {
			t.Errorf("%s: Referrer-Policy = %q", path, got)
		}
		permissions := rec.Header().Get("Permissions-Policy")
		for _, feature := range []string{"camera=(self)", "microphone=(self)", "geolocation=()", "payment=()"} {
			if !strings.Contains(permissions, feature) {
				t.Errorf("%s: Permissions-Policy missing %q: %s", path, feature, permissions)
			}
		}
		if strings.Contains(permissions, "camera=*") || strings.Contains(permissions, "microphone=*") {
			t.Errorf("%s: Permissions-Policy wildcard: %s", path, permissions)
		}
		if rec.Header().Get("Strict-Transport-Security") != "" {
			t.Errorf("%s: HSTS set for plain HTTP", path)
		}
	}
}

func TestHSTSOnlyOnSecureRequests(t *testing.T) {
	previous := trustedProxyNetworks
	trustedProxyNetworks = parseTrustedProxies("127.0.0.1/32")
	defer func() { trustedProxyNetworks = previous }()
	for _, tc := range []struct {
		name  string
		proto string
		tls   bool
		want  bool
	}{
		{"http", "http", false, false},
		{"forwarded-https", "https", false, true},
		{"tls", "", true, true},
		{"forwarded-http-over-tls", "http", true, true},
	} {
		rec := securityRequest(t, tc.proto, tc.tls, "/")
		got := rec.Header().Get("Strict-Transport-Security")
		if tc.want && !strings.Contains(got, "max-age=") {
			t.Errorf("%s: missing HSTS: %q", tc.name, got)
		}
		if !tc.want && got != "" {
			t.Errorf("%s: unexpected HSTS: %q", tc.name, got)
		}
	}
}

func TestServiceWorkerHeadersSurviveSecurityMiddleware(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("Service-Worker-Allowed", "/")
		_, _ = w.Write([]byte("self.addEventListener('fetch',()=>{});"))
	})
	rec := httptest.NewRecorder()
	SecurityHeaders(next).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sw.js", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "addEventListener") {
		t.Fatalf("service worker body changed: %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Service-Worker-Allowed") != "/" {
		t.Fatal("Service-Worker-Allowed header lost")
	}
	if !strings.Contains(rec.Header().Get("Content-Type"), "javascript") {
		t.Fatalf("content type changed: %s", rec.Header().Get("Content-Type"))
	}
}

func TestFrontendNeedsNoInlineOrRemoteScripts(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "web", "*.html"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no HTML files found: %v", err)
	}
	scriptTag := regexp.MustCompile(`<script[^>]*>`)
	for _, name := range files {
		body, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, tag := range scriptTag.FindAllString(string(body), -1) {
			if !strings.Contains(tag, "src=") {
				t.Errorf("%s has an inline <script> that a strict CSP would block: %s", name, tag)
			}
		}
		for _, src := range regexp.MustCompile(`<script[^>]*\bsrc=["\']([^"\']+)["\']`).FindAllStringSubmatch(string(body), -1) {
			if !strings.HasPrefix(src[1], "/") {
				t.Errorf("%s has a non-same-origin script %q", name, src[1])
			}
		}
	}
}

func TestAuditLogChainAndRedaction(t *testing.T) {
	log := NewAuditLog()
	fields := map[string]any{
		"sessionToken": "super-secret-token",
		"nested": map[string]any{
			"password": "hunter2",
			"note":     "Bearer abc123",
			"score":    7,
		},
	}
	first := log.Append("host", "settings.updated", fields)
	second := log.Append("attacker", "auth.denied", map[string]any{"reason": "bad credential"})
	if first.Seq != 1 || second.Seq != 2 || second.Prev != first.Hash {
		t.Fatalf("bad chain: %+v %+v", first, second)
	}
	if err := log.Verify(); err != nil {
		t.Fatalf("chain verification failed: %v", err)
	}
	data, err := json.Marshal(log.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	body := string(data)
	for _, secret := range []string{"super-secret-token", "hunter2", "abc123"} {
		if strings.Contains(body, secret) {
			t.Fatalf("audit log leaked %q", secret)
		}
	}
	if !strings.Contains(body, "[REDACTED]") {
		t.Fatal("audit log did not mark redacted fields")
	}
	if got := log.Snapshot()[0].Fields["nested"].(map[string]any)["score"]; fmt.Sprint(got) != "7" {
		t.Fatalf("non-secret field was altered: %v", got)
	}
	tampered := log.Snapshot()
	tampered[1].Event = "auth.allowed"
	if err := (&AuditLog{events: tampered}).Verify(); err == nil {
		t.Fatal("tampered audit event passed verification")
	}
}

func TestSecurityFindingsClosed(t *testing.T) {
	open := OpenCriticalOrHigh()
	if len(open) != 0 {
		t.Fatalf("open Critical/High findings: %+v", open)
	}
	all := VerifiedSecurityFindings()
	if len(all) < 12 {
		t.Fatalf("only %d findings verified", len(all))
	}
	for _, f := range all {
		if f.Status != "CLOSED" || f.ClosedBy == "" {
			t.Errorf("finding %s not closed: %+v", f.ID, f)
		}
	}
}
