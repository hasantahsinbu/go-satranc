package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func getEndgameDrills(t *testing.T, h http.Handler, url string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
	return rec
}

func postEndgameVerify(t *testing.T, h http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/endgame/verify", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	return rec
}

func TestEndgameDrillsEndpointFiltersVariant(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	rec := getEndgameDrills(t, h, "/api/endgame/drills?variant=koth")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `"solution"`) {
		t.Fatalf("drill list leaked solutions: %s", rec.Body.String())
	}
	var resp EndgameDrillsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK || len(resp.Drills) == 0 {
		t.Fatalf("no drills: %+v", resp)
	}
	for _, d := range resp.Drills {
		if d.Variant != "koth" || d.FEN == "" || d.Goal != "reachCenter" {
			t.Fatalf("bad filtered drill: %+v", d)
		}
	}
	all := getEndgameDrills(t, h, "/api/endgame/drills")
	var allResp EndgameDrillsResponse
	if err := json.Unmarshal(all.Body.Bytes(), &allResp); err != nil {
		t.Fatal(err)
	}
	if len(allResp.Drills) < 5 {
		t.Fatalf("expected all variants, got %+v", allResp.Drills)
	}
}

func TestEndgameVerifyEndpointSolvesDrill(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	for _, tc := range []struct{ id, move string }{
		{"std-mate", "a1a8"}, {"std-promo", "a7a8q"},
		{"koth-center", "d3d4"}, {"atomic-explode", "d6b7"},
		{"three-check", "a1a8"},
	} {
		rec := postEndgameVerify(t, h, `{"id":"`+tc.id+`","moves":["`+tc.move+`"]}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d: %s", tc.id, rec.Code, rec.Body.String())
		}
		var resp EndgameVerifyResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if !resp.OK || !resp.Solved {
			t.Fatalf("%s not solved: %+v", tc.id, resp)
		}
	}
}

func TestEndgameVerifyEndpointRejectsWrongMoveAndUnknownID(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	rec := postEndgameVerify(t, h, `{"id":"std-mate","moves":["a1a2"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var resp EndgameVerifyResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Solved || resp.Solution == "" {
		t.Fatalf("wrong move accepted or no solution hint: %+v", resp)
	}
	rec = postEndgameVerify(t, h, `{"id":"missing","moves":[]}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown id status %d: %s", rec.Code, rec.Body.String())
	}
}
