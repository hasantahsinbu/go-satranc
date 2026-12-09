package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"go-satranc/internal/storage"
)

func TestPrivateVariantGameRequiresOwnerOrShareCapability(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := NewManagerWithConfig("internal", "")
	mgr.SetStore(store)
	owner, ownerSession, err := mgr.Accounts().Register("variant-owner", "Password123!", "owner@example.test")
	if err != nil {
		t.Fatal(err)
	}
	_, intruderSession, err := mgr.Accounts().Register("variant-intruder", "Password123!", "intruder@example.test")
	if err != nil {
		t.Fatal(err)
	}
	_ = owner
	h := APIHandler(mgr)
	spec := `{"schemaVersion":1,"name":"Gizli","board":{"width":6,"height":6},"pieces":[],"startFEN":"r3kr/pppppp/6/6/PPPPPP/R3KR w - - 0 1","winConditions":[{"type":"checkmate"}],"drawConditions":[],"castling":{"enabled":false},"promotion":{"enabled":true,"ranks":[6],"pieces":["Q","R","B","N"]},"drop":false}`
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, cookieRequest(http.MethodPost, "/api/variant/create", `{"public":false,"spec":`+spec+`}`, ownerSession.Token))
	if rec.Code != http.StatusOK {
		t.Fatalf("create private variant %d: %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID        string `json:"id"`
		ShareCode string `json:"shareCode"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.ID == "" || created.ShareCode == "" {
		t.Fatalf("create response %s (%v)", rec.Body.String(), err)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, cookieRequest(http.MethodPost, "/api/variant-game/new",
		`{"variantId":"`+created.ID+`","side":"white"}`, intruderSession.Token))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("intruder started private variant game: %d %s", rec.Code, rec.Body.String())
	}
	// A share code is the explicit capability for a private variant.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, cookieRequest(http.MethodPost, "/api/variant-game/new",
		`{"shareCode":"`+created.ShareCode+`","side":"white"}`, intruderSession.Token))
	if rec.Code != http.StatusOK {
		t.Fatalf("share code did not grant private variant play: %d %s", rec.Code, rec.Body.String())
	}
	var game struct {
		GameID string `json:"gameId"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &game); err != nil || game.GameID == "" {
		t.Fatalf("variant game response: %s (%v)", rec.Body.String(), err)
	}
	// Play one legal custom move so the report has a move stream.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, cookieRequest(http.MethodPost, "/api/variant-game/move",
		`{"gameId":"`+game.GameID+`","from":"a2","to":"a3","promo":""}`, intruderSession.Token))
	if rec.Code != http.StatusOK {
		t.Fatalf("variant move %d: %s", rec.Code, rec.Body.String())
	}
	// The custom-board report must not route through the 8x8 coach extractor.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, cookieRequest(http.MethodPost, "/api/coach/report",
		`{"variantGameId":"`+game.GameID+`"}`, intruderSession.Token))
	if rec.Code != http.StatusOK {
		t.Fatalf("custom report status %d: %s", rec.Code, rec.Body.String())
	}
	var report struct {
		Version string   `json:"version"`
		Summary []string `json:"summary"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &report); err != nil || report.Version != "custom-1" || len(report.Summary) == 0 {
		t.Fatalf("custom report = %s (%v)", rec.Body.String(), err)
	}
	// A different owner cannot read the custom report.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, cookieRequest(http.MethodPost, "/api/coach/report",
		`{"variantGameId":"`+game.GameID+`"}`, ownerSession.Token))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("foreign custom report status %d", rec.Code)
	}
}
