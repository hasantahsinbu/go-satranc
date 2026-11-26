package server

import "testing"

func TestClassifyMoveV2BrilliantIsDeterministic(t *testing.T) {
	brilliant := ClassificationInput{
		Loss: 0, Phase: "middlegame", AlternativeGap: 220, PVPlies: 4, Sacrifice: true, Mate: 0,
	}
	if got := classifyMoveV2(brilliant); got != "!!" {
		t.Fatalf("brilliant classification = %q, want !!", got)
	}
	tests := []struct {
		name  string
		input ClassificationInput
	}{
		{"opening", ClassificationInput{Loss: 0, Phase: "opening", AlternativeGap: 220, PVPlies: 4, Sacrifice: true}},
		{"small_gap", ClassificationInput{Loss: 0, Phase: "middlegame", AlternativeGap: 80, PVPlies: 4, Sacrifice: true}},
		{"short_pv", ClassificationInput{Loss: 0, Phase: "middlegame", AlternativeGap: 220, PVPlies: 1, Sacrifice: true}},
		{"not_sacrifice", ClassificationInput{Loss: 0, Phase: "middlegame", AlternativeGap: 220, PVPlies: 4}},
		{"lost_cp", ClassificationInput{Loss: 60, Phase: "middlegame", AlternativeGap: 220, PVPlies: 4, Sacrifice: true}},
	}
	for _, tc := range tests {
		if got := classifyMoveV2(tc.input); got == "!!" {
			t.Fatalf("%s incorrectly classified as brilliant", tc.name)
		}
	}
}

func TestClassifyMoveV2BasicBuckets(t *testing.T) {
	cases := []struct {
		loss int
		want string
	}{
		{5, ""}, {25, "?!"}, {70, "?"}, {200, "??"},
	}
	for _, tc := range cases {
		if got := classifyMoveV2(ClassificationInput{Loss: tc.loss, Phase: "endgame", PVPlies: 1}); got != tc.want {
			t.Fatalf("loss %d -> %q, want %q", tc.loss, got, tc.want)
		}
	}
}
