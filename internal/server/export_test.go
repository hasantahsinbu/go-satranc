package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

func TestExportRequiresAuthenticationAndRedacts(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr.SetStore(store)
	mgr.SetSessionManager(NewSessionManager(store))
	session, err := mgr.Sessions().Issue("alice", "")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	pgn := `[Event "Export"]
[Result "1-0"]

1. e4 e5 2. Nf3 Nc6 3. Bb5 a6 *`
	if err := store.PutGame(storage.GameRecord{ID: "g1", Variant: "standard", WhiteID: "alice",
		Result: "1-0", PGN: pgn, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutGame(storage.GameRecord{ID: "g2", Variant: "standard", WhiteID: "bob",
		Result: "1-0", PGN: "1. d4 d5 *", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutRepertoire(storage.RepertoireRecord{ID: "r1", OwnerID: "alice", Color: "white",
		Name: "Sicilian", PGN: "1. e4 c5 2. Nf3 d6 *", Version: 1, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutRepertoire(storage.RepertoireRecord{ID: "r2", OwnerID: "bob", Color: "black",
		Name: "Secret", PGN: "1. e4 e6 *", Version: 1, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutAnalysis(storage.AnalysisRecord{ID: "a1", UserID: "alice", Variant: "standard",
		Tree: `{"root":{}}`, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}

	unauth := httptest.NewRecorder()
	h := APIHandler(mgr)
	h.ServeHTTP(unauth, httptest.NewRequest(http.MethodGet, "/api/export?format=json", nil))
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated export = %d, want 401", unauth.Code)
	}

	authed := httptest.NewRecorder()
	h.ServeHTTP(authed, httptest.NewRequest(http.MethodGet, "/api/export?format=json&token="+session.Token, nil))
	if authed.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", authed.Code, authed.Body.String())
	}
	body := authed.Body.String()
	var out ExportResponse
	if err := json.Unmarshal(authed.Body.Bytes(), &out); err != nil || !out.OK {
		t.Fatalf("decode: %v %s", err, body)
	}
	if len(out.Games) != 1 || out.Games[0].ID != "g1" ||
		len(out.Repertoires) != 1 || out.Repertoires[0].ID != "r1" ||
		len(out.Analyses) != 1 || out.Analyses[0].ID != "a1" {
		t.Fatalf("export mixed owners: %+v", out)
	}
	if strings.Contains(body, session.Token) {
		t.Fatal("export leaked the session token")
	}
	for _, field := range []string{"seatToken", "hostKey", "passwordHash", "emailHash", "playerToken", "sessionToken"} {
		if strings.Contains(body, `"`+field+`":`) {
			t.Fatalf("export serialized private field %q", field)
		}
	}
	if len(out.Redacted) != len(exportRedactedFields) {
		t.Fatalf("redaction list changed: %+v", out.Redacted)
	}
}

func TestExportPGNRoundTrip(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr.SetStore(store)
	mgr.SetSessionManager(NewSessionManager(store))
	session, err := mgr.Sessions().Issue("alice", "")
	if err != nil {
		t.Fatal(err)
	}
	gamePGN := "1. e4 e5 2. Nf3 Nc6 *"
	if err := store.PutGame(storage.GameRecord{ID: "g1", Variant: "standard", WhiteID: "alice",
		Result: "*", PGN: gamePGN}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutRepertoire(storage.RepertoireRecord{ID: "r1", OwnerID: "alice", Color: "white",
		Name: "Italian", PGN: "1. e4 e5 2. Bc4 Nc6 *", Version: 1}); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h := APIHandler(mgr)
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/export?format=pgn&token="+session.Token, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var out ExportResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || !out.OK {
		t.Fatalf("decode: %v %s", err, rec.Body.String())
	}
	if !strings.Contains(out.PGN, gamePGN) || !strings.Contains(out.PGN, "1. e4 e5 2. Bc4 Nc6 *") {
		t.Fatalf("PGN export missing data:\n%s", out.PGN)
	}
	if _, err := chess.ParsePGN(gamePGN); err != nil {
		t.Fatalf("exported game line does not round trip: %v", err)
	}
}
