package ai

import (
	"strconv"
	"strings"
	"time"
)

// EvalWeights holds small, data-driven adjustments applied by the engine when
// scoring leaf nodes. They let a Profile tune evaluation without changing the
// chess knowledge tables themselves.
type EvalWeights struct {
	TempoBonus        int // added to the side-to-move's leaf score
	CheckPenalty      int // applied when standing pat in check
	ActivityBonus     int // percentage adjustment to piece activity
	StructureBonus    int // percentage adjustment to pawn structure
	SpaceBonus        int // percentage adjustment to central control
	KingPressureBonus int // percentage adjustment to attacks near the enemy king
}

// Profile is a fully data-driven engine configuration. Every search knob that
// used to be a literal in search.go lives here so profiles can be added by
// editing this file alone.
type Profile struct {
	Name          string
	MaxDepth      int
	TimeBudget    time.Duration
	Randomness    float64
	UseKillers    bool
	UseQuiescence bool

	QuiescenceDepth int
	MaxCheckPlies   int
	UseNullMove     bool
	NullReduction   int
	UseDeltaPruning bool    // skip hopeless captures in quiescence by stand-pat + gain
	UseSEEPruning   bool    // skip losing captures in quiescence unless they check
	UseRootPVS      bool    // null-window root search with re-search on fail-high
	BookBias        float64 // preference strength for opening-book lines
	Risk            float64 // tolerance for speculative/incorrect trades

	LMRMinMove    int
	LMRMinDepth   int
	LMRDeepMove   int
	LMRDeepDepth  int
	LMRReduction1 int
	LMRReduction2 int

	CaptureScale int  // MVV-LVA victim multiplier
	HistoryScale int  // history bonus per depth^2
	UseHistory   bool // enable history heuristic in move ordering
	Weights      EvalWeights

	// Ten-level difficulty configuration (mission §4 / 23.2). All values are
	// calibration targets, not guaranteed Elo ratings; see docs/MISSION4_REPORT.md.
	TargetElo       int     // approximate Elo the level aims for
	BookPlies       int     // -1: no book, 0: legacy unlimited, >0: maximum opening-book plies
	NoiseCP         int     // symmetric centipawn noise applied to root move scores
	RandomLegalRate float64 // probability of choosing a uniformly random legal move
	SampleRate      float64 // probability of sampling from the selection pool
	SelectionMode   string  // SelectBest/SelectBounded/SelectTop3/SelectSoftmax3/SelectSoftmax2
	AccuracyCap     int     // for SelectBounded: maximum centipawns below the best move
	ExactRootScores bool    // score every root move with a full window for noise/selection
	Seed            int64   // nonzero: deterministic per-search RNG (persona games)
	Workers         int     // Lazy SMP helpers, 1..4; 0 = CHESS_THREADS or 1
}

// Root move selection modes. Every mode operates on the engine's legal move
// list only; randomness can never introduce an illegal move.
const (
	SelectBest     = "best"
	SelectBounded  = "bounded"
	SelectTop3     = "top3"
	SelectSoftmax3 = "softmax3"
	SelectSoftmax2 = "softmax2"
)

// LevelFromNumber resolves 1..10 to the calibrated profile. Invalid numbers
// return ok=false and never fall through to a stronger level.
func LevelFromNumber(n int) (Profile, bool) {
	if n < 1 || n > 10 {
		return Profile{}, false
	}
	return Levels[n-1], true
}

// IsDifficulty reports whether name is an accepted difficulty token: the ten
// numeric levels, their "levelN" aliases, or a legacy named profile.
func IsDifficulty(name string) bool {
	if _, ok := GetLevelProfile(name); ok {
		return true
	}
	_, ok := Profiles[strings.ToLower(strings.TrimSpace(name))]
	return ok
}

// GetLevelProfile resolves a difficulty token. Numeric tokens are the primary
// API; "level1"…"level10" are accepted aliases for existing clients.
func GetLevelProfile(name string) (Profile, bool) {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" {
		return Profile{}, false
	}
	if n, err := strconv.Atoi(key); err == nil {
		return LevelFromNumber(n)
	}
	for _, prefix := range []string{"level", "seviye"} {
		if strings.HasPrefix(key, prefix) {
			if n, err := strconv.Atoi(strings.TrimPrefix(key, prefix)); err == nil {
				return LevelFromNumber(n)
			}
		}
	}
	return Profile{}, false
}

// Level is kept as an alias so existing callers and tests remain source
// compatible with the previous API.
type Level = Profile

var (
	Easy = Profile{
		Name: "Easy", MaxDepth: 2, TimeBudget: 150 * time.Millisecond,
		QuiescenceDepth: 2, MaxCheckPlies: 2, CaptureScale: 16, HistoryScale: 1,
		LMRMinMove: 999, LMRMinDepth: 999, LMRDeepMove: 999, LMRDeepDepth: 999,
	}
	Medium = Profile{
		Name: "Medium", MaxDepth: 3, TimeBudget: 600 * time.Millisecond,
		UseKillers: true, UseQuiescence: true, QuiescenceDepth: 2, MaxCheckPlies: 4,
		UseNullMove: true, NullReduction: 3, UseDeltaPruning: true, UseSEEPruning: true,
		LMRMinMove: 4, LMRMinDepth: 3,
		LMRDeepMove: 999, LMRDeepDepth: 999,
		CaptureScale: 16, HistoryScale: 1, UseHistory: true,
	}
	Hard = Profile{
		Name: "Hard", MaxDepth: 5, TimeBudget: 1800 * time.Millisecond,
		UseKillers: true, UseQuiescence: true, QuiescenceDepth: 3, MaxCheckPlies: 4,
		UseNullMove: true, NullReduction: 3, UseDeltaPruning: true, UseSEEPruning: true,
		LMRMinMove: 4, LMRMinDepth: 3,
		LMRDeepMove: 10, LMRDeepDepth: 5, LMRReduction1: 1, LMRReduction2: 2,
		CaptureScale: 16, HistoryScale: 1, UseHistory: true,
	}
	// Analysis is the deep, tightly-budgeted profile used by the asynchronous
	// evaluation worker for the evaluation bar.
	Analysis = Profile{
		Name: "Analysis", MaxDepth: 10, TimeBudget: 280 * time.Millisecond,
		UseKillers: true, UseQuiescence: true, QuiescenceDepth: 2, MaxCheckPlies: 4,
		// Analysis favours fidelity over speed: pruning a marginally losing
		// capture can change a blunder classification, so it stays off here.
		UseNullMove: true, NullReduction: 3, UseRootPVS: true,
		LMRMinMove: 4, LMRMinDepth: 3,
		LMRDeepMove: 10, LMRDeepDepth: 5, LMRReduction1: 1, LMRReduction2: 2,
		CaptureScale: 16, HistoryScale: 1, UseHistory: true,
		Weights: EvalWeights{TempoBonus: 8, CheckPenalty: 30},
	}
)

// TimeBudgetForClock allocates a search budget from the engine's authoritative
// remaining time and increment. Safety reserves at least a quarter of the
// remaining clock (and the whole increment as a floor), and the allocation is
// never more than a third of what is left or the profile's own maximum. The
// result is clamped to [minBudget, profile.TimeBudget] so short clocks still
// get a legal-move search and long clocks never overrun the profile.
func TimeBudgetForClock(remaining, increment time.Duration, profile Profile) time.Duration {
	if profile.TimeBudget <= 0 || remaining <= 0 {
		return 0
	}
	const minBudget = 20 * time.Millisecond
	safety := remaining / 4
	if increment > 0 && increment > safety {
		safety = increment
	}
	if safety < 100*time.Millisecond {
		safety = 100 * time.Millisecond
	}
	alloc := remaining - safety
	if alloc < 0 {
		alloc = 0
	}
	if capByShare := remaining / 3; alloc > capByShare {
		alloc = capByShare
	}
	if alloc > profile.TimeBudget {
		alloc = profile.TimeBudget
	}
	if alloc < minBudget && alloc > 0 {
		alloc = minBudget
	}
	if alloc > remaining {
		alloc = remaining
	}
	return alloc
}

// Six independently configured bot personalities. Each differs in evaluation
// weights, book preference, risk tolerance, time usage and search settings;
// none bypasses the shared legality guard in the server.
var (
	AggressiveGambiteer = Profile{
		Name: "Aggressive Gambiteer", MaxDepth: 4, TimeBudget: 1200 * time.Millisecond,
		Randomness: 0.15, UseKillers: true, UseQuiescence: true, QuiescenceDepth: 2,
		MaxCheckPlies: 4, UseNullMove: true, NullReduction: 2, CaptureScale: 20,
		BookBias: 1.4, Risk: 0.9, Weights: EvalWeights{TempoBonus: 12, CheckPenalty: -10},
	}
	SolidPositional = Profile{
		Name: "Solid Positional", MaxDepth: 5, TimeBudget: 1500 * time.Millisecond,
		Randomness: 0.02, UseKillers: true, UseQuiescence: true, QuiescenceDepth: 3,
		MaxCheckPlies: 3, UseNullMove: true, NullReduction: 3, UseHistory: true,
		BookBias: 0.9, Risk: 0.1, Weights: EvalWeights{TempoBonus: 2, CheckPenalty: 20},
	}
	TacticalHunter = Profile{
		Name: "Tactical Hunter", MaxDepth: 5, TimeBudget: 1400 * time.Millisecond,
		Randomness: 0.08, UseKillers: true, UseQuiescence: true, QuiescenceDepth: 4,
		MaxCheckPlies: 6, UseNullMove: true, NullReduction: 2, UseHistory: true,
		BookBias: 0.6, Risk: 0.6, Weights: EvalWeights{TempoBonus: 6, CheckPenalty: -5},
	}
	EndgameSpecialist = Profile{
		Name: "Endgame Specialist", MaxDepth: 6, TimeBudget: 1800 * time.Millisecond,
		Randomness: 0.02, UseKillers: true, UseQuiescence: true, QuiescenceDepth: 3,
		MaxCheckPlies: 4, UseNullMove: true, NullReduction: 3, UseHistory: true,
		BookBias: 0.4, Risk: 0.3, Weights: EvalWeights{TempoBonus: 14, CheckPenalty: 10},
	}
	FastBlitz = Profile{
		Name: "Fast Blitz", MaxDepth: 2, TimeBudget: 180 * time.Millisecond,
		Randomness: 0.2, UseQuiescence: true, QuiescenceDepth: 1, MaxCheckPlies: 2,
		BookBias: 1.1, Risk: 0.5, Weights: EvalWeights{TempoBonus: 4},
	}
	AdaptiveRatingBased = Profile{
		Name: "Adaptive Rating-Based", MaxDepth: 4, TimeBudget: 900 * time.Millisecond,
		Randomness: 0.05, UseKillers: true, UseQuiescence: true, QuiescenceDepth: 2,
		MaxCheckPlies: 4, UseNullMove: true, NullReduction: 3, UseHistory: true,
		BookBias: 0.7, Risk: 0.4, Weights: EvalWeights{TempoBonus: 7, CheckPenalty: 8},
	}
)

// Profiles is the declarative registry of all built-in engine configurations.
// levelDefaults fills in the engine knobs that are not meant to vary between
// levels, keeping each level definition short and auditable.
func levelDefaults(p Profile) Profile {
	if p.CaptureScale == 0 {
		p.CaptureScale = 16
	}
	if p.HistoryScale == 0 {
		p.HistoryScale = 1
	}
	if p.QuiescenceDepth == 0 {
		p.QuiescenceDepth = 2
	}
	if p.MaxCheckPlies == 0 {
		p.MaxCheckPlies = 3
	}
	if p.LMRMinMove == 0 {
		p.LMRMinMove = 999
	}
	if p.LMRMinDepth == 0 {
		p.LMRMinDepth = 999
	}
	if p.LMRDeepMove == 0 {
		p.LMRDeepMove = 999
	}
	if p.LMRDeepDepth == 0 {
		p.LMRDeepDepth = 999
	}
	return p
}

// Levels is the authoritative ten-level ladder. Level 1 is the weakest and
// level 10 the strongest. The calibration targets are documented and measured
// in docs/MISSION4_REPORT.md; they are not advertised Elo guarantees.
var Levels = [10]Profile{
	levelDefaults(Profile{
		Name: "Seviye 1", TargetElo: 450, MaxDepth: 1, TimeBudget: 30 * time.Millisecond,
		BookPlies: -1, NoiseCP: 220, RandomLegalRate: 0.45, ExactRootScores: true,
	}),
	levelDefaults(Profile{
		Name: "Seviye 2", TargetElo: 650, MaxDepth: 2, TimeBudget: 50 * time.Millisecond,
		BookPlies: 2, NoiseCP: 160, RandomLegalRate: 0.30, ExactRootScores: true,
	}),
	levelDefaults(Profile{
		Name: "Seviye 3", TargetElo: 850, MaxDepth: 2, TimeBudget: 80 * time.Millisecond,
		BookPlies: 4, NoiseCP: 120, SampleRate: 0.18, SelectionMode: SelectTop3,
		ExactRootScores: true,
	}),
	levelDefaults(Profile{
		Name: "Seviye 4", TargetElo: 1050, MaxDepth: 3, TimeBudget: 120 * time.Millisecond,
		BookPlies: 6, NoiseCP: 85, SampleRate: 0.12, SelectionMode: SelectSoftmax3,
		UseKillers: true, ExactRootScores: true,
	}),
	levelDefaults(Profile{
		Name: "Seviye 5", TargetElo: 1250, MaxDepth: 3, TimeBudget: 180 * time.Millisecond,
		BookPlies: 8, NoiseCP: 55, SampleRate: 0.08, SelectionMode: SelectSoftmax2,
		UseKillers: true, UseQuiescence: true, ExactRootScores: true,
	}),
	levelDefaults(Profile{
		Name: "Seviye 6", TargetElo: 1450, MaxDepth: 4, TimeBudget: 260 * time.Millisecond,
		BookPlies: 10, NoiseCP: 35, SelectionMode: SelectBounded, AccuracyCap: 90,
		UseKillers: true, UseQuiescence: true, QuiescenceDepth: 3, MaxCheckPlies: 4,
		ExactRootScores: true,
	}),
	levelDefaults(Profile{
		Name: "Seviye 7", TargetElo: 1650, MaxDepth: 5, TimeBudget: 400 * time.Millisecond,
		BookPlies: 12, NoiseCP: 20, SelectionMode: SelectBounded, AccuracyCap: 50,
		UseKillers: true, UseQuiescence: true, QuiescenceDepth: 3, MaxCheckPlies: 4,
		UseNullMove: true, NullReduction: 3, UseDeltaPruning: true, UseSEEPruning: true,
		UseHistory: true, LMRMinMove: 4, LMRMinDepth: 3, ExactRootScores: true,
	}),
	levelDefaults(Profile{
		Name: "Seviye 8", TargetElo: 1850, MaxDepth: 6, TimeBudget: 650 * time.Millisecond,
		BookPlies: 14, NoiseCP: 10, SelectionMode: SelectBounded, AccuracyCap: 25,
		UseKillers: true, UseQuiescence: true, QuiescenceDepth: 4, MaxCheckPlies: 5,
		UseNullMove: true, NullReduction: 3, UseDeltaPruning: true, UseSEEPruning: true,
		UseHistory: true, UseRootPVS: true,
		LMRMinMove: 4, LMRMinDepth: 3, LMRDeepMove: 10, LMRDeepDepth: 5,
		LMRReduction1: 1, LMRReduction2: 2, ExactRootScores: true,
	}),
	levelDefaults(Profile{
		Name: "Seviye 9", TargetElo: 2100, MaxDepth: 8, TimeBudget: 1000 * time.Millisecond,
		BookPlies: 16, NoiseCP: 3, SelectionMode: SelectBest,
		UseKillers: true, UseQuiescence: true, QuiescenceDepth: 4, MaxCheckPlies: 6,
		UseNullMove: true, NullReduction: 3, UseDeltaPruning: true, UseSEEPruning: true,
		UseHistory: true, UseRootPVS: true,
		LMRMinMove: 4, LMRMinDepth: 3, LMRDeepMove: 10, LMRDeepDepth: 5,
		LMRReduction1: 1, LMRReduction2: 2,
		Weights: EvalWeights{TempoBonus: 8, CheckPenalty: 20},
	}),
	levelDefaults(Profile{
		Name: "Seviye 10", TargetElo: 0, MaxDepth: 12, TimeBudget: 1600 * time.Millisecond,
		BookPlies: 18, NoiseCP: 0, SelectionMode: SelectBest,
		UseKillers: true, UseQuiescence: true, QuiescenceDepth: 4, MaxCheckPlies: 6,
		UseNullMove: true, NullReduction: 3, UseDeltaPruning: true, UseSEEPruning: true,
		UseHistory: true, UseRootPVS: true,
		LMRMinMove: 4, LMRMinDepth: 3, LMRDeepMove: 10, LMRDeepDepth: 5,
		LMRReduction1: 1, LMRReduction2: 2,
		Weights: EvalWeights{TempoBonus: 10, CheckPenalty: 25},
	}),
}

var Profiles = map[string]Profile{
	"easy": Easy, "medium": Medium, "hard": Hard, "analysis": Analysis,
	"aggressive_gambiteer":  AggressiveGambiteer,
	"solid_positional":      SolidPositional,
	"tactical_hunter":       TacticalHunter,
	"endgame_specialist":    EndgameSpecialist,
	"fast_blitz":            FastBlitz,
	"adaptive_rating_based": AdaptiveRatingBased,
}

func init() {
	// Make numeric levels first-class registry entries so every map-based
	// validator (including the HTTP layer) accepts them without a special case.
	for i, p := range Levels {
		n := strconv.Itoa(i + 1)
		Profiles[n] = p
		Profiles["level"+n] = p
		Profiles["seviye"+n] = p
	}
}

func GetProfile(name string) Profile {
	if p, ok := GetLevelProfile(name); ok {
		return p
	}
	if p, ok := Profiles[strings.ToLower(strings.TrimSpace(name))]; ok {
		return p
	}
	return Medium
}

func GetLevel(name string) Level { return GetProfile(name) }
