package server

import (
	"strings"
	"testing"
)

func TestProfanityNormalization(t *testing.T) {
	policy := DefaultProfanityPolicy()
	for _, input := range []string{"s1k", "s.i.k", "SİK", "sık", "s-i-k"} {
		verdict := ClassifyChatText(input, policy)
		if !verdict.Matched {
			t.Fatalf("%q was not matched (normalized %q)", input, verdict.Normalized)
		}
	}
	clean := ClassifyChatText("Harika bir oyun oldu, teşekkürler!", policy)
	if clean.Action != "allow" || clean.Matched {
		t.Fatalf("false positive: %+v", clean)
	}
	masked := ClassifyChatText("siktir dedim", policy)
	if masked.Action != "mask" || strings.Contains(masked.Text, "siktir") {
		t.Fatalf("mask failed: %+v", masked)
	}
	blocked := ApplyChatPolicy(strings.Repeat("a", 600), policy)
	if blocked.Action != "block" {
		t.Fatalf("oversized chat not blocked: %+v", blocked)
	}
}

func TestProfanityFuzzing(t *testing.T) {
	policy := DefaultProfanityPolicy()
	inputs := []string{"", "!!!", "şİk", "s\t1\nk", "http://javascript:alert(1)", "😀😀", strings.Repeat("ö", 1000)}
	for _, input := range inputs {
		got := ApplyChatPolicy(input, policy)
		if got.Action == "" {
			t.Fatalf("no verdict for %q", input)
		}
	}
}
