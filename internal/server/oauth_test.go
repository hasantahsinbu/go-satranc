package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOAuthProvidersUnconfiguredByDefault(t *testing.T) {
	for _, key := range []string{
		"GO_SATRANC_GOOGLE_CLIENT_ID", "GO_SATRANC_GITHUB_CLIENT_ID",
		"GO_SATRANC_LICHESS_CLIENT_ID", "GO_SATRANC_CHESSCOM_CLIENT_ID",
	} {
		t.Setenv(key, "")
	}
	h := APIHandler(NewManager())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/auth/oauth/providers", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("providers status = %d: %s", rec.Code, rec.Body.String())
	}
	var resp oauthProvidersResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || !resp.OK {
		t.Fatalf("providers body: %v %s", err, rec.Body.String())
	}
	for _, key := range []string{"google", "github", "lichess", "chesscom"} {
		info, ok := resp.Providers[key]
		if !ok || info.Configured {
			t.Fatalf("provider %s = %+v, want present and unconfigured", key, info)
		}
	}

	start := httptest.NewRecorder()
	h.ServeHTTP(start, httptest.NewRequest(http.MethodGet, "/api/auth/oauth/google", nil))
	if start.Code != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured start status = %d, want 503: %s", start.Code, start.Body.String())
	}
	if !strings.Contains(start.Body.String(), "yapılandırılmadı") {
		t.Fatalf("unconfigured start body = %s, want Turkish notice", start.Body.String())
	}

	unknown := httptest.NewRecorder()
	h.ServeHTTP(unknown, httptest.NewRequest(http.MethodGet, "/api/auth/oauth/nope", nil))
	if unknown.Code != http.StatusNotFound {
		t.Fatalf("unknown provider status = %d, want 404", unknown.Code)
	}
}

func TestOAuthStartRedirectsWhenConfigured(t *testing.T) {
	t.Setenv("GO_SATRANC_GOOGLE_CLIENT_ID", "test-client-id")
	h := APIHandler(NewManager())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/auth/oauth/google", nil))
	if rec.Code != http.StatusFound {
		t.Fatalf("configured start status = %d, want 302: %s", rec.Code, rec.Body.String())
	}
	loc := rec.Header().Get("Location")
	if !strings.Contains(loc, "accounts.google.com") || !strings.Contains(loc, "client_id=test-client-id") {
		t.Fatalf("redirect = %s", loc)
	}
}
