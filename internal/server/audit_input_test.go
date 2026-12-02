package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAuditRequestCapRejectsOversizedTrailingWhitespace(t *testing.T) {
	h := APIHandler(newTestManager())
	body := append([]byte(`{"timeControl":"unlimited"}`), []byte(strings.Repeat(" ", MaxRequestBodySize))...)
	rec := postJSON(t, h, "/api/new", string(body))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("oversized trailing whitespace accepted: %d %s", rec.Code, rec.Body.String())
	}
}

func TestAuditSpectatorTokenRejectsTrailingAndOversizedInput(t *testing.T) {
	for _, body := range []string{
		`{"sessionToken":"valid"} {"sessionToken":"second"}`,
		`{"sessionToken":"valid"}` + strings.Repeat(" ", MaxRequestBodySize),
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/rooms/r/spectate", bytes.NewBufferString(body))
		if token := spectatorToken(req); token != "" {
			t.Fatalf("invalid body produced token %q", token)
		}
	}
	req := httptest.NewRequest(http.MethodPost, "/api/rooms/r/spectate", strings.NewReader(`{"sessionToken":"valid"}`))
	if token := spectatorToken(req); token != "valid" {
		t.Fatalf("valid token rejected: %q", token)
	}
}
