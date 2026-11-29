package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go-satranc/internal/storage"
)

func postRepertoire(t *testing.T, h http.Handler, path, body string) (int, RepertoireResponse) {
	t.Helper()
	rec := postJSON(t, h, path, body)
	var resp RepertoireResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode %s: %v (%s)", path, err, rec.Body.String())
	}
	return rec.Code, resp
}

func TestRepertoireCreateListAndPersistence(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := NewManagerWithConfig("internal", "")
	mgr.SetStore(store)
	h := APIHandler(mgr)

	status, white := postRepertoire(t, h, "/api/repertoire",
		`{"color":"white","name":"Sicilian","pgn":"1. e4 c5 2. Nf3 d6 *"}`)
	if status != http.StatusOK || !white.OK || white.Repertoire == nil || white.Repertoire.ID == "" {
		t.Fatalf("create white: %d %+v", status, white)
	}
	status, black := postRepertoire(t, h, "/api/repertoire",
		`{"color":"black","name":"French","pgn":"1. e4 e6 2. d4 d5 *"}`)
	if status != http.StatusOK || !black.OK || black.Repertoire.Color != "black" {
		t.Fatalf("create black: %d %+v", status, black)
	}
	if white.Repertoire.ID == black.Repertoire.ID {
		t.Fatal("white and black repertoires share an id")
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/repertoire", nil))
	var list RepertoireResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || !list.OK || len(list.Repertoires) != 2 {
		t.Fatalf("list: %v %s", err, rec.Body.String())
	}

	// A fresh process with the same durable store sees both repertoires.
	reopened, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	restored := NewManagerWithConfig("internal", "")
	restored.SetStore(reopened)
	rh := APIHandler(restored)
	rec2 := httptest.NewRecorder()
	rh.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/api/repertoire", nil))
	var restoredList RepertoireResponse
	if err := json.Unmarshal(rec2.Body.Bytes(), &restoredList); err != nil || len(restoredList.Repertoires) != 2 {
		t.Fatalf("repertoires lost after restart: %v %s", err, rec2.Body.String())
	}
}

func TestRepertoireImportExportPreservesBranches(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr.SetStore(store)
	h := APIHandler(mgr)

	pgn := `[Event "Repertoire"]
[White "Me"]

1. e4 e5 2. Nf3 (2. Bc4 Nf6) Nc6 3. Bb5 a6 *`
	body, _ := json.Marshal(map[string]any{"color": "white", "name": "Ruy Lopez", "pgn": pgn})
	status, imported := postRepertoire(t, h, "/api/repertoire/import", string(body))
	if status != http.StatusOK || !imported.OK || imported.Repertoire == nil {
		t.Fatalf("import: %d %+v", status, imported)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/repertoire/export?id="+imported.Repertoire.ID, nil))
	var exported RepertoireResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &exported); err != nil || !exported.OK {
		t.Fatalf("export: %v %s", err, rec.Body.String())
	}
	if exported.PGN != pgn {
		t.Fatalf("PGN branch round trip changed text:\n%s\n---\n%s", pgn, exported.PGN)
	}
	if !strings.Contains(exported.PGN, "(2. Bc4 Nf6)") {
		t.Fatal("variation was dropped")
	}
}

func TestRepertoireVersionConflictAndDelete(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr.SetStore(store)
	h := APIHandler(mgr)

	_, created := postRepertoire(t, h, "/api/repertoire", `{"color":"white","name":"First","pgn":"1. e4 *"}`)
	id := created.Repertoire.ID
	status, update := postRepertoire(t, h, "/api/repertoire",
		`{"id":"`+id+`","color":"white","name":"Second","pgn":"1. d4 *","version":1}`)
	if status != http.StatusOK || !update.OK || update.Version != 2 {
		t.Fatalf("update: %d %+v", status, update)
	}
	status, stale := postRepertoire(t, h, "/api/repertoire",
		`{"id":"`+id+`","color":"white","name":"Stale","pgn":"1. c4 *","version":1}`)
	if status != http.StatusConflict || stale.OK {
		t.Fatalf("stale update accepted: %d %+v", status, stale)
	}
	status, deleted := postRepertoire(t, h, "/api/repertoire/delete", `{"id":"`+id+`","version":2}`)
	if status != http.StatusOK || !deleted.OK {
		t.Fatalf("delete: %d %+v", status, deleted)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/repertoire/export?id="+id, nil))
	if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("deleted repertoire still exported: %d %s", rec.Code, rec.Body.String())
	}
}

func TestRepertoireRejectsInvalidColorAndPGN(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr.SetStore(store)
	h := APIHandler(mgr)
	if status, resp := postRepertoire(t, h, "/api/repertoire", `{"color":"red","pgn":""}`); status != http.StatusBadRequest || resp.OK {
		t.Fatalf("invalid colour accepted: %d %+v", status, resp)
	}
	if status, resp := postRepertoire(t, h, "/api/repertoire/import", `{"color":"white","pgn":"1. e4 illegalmove *"}`); status != http.StatusBadRequest || resp.OK {
		t.Fatalf("invalid PGN accepted: %d %+v", status, resp)
	}
}
