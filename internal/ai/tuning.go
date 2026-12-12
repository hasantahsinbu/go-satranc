package ai

import (
	"fmt"
	"runtime"
	"sort"
	"time"
)

// TuningKnob is one guarded parameter-tuning knob. Only knobs on the approved registry
// may be changed, never arbitrary weights or production profile defaults.
type TuningKnob struct {
	Name     string
	Apply    func(*Profile, int)
	Min, Max int
}

var tuningRegistry = map[string]TuningKnob{
	"LMRMinMove":      {"LMRMinMove", func(p *Profile, v int) { p.LMRMinMove = v }, 1, 12},
	"LMRMinDepth":     {"LMRMinDepth", func(p *Profile, v int) { p.LMRMinDepth = v }, 1, 8},
	"LMRReduction1":   {"LMRReduction1", func(p *Profile, v int) { p.LMRReduction1 = v }, 0, 4},
	"NullReduction":   {"NullReduction", func(p *Profile, v int) { p.NullReduction = v }, 0, 4},
	"QuiescenceDepth": {"QuiescenceDepth", func(p *Profile, v int) { p.QuiescenceDepth = v }, 0, 8},
}

// ApplyTuning returns a copy of base with approved knobs applied. Unknown or
// out-of-range knobs are rejected; the caller's profile is never mutated.
func ApplyTuning(base Profile, knobs map[string]int) (Profile, error) {
	out := base
	names := make([]string, 0, len(knobs))
	for name := range knobs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		knob, ok := tuningRegistry[name]
		if !ok {
			return base, fmt.Errorf("unapproved tuning knob %q", name)
		}
		value := knobs[name]
		if value < knob.Min || value > knob.Max {
			return base, fmt.Errorf("knob %q out of range [%d,%d]", name, knob.Min, knob.Max)
		}
		knob.Apply(&out, value)
	}
	return out, nil
}

func TuningKnobNames() []string {
	out := make([]string, 0, len(tuningRegistry))
	for name := range tuningRegistry {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// SweepRecord records every measurement needed to reproduce or reject a
// tuning result. No ELO claim is made from a small sample.
type SweepRecord struct {
	Version    string         `json:"version"`
	Seed       int64          `json:"seed"`
	Knobs      map[string]int `json:"knobs"`
	Commit     string         `json:"commit,omitempty"`
	GoVersion  string         `json:"goVersion"`
	Platform   string         `json:"platform"`
	CPUs       int            `json:"cpus"`
	Games      int            `json:"games"`
	Result     MatchResult    `json:"result"`
	CorpusHash string         `json:"corpusHash"`
	SampleOK   bool           `json:"sampleOk"`
	DurationMS int64          `json:"durationMs"`
}

// RunSweep applies fixed knobs to both sides (candidate vs baseline) and
// executes a fixed-depth match. Identical seeds and configs produce identical
// results; aborted games are discarded by RunMatch before scoring.
func RunSweep(base Profile, knobs map[string]int, games int, commit string) (SweepRecord, error) {
	record := SweepRecord{
		Version: CorpusVersion, Seed: 1, Knobs: knobs, Commit: commit,
		GoVersion: runtime.Version(), Platform: runtime.GOOS + "/" + runtime.GOARCH,
		CPUs: runtime.NumCPU(), Games: games, CorpusHash: CorpusHash(),
	}
	candidate, err := ApplyTuning(base, knobs)
	if err != nil {
		return record, err
	}
	SetSearchSeed(record.Seed)
	start := time.Now()
	record.Result = RunMatch(candidate, base, games)
	record.DurationMS = time.Since(start).Milliseconds()
	record.SampleOK = games >= 10
	return record, nil
}
