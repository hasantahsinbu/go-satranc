package server

import (
	"net/http"
	"strings"
	"testing"
)

// TestAuditLogHasProductionCallers closes the V21-75 partial gap: security
// actions append to the tamper-evident chain, which stays verifiable.
func TestAuditLogHasProductionCallers(t *testing.T) {
	before := securityAuditLog.Len()
	srv, _, store := authServer(t, t.TempDir())
	defer srv.Close()
	defer store.Close()
	rec := authRequest(t, srv.Config.Handler, "/api/auth/register", `{"username":"audited","password":"password123"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("register status %d: %s", rec.Code, rec.Body.String())
	}
	if got := securityAuditLog.Len(); got <= before {
		t.Fatalf("auth action did not append an audit event: %d -> %d", before, got)
	}
	if strings.Contains(rec.Body.String(), "token") {
		t.Fatalf("auth body leaked a credential: %s", rec.Body.String())
	}
	if err := VerifyAuditChain(); err != nil {
		t.Fatalf("audit chain broken: %v", err)
	}
}
