package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"go-satranc/internal/ai"
)

func TestTacticsMotifLabels(t *testing.T) {
	want := map[string]string{
		"fork":            "Çatal",
		"pin":             "Açmaz",
		"skewer":          "Şiş",
		"discoveredCheck": "Ara şah",
		"smotheredMate":   "Boğmaca matı",
		"corridorMate":    "Koridor matı",
		"sacrificialMate": "Fedalı mat",
	}
	if len(TurkishMotifs) != len(want) {
		t.Fatalf("motif label count = %d, want %d", len(TurkishMotifs), len(want))
	}
	for key, label := range want {
		if TurkishMotifs[key] != label {
			t.Errorf("motif %q label = %q, want %q", key, TurkishMotifs[key], label)
		}
	}
}

func TestTacticsThemeFiltering(t *testing.T) {
	h := APIHandler(NewManagerWithConfig("internal", ""))
	motifRec := httptest.NewRecorder()
	h.ServeHTTP(motifRec, httptest.NewRequest(http.MethodGet, "/api/tactics/motifs", nil))
	if motifRec.Code != http.StatusOK {
		t.Fatalf("motifs status = %d", motifRec.Code)
	}
	var motifs TacticsResponse
	if err := json.Unmarshal(motifRec.Body.Bytes(), &motifs); err != nil || !motifs.OK || len(motifs.Motifs) != 7 {
		t.Fatalf("motifs: %v %s", err, motifRec.Body.String())
	}

	puzzleRec := httptest.NewRecorder()
	h.ServeHTTP(puzzleRec, httptest.NewRequest(http.MethodGet, "/api/tactics/puzzles?motif=fork", nil))
	if puzzleRec.Code != http.StatusOK {
		t.Fatalf("fork status = %d", puzzleRec.Code)
	}
	var filtered TacticsResponse
	if err := json.Unmarshal(puzzleRec.Body.Bytes(), &filtered); err != nil || !filtered.OK {
		t.Fatalf("fork puzzles: %v %s", err, puzzleRec.Body.String())
	}
	if len(filtered.Puzzles) != 1 || filtered.Puzzles[0].ID != "mf01" || filtered.Puzzles[0].Motif != ai.MotifFork {
		t.Fatalf("fork filter returned %+v", filtered.Puzzles)
	}

	bad := httptest.NewRecorder()
	h.ServeHTTP(bad, httptest.NewRequest(http.MethodGet, "/api/tactics/puzzles?motif=unknown", nil))
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("unknown motif status = %d, want 400", bad.Code)
	}

	// Every tagged puzzle must have a verified, unique first solution move;
	// an unverified tag would be a fabricated motif.
	tagged := 0
	for _, p := range ai.Puzzles {
		if p.Motif == "" {
			continue
		}
		tagged++
		if _, ok := TurkishMotifs[p.Motif]; !ok {
			t.Errorf("puzzle %s has unknown motif %q", p.ID, p.Motif)
		}
		if err := ai.VerifyPuzzleUnique(p); err != nil {
			t.Errorf("puzzle %s motif %q is not verified: %v", p.ID, p.Motif, err)
		}
	}
	if tagged == 0 {
		t.Fatal("no puzzles carry a verified motif tag")
	}
}
