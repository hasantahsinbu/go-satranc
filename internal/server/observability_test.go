package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func observabilityRequest(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	return rec
}

func TestStructuredLogRedactsSecrets(t *testing.T) {
	secrets := []string{"hunter2plaintext", "sess-abcdef012345", "seat-999888777", "ably.key.secret", "Bearer qwertytoken"}
	fields := map[string]any{
		"event":         "auth.login",
		"username":      "alice",
		"password":      secrets[0],
		"token":         secrets[1],
		"seatToken":     secrets[2],
		"apiKey":        secrets[3],
		"Authorization": secrets[4],
		"nested": map[string]any{
			"session_token": secrets[1],
			"safe":          "public-value",
		},
	}
	line := StructuredLogLine("info", fields)
	for _, secret := range secrets {
		if strings.Contains(line, secret) {
			t.Fatalf("secret leaked into log line: %s", line)
		}
	}
	if !strings.Contains(line, "[REDACTED]") || !strings.Contains(line, "alice") || !strings.Contains(line, "public-value") {
		t.Fatalf("redaction lost safe fields: %s", line)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(line), &parsed); err != nil {
		t.Fatalf("log line is not JSON: %s: %v", line, err)
	}
	if parsed["level"] != "info" || parsed["event"] != "auth.login" {
		t.Fatalf("missing structured fields: %+v", parsed)
	}
}

func TestMetricsMiddlewareCountsRequests(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := mgr.Metrics().Middleware(APIHandler(mgr))
	if code := observabilityRequest(t, h, http.MethodGet, "/api/config", "").Code; code != 200 {
		t.Fatalf("config status %d", code)
	}
	if code := observabilityRequest(t, h, http.MethodPost, "/api/analyze", `not-json`).Code; code != 400 {
		t.Fatalf("bad request status %d", code)
	}
	m := mgr.Metrics().Snapshot()
	if m.RequestsTotal < 2 || m.Requests2xx < 1 || m.Requests4xx < 1 {
		t.Fatalf("counters not updated: %+v", m)
	}
	if m.UptimeSeconds < 0 {
		t.Fatalf("bad uptime: %+v", m)
	}
}

func TestHealthAndMetricsEndpoints(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	health := observabilityRequest(t, HealthzHandler(mgr), http.MethodGet, "/healthz", "")
	if health.Code != 200 || !strings.Contains(health.Body.String(), `"status":"ok"`) {
		t.Fatalf("healthz: %d %s", health.Code, health.Body.String())
	}
	h := mgr.Metrics().Middleware(APIHandler(mgr))
	observabilityRequest(t, h, http.MethodGet, "/api/config", "")
	rec := observabilityRequest(t, h, http.MethodGet, "/api/metrics", "")
	if rec.Code != 200 {
		t.Fatalf("metrics status %d: %s", rec.Code, rec.Body.String())
	}
	var m MetricsSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if !m.OK || m.RequestsTotal < 2 {
		t.Fatalf("bad metrics response: %+v", m)
	}
}
