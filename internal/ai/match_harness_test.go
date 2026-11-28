package ai

import "testing"

func TestMatchHarnessIsDeterministic(t *testing.T) {
	first := RunMatch(Easy, Medium, 2)
	second := RunMatch(Easy, Medium, 2)
	if first != second {
		t.Fatalf("match not reproducible: %+v vs %+v", first, second)
	}
	if first.Games != 2 || first.Wins+first.Draws+first.Losses != 2 {
		t.Fatalf("bad WDL accounting: %+v", first)
	}
	if first.Score < 0 || first.Score > 1 {
		t.Fatalf("score out of range: %f", first.Score)
	}
	t.Log(first.String())
}
