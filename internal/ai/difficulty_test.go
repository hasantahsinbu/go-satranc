package ai

import (
	"strconv"
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestTenLevelRegistry(t *testing.T) {
	if len(Levels) != 10 {
		t.Fatalf("got %d levels, want exactly 10", len(Levels))
	}
	for i, level := range Levels {
		if level.Name != "Seviye "+strconv.Itoa(i+1) {
			t.Fatalf("level %d has name %q", i+1, level.Name)
		}
		if i > 0 {
			prev := Levels[i-1]
			if level.MaxDepth < prev.MaxDepth || level.TimeBudget < prev.TimeBudget {
				t.Fatalf("level %d does not increase depth/time: %+v vs %+v", i+1, level, prev)
			}
			if level.NoiseCP > prev.NoiseCP {
				t.Fatalf("level %d increases noise: %d > %d", i+1, level.NoiseCP, prev.NoiseCP)
			}
			if i < 9 && level.TargetElo <= prev.TargetElo {
				t.Fatalf("level %d Elo target %d not above %d", i+1, level.TargetElo, prev.TargetElo)
			}
		}
	}
	if Levels[0].BookPlies != -1 || Levels[9].BookPlies != 18 {
		t.Fatalf("book plies not calibrated: %d / %d", Levels[0].BookPlies, Levels[9].BookPlies)
	}
	if Levels[9].NoiseCP != 0 || Levels[9].SelectionMode != SelectBest {
		t.Fatalf("level 10 must be deterministic: %+v", Levels[9])
	}
	for i, want := range []int{450, 650, 850, 1050, 1250, 1450, 1650, 1850, 2100} {
		if Levels[i].TargetElo != want {
			t.Fatalf("level %d target Elo = %d, want %d", i+1, Levels[i].TargetElo, want)
		}
	}
	for n := 1; n <= 10; n++ {
		key := strconv.Itoa(n)
		if p := GetProfile(key); p.Name != Levels[n-1].Name {
			t.Fatalf("GetProfile(%q) = %q, want %q", key, p.Name, Levels[n-1].Name)
		}
		if p := GetProfile("level" + key); p.Name != Levels[n-1].Name {
			t.Fatalf("GetProfile(level%s) = %q", key, p.Name)
		}
		if !IsDifficulty(key) {
			t.Fatalf("IsDifficulty(%q) = false", key)
		}
	}
	if IsDifficulty("0") || IsDifficulty("11") || IsDifficulty("bogus") {
		t.Fatal("invalid difficulty accepted")
	}
	if p := GetProfile("bogus"); p.Name != Medium.Name {
		t.Fatalf("unknown profile fell back to %q", p.Name)
	}
}

// legalFixture is used for both selection unit tests and end-to-end searches.
func legalFixture(t *testing.T) chess.Position {
	t.Helper()
	p, err := chess.FromFEN("r1bqkbnr/pppp1ppp/2n5/4p3/4P3/5N2/PPPP1PPP/RNBQKB1R w KQkq - 2 3")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func containsMove(moves []chess.Move, m chess.Move) bool {
	for _, candidate := range moves {
		if candidate == m {
			return true
		}
	}
	return false
}

func TestLevelSelectionNeverReturnsIllegalMove(t *testing.T) {
	pos := legalFixture(t)
	moves := chess.GenerateLegalMoves(&pos)
	scores := make(map[chess.Move]int, len(moves))
	for i, m := range moves {
		scores[m] = (len(moves) - i) * 10
	}
	for seed := int64(0); seed < 8; seed++ {
		SetSearchSeed(seed)
		for _, level := range Levels {
			chosen := chooseRootMove(level, moves, moves[0], scores)
			if !containsMove(moves, chosen) {
				t.Fatalf("level %q returned illegal move from seed %d", level.Name, seed)
			}
		}
	}
}

func TestLevelSelectionDeterministicUnderSeed(t *testing.T) {
	pos := legalFixture(t)
	moves := chess.GenerateLegalMoves(&pos)
	scores := make(map[chess.Move]int, len(moves))
	for i, m := range moves {
		scores[m] = (len(moves) - i) * 10
	}
	for _, level := range []Profile{Levels[0], Levels[2], Levels[3], Levels[4], Levels[5]} {
		SetSearchSeed(99)
		first := chooseRootMove(level, moves, moves[0], scores)
		SetSearchSeed(99)
		second := chooseRootMove(level, moves, moves[0], scores)
		if first != second {
			t.Fatalf("level %q not reproducible with fixed seed: %v vs %v", level.Name, first, second)
		}
	}
}

func TestLevelSelectionStrengthProperties(t *testing.T) {
	pos := legalFixture(t)
	moves := chess.GenerateLegalMoves(&pos)
	scores := make(map[chess.Move]int, len(moves))
	for i, m := range moves {
		scores[m] = 100 - i*10
	}
	// Level 10 has zero noise and chooses the exact best move.
	SetSearchSeed(1)
	if got := chooseRootMove(Levels[9], moves, moves[0], scores); got != moves[0] {
		t.Fatalf("level 10 chose %v over best %v", got, moves[0])
	}
	// Level 6 is bounded: it never chooses a move more than AccuracyCap
	// centipawns below the true best, regardless of noise.
	for seed := int64(0); seed < 12; seed++ {
		SetSearchSeed(seed)
		got := chooseRootMove(Levels[5], moves, moves[0], scores)
		if scores[got] < scores[moves[0]]-Levels[5].AccuracyCap {
			t.Fatalf("level 6 exceeded accuracy cap: %d < %d", scores[got], scores[moves[0]]-Levels[5].AccuracyCap)
		}
	}
	// With random rate 1, level 1 still picks a legal move and eventually
	// explores moves other than the engine's first choice.
	SetSearchSeed(3)
	seen := map[chess.Move]bool{}
	for i := 0; i < 40; i++ {
		seen[chooseRootMove(Levels[0], moves, moves[0], scores)] = true
	}
	if len(seen) < 2 {
		t.Fatal("level 1 never explores alternatives")
	}
}

func TestAllTenLevelsGenerateLegalMoves(t *testing.T) {
	pos := legalFixture(t)
	legal := chess.GenerateLegalMoves(&pos)
	for i, level := range Levels {
		ClearTT()
		SetSearchSeed(int64(i + 1))
		budget := level.TimeBudget
		if budget > 250*time.Millisecond {
			budget = 250 * time.Millisecond // keep the suite fast and deterministic
		}
		res := IterativeDeepening(pos, level, time.Now().Add(budget), nil)
		if !containsMove(legal, res.Move) {
			t.Fatalf("level %d returned illegal move %v", i+1, res.Move)
		}
	}
}

func BenchmarkAllTenLevels(b *testing.B) {
	pos, _ := chess.FromFEN("r1bqkbnr/pppp1ppp/2n5/4p3/4P3/5N2/PPPP1PPP/RNBQKB1R w KQkq - 2 3")
	for _, level := range Levels {
		b.Run(level.Name, func(b *testing.B) {
			for n := 0; n < b.N; n++ {
				ClearTT()
				_ = IterativeDeepening(pos, level, time.Now().Add(level.TimeBudget), nil)
			}
		})
	}
}
