package server

import (
	"math"
	"sort"
	"strings"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
)

type FairPlayService struct {
	mgr *Manager
}

func NewFairPlayService(m *Manager) *FairPlayService { return &FairPlayService{mgr: m} }

type FairPlayTiming struct {
	MeanMs      float64 `json:"meanMs"`
	StddevMs    float64 `json:"stddevMs"`
	MinMs       int64   `json:"minMs"`
	MaxMs       int64   `json:"maxMs"`
	Consistency float64 `json:"consistency"` // 0..100, higher is steadier
	Samples     int     `json:"samples"`
}

type FairPlayTelemetry struct {
	TabBlurs        int   `json:"tabBlurs"`
	HiddenMs        int64 `json:"hiddenMs"`
	FocusReturns    int   `json:"focusReturns"`
	VisibilityCount int   `json:"visibilityCount"`
}

type FairPlayCritical struct {
	Ply        int    `json:"ply"`
	MoveSAN    string `json:"moveSan"`
	EvalBefore int    `json:"evalBefore"`
	EvalAfter  int    `json:"evalAfter"`
	Swing      int    `json:"swing"`
	Kind       string `json:"kind"`
}

type FairPlayReport struct {
	OK              bool               `json:"ok"`
	GameID          string             `json:"gameId"`
	Variant         string             `json:"variant"`
	Result          string             `json:"result"`
	Plies           int                `json:"plies"`
	Timing          FairPlayTiming     `json:"timing"`
	EngineAgreement int                `json:"engineAgreement"` // percent top-1
	SampledPlies    int                `json:"sampledPlies"`
	Critical        []FairPlayCritical `json:"criticalPositions"`
	Telemetry       FairPlayTelemetry  `json:"telemetry"`
	Verdict         string             `json:"verdict"` // clean | watch | review
	Confidence      int                `json:"confidence"`
	Notes           []string           `json:"notes"`
	GeneratedAt     time.Time          `json:"generatedAt"`
}

// Analyze builds an advisory fair-play report. It never mutates game state and
// never issues a ban; the server only exposes evidence for a human reviewer.
func (s *FairPlayService) Analyze(g *Game) FairPlayReport {
	g.mu.Lock()
	variant := g.pos.Variant
	result := chess.ResultString(g.result)
	history := append([]chess.Move(nil), g.history...)
	sans := append([]string(nil), g.san...)
	times := append([]int64(nil), g.moveTimes...)
	telemetry := FairPlayTelemetry{TabBlurs: g.tabBlurs, HiddenMs: g.hiddenMs, FocusReturns: g.focusReturns}
	initialFEN := g.initialFEN
	g.mu.Unlock()

	report := FairPlayReport{OK: true, GameID: g.ID, Variant: variant, Result: result,
		Plies: len(history), Telemetry: telemetry, Critical: []FairPlayCritical{}, Notes: []string{},
		GeneratedAt: time.Now().UTC()}
	report.Timing = fairPlayTiming(times)
	report.EngineAgreement, report.SampledPlies = s.engineAgreement(initialFEN, history, 24)
	report.Critical = fairPlayCritical(initialFEN, history, sans)
	report.Verdict, report.Confidence = fairPlayVerdict(report, len(history))
	if report.Timing.Samples < 5 {
		report.Notes = append(report.Notes, "Yetersiz hamle süresi örneği; zamanlama analizi düşük güvenilirlikte.")
	}
	if telemetry.TabBlurs > 0 {
		report.Notes = append(report.Notes, "Oyun sırasında sekme görünürlüğü değişti; bu tek başına ihlal değildir.")
	}
	if report.EngineAgreement >= 0 && report.EngineAgreement < 45 && len(history) >= 12 {
		report.Notes = append(report.Notes, "Motorun ilk tercihiyle düşük uyum; insan oyuncular için de olağandır.")
	}
	return report
}

func fairPlayTiming(times []int64) FairPlayTiming {
	t := FairPlayTiming{}
	if len(times) == 0 {
		return t
	}
	t.Samples = len(times)
	t.MinMs = times[0]
	t.MaxMs = times[0]
	sum := 0.0
	for _, v := range times {
		if v < 0 {
			v = 0
		}
		if v < t.MinMs {
			t.MinMs = v
		}
		if v > t.MaxMs {
			t.MaxMs = v
		}
		sum += float64(v)
	}
	t.MeanMs = sum / float64(len(times))
	var variance float64
	for _, v := range times {
		if v < 0 {
			v = 0
		}
		d := float64(v) - t.MeanMs
		variance += d * d
	}
	t.StddevMs = math.Sqrt(variance / float64(len(times)))
	if t.MeanMs > 0 {
		cv := t.StddevMs / t.MeanMs
		t.Consistency = 100 - math.Min(100, cv*100/1.5)
	}
	return t
}

func (s *FairPlayService) engineAgreement(initialFEN string, history []chess.Move, maxSamples int) (int, int) {
	pos, err := chess.FromFEN(initialFEN)
	if err != nil {
		return 0, 0
	}
	if maxSamples <= 0 || len(history) == 0 {
		return 0, 0
	}
	// Replay once so sampled positions are exact, not reconstructed from SAN.
	positions := make([]chess.Position, 0, len(history))
	for _, mv := range history {
		positions = append(positions, pos.Clone())
		chess.MakeMove(&pos, mv)
	}
	step := len(positions) / maxSamples
	if step < 1 {
		step = 1
	}
	agreed, sampled := 0, 0
	cfg := ai.Analysis
	cfg.MaxDepth = 2
	cfg.TimeBudget = 35 * time.Millisecond
	deadline := time.Now().Add(2500 * time.Millisecond)
	for i := 0; i < len(positions) && sampled < maxSamples; i += step {
		if time.Now().After(deadline) {
			break
		}
		best := ai.SearchDetailed(positions[i], cfg, time.Now().Add(40*time.Millisecond), nil)
		if best.Move == history[i] {
			agreed++
		}
		sampled++
	}
	if sampled == 0 {
		return 0, 0
	}
	return int(math.Round(float64(agreed) / float64(sampled) * 100)), sampled
}

func fairPlayCritical(initialFEN string, history []chess.Move, sans []string) []FairPlayCritical {
	pos, err := chess.FromFEN(initialFEN)
	if err != nil {
		return []FairPlayCritical{}
	}
	out := make([]FairPlayCritical, 0, 4)
	for i, mv := range history {
		before := ai.EvaluatePosition(&pos)
		chess.MakeMove(&pos, mv)
		after := ai.EvaluatePosition(&pos)
		swing := after.Centipawns - before.Centipawns
		abs := swing
		if abs < 0 {
			abs = -abs
		}
		kind := ""
		switch {
		case abs >= 300:
			kind = "critical"
		case abs >= 150:
			kind = "spike"
		}
		if kind != "" {
			san := ""
			if i < len(sans) {
				san = sans[i]
			}
			out = append(out, FairPlayCritical{Ply: i + 1, MoveSAN: san,
				EvalBefore: before.Centipawns, EvalAfter: after.Centipawns, Swing: swing, Kind: kind})
			if len(out) >= 8 {
				break
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		ai, aj := out[i].Swing, out[j].Swing
		if ai < 0 {
			ai = -ai
		}
		if aj < 0 {
			aj = -aj
		}
		return ai > aj
	})
	return out
}

func fairPlayVerdict(r FairPlayReport, plies int) (string, int) {
	score := 0
	if plies < 8 {
		return "clean", 20
	}
	if r.EngineAgreement >= 80 {
		score += 35
	} else if r.EngineAgreement >= 60 {
		score += 15
	} else if r.EngineAgreement > 0 {
		score -= 20
	}
	if r.Timing.Samples >= 10 {
		switch {
		case r.Timing.Consistency >= 55:
			score += 15
		case r.Timing.Consistency < 20:
			score -= 25
		default:
			score -= 5
		}
		if r.Timing.StddevMs < 25 {
			score -= 10 // implausibly uniform timing
		}
	}
	if r.Telemetry.TabBlurs >= 3 {
		score -= 15
	}
	if r.Telemetry.HiddenMs > 60000 {
		score -= 10
	}
	if len(r.Critical) >= 6 {
		score -= 10
	}
	switch {
	case score >= 25:
		return "clean", min(95, 55+score)
	case score >= 0:
		return "watch", 50
	default:
		return "review", min(90, 45-score)
	}
}

// FairPlayTelemetryUpdate is the authenticated client visibility report.
type FairPlayTelemetryUpdate struct {
	Blurs        int   `json:"blurs"`
	HiddenMs     int64 `json:"hiddenMs"`
	FocusReturns int   `json:"focusReturns"`
}

func (s *FairPlayService) RecordTelemetry(g *Game, upd FairPlayTelemetryUpdate) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if upd.Blurs > 0 {
		g.tabBlurs += min(upd.Blurs, 500)
	}
	if upd.HiddenMs > 0 {
		g.hiddenMs += min(upd.HiddenMs, int64(24*time.Hour/time.Millisecond))
	}
	if upd.FocusReturns > 0 {
		g.focusReturns += min(upd.FocusReturns, 500)
	}
}

// ArenaFairPlayBoard is one board entry in an arena fair-play report aggregating finished pairings for one tournament.
type ArenaFairPlayBoard struct {
	RoomID  string          `json:"roomId"`
	White   string          `json:"white"`
	Black   string          `json:"black"`
	Report  *FairPlayReport `json:"report,omitempty"`
	Missing string          `json:"missing,omitempty"`
}

type ArenaFairPlayResponse struct {
	OK      bool                 `json:"ok"`
	ArenaID string               `json:"arenaId"`
	Boards  []ArenaFairPlayBoard `json:"boards"`
	Summary string               `json:"summary"`
}

func (s *FairPlayService) ArenaReport(arenaID string) ArenaFairPlayResponse {
	resp := ArenaFairPlayResponse{OK: true, ArenaID: arenaID, Boards: []ArenaFairPlayBoard{}}
	am := s.mgr.Arenas()
	am.mu.RLock()
	arena := am.arenas[arenaID]
	var pairings []arenaPairing
	if arena != nil {
		for _, p := range arena.Pairings {
			pairings = append(pairings, *p)
		}
	}
	am.mu.RUnlock()
	if arena == nil {
		return ArenaFairPlayResponse{OK: false, ArenaID: arenaID}
	}
	cleanish, review, missing := 0, 0, 0
	for _, p := range pairings {
		if p.RoomID == "" {
			continue
		}
		room, ok := s.mgr.Rooms().Get(p.RoomID)
		if !ok {
			resp.Boards = append(resp.Boards, ArenaFairPlayBoard{RoomID: p.RoomID, White: p.White,
				Black: p.Black, Missing: "oda kapatıldı"})
			missing++
			continue
		}
		room.mu.Lock()
		g := room.Game
		room.mu.Unlock()
		if g == nil {
			missing++
			continue
		}
		report := s.Analyze(g)
		resp.Boards = append(resp.Boards, ArenaFairPlayBoard{RoomID: p.RoomID, White: p.White,
			Black: p.Black, Report: &report})
		if report.Verdict == "review" {
			review++
		} else {
			cleanish++
		}
	}
	resp.Summary = strings.TrimSpace(battleItoa(len(resp.Boards)) + " masa · " + battleItoa(cleanish) +
		" temiz · " + battleItoa(review) + " inceleme · " + battleItoa(missing) + " eksik")
	return resp
}
