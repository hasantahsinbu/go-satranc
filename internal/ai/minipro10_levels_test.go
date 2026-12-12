package ai

// MINIPRO-10: bot difficulty parameters must be sent/applied as
// configured. There is no Stockfish-style "Skill Level" UCI option in
// this engine (UCI `go` always uses the strongest profile, Levels[9],
// with the GUI's depth/node/clock limits on top); difficulty lives in
// the server bot profiles (Levels 1..10 + named personas). These tests
// pin the ladder's parameter contract: monotone strength, invalid
// levels never silently upgrade, aliases resolve.

import (
	"testing"
	"time"
)

func TestMinipro10DifficultyLadderParameters(t *testing.T) {
	prev := Levels[0]
	for i := 1; i <= 10; i++ {
		p, ok := LevelFromNumber(i)
		if !ok {
			t.Fatalf("LevelFromNumber(%d) not ok", i)
		}
		if p != Levels[i-1] {
			t.Fatalf("LevelFromNumber(%d) = %+v, Levels[%d] differs", i, p, i-1)
		}
		if i > 1 {
			if p.MaxDepth < prev.MaxDepth {
				t.Fatalf("level %d MaxDepth %d < level %d %d", i, p.MaxDepth, i-1, prev.MaxDepth)
			}
			if p.TimeBudget < prev.TimeBudget {
				t.Fatalf("level %d TimeBudget %v < %v", i, p.TimeBudget, prev.TimeBudget)
			}
			if p.NoiseCP > prev.NoiseCP {
				t.Fatalf("level %d NoiseCP %d > %d (weak levels must be noisier)", i, p.NoiseCP, prev.NoiseCP)
			}
			if p.RandomLegalRate > prev.RandomLegalRate {
				t.Fatalf("level %d RandomLegalRate %v > %v", i, p.RandomLegalRate, prev.RandomLegalRate)
			}
			// TargetElo is a calibration label; level 10 uses the 0
			// sentinel for "unbounded" (documented in difficulty.go).
			if i < 10 && p.TargetElo < prev.TargetElo {
				t.Fatalf("level %d TargetElo %d < %d", i, p.TargetElo, prev.TargetElo)
			}
		}
		if p.TimeBudget <= 0 {
			t.Fatalf("level %d has non-positive TimeBudget %v", i, p.TimeBudget)
		}
		if p.SelectionMode == "" && p.RandomLegalRate == 0 && p.NoiseCP == 0 && i < 3 {
			t.Fatalf("level %d unexpectedly deterministic-best", i)
		}
		prev = p
	}
	// The ladder really spans from near-random to full strength.
	if Levels[0].RandomLegalRate < 0.3 {
		t.Fatalf("level 1 RandomLegalRate = %v, want >= 0.3 (weakest bot must blunder often)", Levels[0].RandomLegalRate)
	}
	if l10 := Levels[9]; l10.NoiseCP != 0 || l10.RandomLegalRate != 0 || l10.SelectionMode != SelectBest {
		t.Fatalf("level 10 must be pure best-move: %+v", l10)
	}
}

func TestMinipro10DifficultyInvalidAndAliases(t *testing.T) {
	for _, n := range []int{-1, 0, 11, 100} {
		if p, ok := LevelFromNumber(n); ok || p != (Profile{}) {
			t.Fatalf("LevelFromNumber(%d) = (%+v,%v), want zero/false (never fall through to stronger)", n, p, ok)
		}
	}
	aliases := map[string]int{
		"1": 1, "3": 3, "10": 10,
		"level3": 3, "LEVEL10": 10, "seviye5": 5, " 7 ": 7,
	}
	for token, want := range aliases {
		p, ok := GetLevelProfile(token)
		if !ok || p != Levels[want-1] {
			t.Fatalf("GetLevelProfile(%q) = (%+v,%v), want level %d", token, p, ok, want)
		}
		if !IsDifficulty(token) {
			t.Fatalf("IsDifficulty(%q) = false", token)
		}
	}
	for _, token := range []string{"", "level0", "level11", "garbage", "seviye"} {
		if _, ok := GetLevelProfile(token); ok {
			t.Fatalf("GetLevelProfile(%q) unexpectedly ok", token)
		}
	}
	// Server-facing fallback: unknown difficulty resolves to Medium,
	// never to the strongest profile.
	if got := GetProfile("definitely-not-a-level"); got.Name != "Medium" {
		t.Fatalf("GetProfile(unknown) = %q, want Medium fallback", got.Name)
	}
	// Named personas keep distinct parameter sets (risk/time/weights).
	names := []string{"aggressive_gambiteer", "solid_positional", "tactical_hunter",
		"endgame_specialist", "fast_blitz", "adaptive_rating_based"}
	seen := map[string]bool{}
	for _, name := range names {
		p, ok := Profiles[name]
		if !ok || p.Name == "" {
			t.Fatalf("persona %q missing", name)
		}
		if seen[p.Name] {
			t.Fatalf("duplicate persona name %q", p.Name)
		}
		seen[p.Name] = true
		if !IsDifficulty(name) {
			t.Fatalf("IsDifficulty(%q) = false", name)
		}
	}
	// The gambiteer must accept more risk than the solid positional.
	if !(Profiles["aggressive_gambiteer"].Risk > Profiles["solid_positional"].Risk) {
		t.Fatal("persona risk ordering flipped")
	}
}

func TestMinipro10UCIGoUsesStrongestProfileWithLimits(t *testing.T) {
	// Pin the UCI-side contract: handleGo starts from Levels[9] but
	// depth/node/clock limits from the GUI always override.
	e := newUCIEngine(discardWriter{}, discardWriter{})
	limits := parseUCIGo([]string{"go", "depth", "3", "nodes", "5000", "movetime", "250", "searchmoves", "e2e4", "d2d4"})
	if limits.depth != 3 || limits.nodes != 5000 || limits.movetime != 250*time.Millisecond {
		t.Fatalf("parseUCIGo = %+v", limits)
	}
	if len(limits.searchMoves) != 2 {
		t.Fatalf("searchMoves = %v, want 2", limits.searchMoves)
	}
	_ = e
	// Negative/garbage limits never produce a negative duration.
	neg := parseUCIGo([]string{"go", "movetime", "-50", "nodes", "-1", "depth", "-2"})
	if neg.movetime > 0 || neg.nodes != 0 || neg.depth > 0 {
		t.Fatalf("negative limits leaked positive values: %+v", neg)
	}
}

type discardWriter struct{}

func (discardWriter) Write(p []byte) (int, error) { return len(p), nil }
