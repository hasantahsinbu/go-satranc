package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"go-satranc/internal/storage"
)

const testPuzzleFEN = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"

func TestPuzzleCode(t *testing.T) {
	code, err := PuzzleCodeEncode(testPuzzleFEN, []string{"e2e4", "e7e5"})
	if err != nil {
		t.Fatal(err)
	}
	fen, solution, err := PuzzleCodeDecode(code)
	if err != nil {
		t.Fatal(err)
	}
	if fen != testPuzzleFEN || strings.Join(solution, ",") != "e2e4,e7e5" {
		t.Fatalf("round trip: %q %v", fen, solution)
	}
}

func TestPuzzleCodeTamper(t *testing.T) {
	code, err := PuzzleCodeEncode(testPuzzleFEN, []string{"e2e4"})
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(code, ".")
	flipped := parts[1]
	if flipped[len(flipped)-1] == 'A' {
		flipped = flipped[:len(flipped)-1] + "B"
	} else {
		flipped = flipped[:len(flipped)-1] + "A"
	}
	if _, _, err := PuzzleCodeDecode(strings.Join([]string{parts[0], flipped, parts[2]}, ".")); err == nil {
		t.Fatal("flipped byte accepted")
	}
	if _, _, err := PuzzleCodeDecode("2." + parts[1] + "." + parts[2]); err == nil {
		t.Fatal("wrong version accepted")
	}
	if _, _, err := PuzzleCodeDecode(strings.Repeat("x", 8192)); err == nil {
		t.Fatal("oversized payload accepted")
	}
	if _, _, err := PuzzleCodeDecode("1." + strings.Repeat("A", 4096) + "." + parts[2]); err == nil {
		t.Fatal("oversized decoded payload accepted")
	}
}

func TestEditorValidate(t *testing.T) {
	srv := newServerForTest(t, newTestManager())
	defer srv.Close()
	valid := postJSON(t, srv.Config.Handler, "/api/editor/validate-fen", `{"fen":"`+testPuzzleFEN+`"}`)
	var okResp ValidateFENResponse
	if err := json.Unmarshal(valid.Body.Bytes(), &okResp); err != nil || !okResp.OK {
		t.Fatalf("valid FEN rejected: %s (%v)", valid.Body.String(), err)
	}
	// Bogus en-passant and rookless castling are rejected before DOM insertion.
	for _, fen := range []string{
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq e3 0 1",
		"4k3/8/8/8/8/8/8/4K3 w KQ - 0 1",
	} {
		rec := postJSON(t, srv.Config.Handler, "/api/editor/validate-fen", `{"fen":"`+fen+`"}`)
		var resp ValidateFENResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp.OK {
			t.Fatalf("invalid FEN accepted: %s", fen)
		}
	}
}

func TestPuzzleCatalog(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)
	srv := newServerForTest(t, mgr)
	defer srv.Close()

	// Authenticate Alice via a server-issued session cookie.
	reg := authRequest(t, srv.Config.Handler, "/api/auth/register", `{"username":"alice","password":"password123"}`)
	if reg.Code != http.StatusOK {
		t.Fatalf("register %d", reg.Code)
	}
	token := authToken(t, reg)
	body := `{"fen":"` + testPuzzleFEN + `","solution":["e2e4"],"public":true,"sessionToken":"` + token + `"}`
	created := postJSON(t, srv.Config.Handler, "/api/custom-puzzle", body)
	var first customPuzzleResponse
	if err := json.Unmarshal(created.Body.Bytes(), &first); err != nil || !first.OK || first.Puzzle == nil {
		t.Fatalf("create failed: %s (%v)", created.Body.String(), err)
	}
	if first.Puzzle.OwnerID != first.Puzzle.OwnerID || first.Puzzle.Canonical == "" {
		t.Fatalf("bad record: %+v", first.Puzzle)
	}

	// Duplicate canonical puzzle rejected.
	dup := postJSON(t, srv.Config.Handler, "/api/custom-puzzle", body)
	if dup.Code != http.StatusConflict {
		t.Fatalf("duplicate accepted: %d %s", dup.Code, dup.Body.String())
	}

	// A foreign user cannot delete a public puzzle.
	reg2 := authRequest(t, srv.Config.Handler, "/api/auth/register", `{"username":"bobbb","password":"password123"}`)
	token2 := authToken(t, reg2)
	del := postJSON(t, srv.Config.Handler, "/api/custom-puzzle/delete", `{"id":"`+first.Puzzle.ID+`","sessionToken":"`+token2+`"}`)
	if del.Code != http.StatusForbidden {
		t.Fatalf("non-owner delete allowed: %d %s", del.Code, del.Body.String())
	}
	ownerDel := postJSON(t, srv.Config.Handler, "/api/custom-puzzle/delete", `{"id":"`+first.Puzzle.ID+`","sessionToken":"`+token+`"}`)
	if ownerDel.Code != http.StatusOK {
		t.Fatalf("owner delete failed: %d %s", ownerDel.Code, ownerDel.Body.String())
	}
}
