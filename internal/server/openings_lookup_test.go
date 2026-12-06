package server

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"go-satranc/internal/chess"
)

func lookupOpeningRequest(t *testing.T, fen string) (int, OpeningsLookupResponse, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/openings/lookup?fen="+url.QueryEscape(fen), nil)
	APIHandler(newTestManager()).ServeHTTP(rec, req)
	var response OpeningsLookupResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("invalid lookup response: %s", rec.Body.String())
	}
	return rec.Code, response, rec.Body.String()
}

func TestOpeningsLookupDeterministicCountsAndRates(t *testing.T) {
	start := chess.NewGame()
	status, first, body := lookupOpeningRequest(t, start.FEN())
	if status != http.StatusOK || !first.OK || first.SourceKey == "" || len(first.Continuations) == 0 {
		t.Fatalf("lookup failed: %d %+v", status, first)
	}
	_, second, _ := lookupOpeningRequest(t, start.FEN())
	if !reflect.DeepEqual(first, second) {
		t.Fatal("identical lookup returned different data")
	}
	if strings.Contains(body, "gameId") || strings.Contains(body, "ownerId") || strings.Contains(body, "userId") {
		t.Fatal("public opening reference leaked record identifiers")
	}
	for _, continuation := range first.Continuations {
		if continuation.Games <= 0 || continuation.White+continuation.Draw+continuation.Black != continuation.Games {
			t.Fatalf("inconsistent counts: %+v", continuation)
		}
		sum := continuation.Rates.White + continuation.Rates.Draw + continuation.Rates.Black
		if math.Abs(sum-100) > .02 {
			t.Fatalf("rates do not sum to 100: %+v", continuation.Rates)
		}
	}
	unknown := "4k3/8/8/8/8/8/8/4K3 w - - 0 1"
	status, out, _ := lookupOpeningRequest(t, unknown)
	if status != http.StatusOK || out.Found || out.Games != 0 || out.Rates != (OpeningRates{}) || len(out.Continuations) != 0 {
		t.Fatalf("unknown position was fabricated: %d %+v", status, out)
	}
}

func TestOpeningsLookupValidationAndVariantStatus(t *testing.T) {
	if status, response, _ := lookupOpeningRequest(t, "not a fen"); status != http.StatusBadRequest || response.Status != "invalid_position" {
		t.Fatalf("malformed input = %d %+v", status, response)
	}
	if status, _, _ := lookupOpeningRequest(t, strings.Repeat("x", 300)); status != http.StatusBadRequest {
		t.Fatalf("oversized input status = %d", status)
	}
	pos := chess.Chess960StartPosition(518)
	if status, response, _ := lookupOpeningRequest(t, pos.FEN()); status != http.StatusUnprocessableEntity || response.Status != "unsupported_variant" {
		t.Fatalf("variant input = %d %+v", status, response)
	}
}
