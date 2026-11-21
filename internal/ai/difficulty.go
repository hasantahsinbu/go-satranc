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
		UseNullMove: true, NullReduction: 3, LMRMinMove: 4, LMRMinDepth: 3,
		LMRDeepMove: 999, LMRDeepDepth: 999,
		CaptureScale: 16, HistoryScale: 1, UseHistory: true,
	}
	Hard = Profile{
		Name: "Hard", MaxDepth: 5, TimeBudget: 1800 * time.Millisecond,
		UseKillers: true, UseQuiescence: true, QuiescenceDepth: 3, MaxCheckPlies: 4,
		UseNullMove: true, NullReduction: 3, LMRMinMove: 4, LMRMinDepth: 3,
		LMRDeepMove: 10, LMRDeepDepth: 5, LMRReduction1: 1, LMRReduction2: 2,
		CaptureScale: 16, HistoryScale: 1, UseHistory: true,
	}
	// Analysis is the deep, tightly-budgeted profile used by the asynchronous
	// evaluation worker for the evaluation bar.
	Analysis = Profile{
		Name: "Analysis", MaxDepth: 10, TimeBudget: 280 * time.Millisecond,
		UseKillers: true, UseQuiescence: true, QuiescenceDepth: 2, MaxCheckPlies: 4,
		UseNullMove: true, NullReduction: 3, LMRMinMove: 4, LMRMinDepth: 3,
		LMRDeepMove: 10, LMRDeepDepth: 5, LMRReduction1: 1, LMRReduction2: 2,
		CaptureScale: 16, HistoryScale: 1, UseHistory: true,
		Weights: EvalWeights{TempoBonus: 8, CheckPenalty: 30},
	}
)

// Profiles is the declarative registry of all built-in engine configurations.
var Profiles = map[string]Profile{
	"easy": Easy, "medium": Medium, "hard": Hard, "analysis": Analysis,
}

var Levels = map[string]Level{
	"easy": Easy, "medium": Medium, "hard": Hard,
}

func GetProfile(name string) Profile {
	if p, ok := Profiles[name]; ok {
		return p
	}
	return Medium
}

func GetLevel(name string) Level { return GetProfile(name) }
