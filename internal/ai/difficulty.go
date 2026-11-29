package ai

import "time"

// EvalWeights holds small, data-driven adjustments applied by the engine when
// scoring leaf nodes. They let a Profile tune evaluation without changing the
// chess knowledge tables themselves.
type EvalWeights struct {
	TempoBonus   int // added to the side-to-move's leaf score
	CheckPenalty int // applied when standing pat in check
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
	UseDeltaPruning bool // skip hopeless captures in quiescence by stand-pat + gain
	UseSEEPruning   bool // skip losing captures in quiescence unless they check
	UseRootPVS      bool // null-window root search with re-search on fail-high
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
var Profiles = map[string]Profile{
	"easy": Easy, "medium": Medium, "hard": Hard, "analysis": Analysis,
	"aggressive_gambiteer": AggressiveGambiteer,
	"solid_positional":     SolidPositional,
	"tactical_hunter":      TacticalHunter,
	"endgame_specialist":   EndgameSpecialist,
	"fast_blitz":           FastBlitz,
	"adaptive_rating_based": AdaptiveRatingBased,
}

func GetProfile(name string) Profile {
	if p, ok := Profiles[name]; ok {
		return p
	}
	return Medium
}

func GetLevel(name string) Level { return GetProfile(name) }
