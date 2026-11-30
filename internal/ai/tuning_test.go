package ai

import (
	"strings"
	"testing"
)

func TestTuningRegistry(t *testing.T) {
	if _, err := ApplyTuning(Easy, map[string]int{"MagicWeight": 999}); err == nil {
		t.Fatal("unapproved knob accepted")
	}
	tuned, err := ApplyTuning(Easy, map[string]int{"LMRMinMove": 3})
	if err != nil || tuned.LMRMinMove != 3 || Easy.LMRMinMove == 3 {
		t.Fatalf("tuning mutated the base profile: %+v %v", tuned, err)
	}
	if _, err := ApplyTuning(Easy, map[string]int{"LMRMinMove": 999}); err == nil {
		t.Fatal("out-of-range knob accepted")
	}
}

func TestTuningDeterminism(t *testing.T) {
	a, err := RunSweep(Easy, map[string]int{"LMRMinMove": 2}, 1, "test")
	if err != nil {
		t.Fatal(err)
	}
	b, err := RunSweep(Easy, map[string]int{"LMRMinMove": 2}, 1, "test")
	if err != nil {
		t.Fatal(err)
	}
	if a.Result != b.Result || a.CorpusHash != b.CorpusHash {
		t.Fatalf("sweep not reproducible:\n%+v\n%+v", a, b)
	}
	if a.SampleOK || !strings.Contains(CorpusVersion, "v3.0") {
		t.Fatalf("bad sweep metadata: %+v", a)
	}
	if a.Result.IllegalMoves < 0 || a.Result.Timeouts < 0 {
		t.Fatalf("negative diagnostic counts: %+v", a.Result)
	}
}
