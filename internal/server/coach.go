package server

import (
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
)

// V30-19..V30-24: analysis coach. Every published score comes from a
// completed search sweep (CompletedDepth > 0); unsatisfied searches are
// discarded instead of plotted as if they were evaluations.

const (
	coachMaxBudget = 200 * time.Millisecond
	coachMaxArrows = 4
)

type coachRequest struct {
	FEN       string `json:"fen"`
	Variant   string `json:"variant"`
	PlayedUCI string `json:"playedUci"`
	BudgetMS  int    `json:"budgetMs"`
	Points    []struct {
		Ply    int    `json:"ply"`
		EvalCp int    `json:"evalCp"`
		MateIn int    `json:"mateIn"`
		Depth  int    `json:"depth"`
		SAN    string `json:"san"`
		Color  string `json:"color"`
	} `json:"points"`
}

type coachArrow struct {
	From string `json:"from"`
	To   string `json:"to"`
	SAN  string `json:"san"`
}

type coachResponse struct {
	OK        bool         `json:"ok"`
	Error     string       `json:"error,omitempty"`
	Variant   string       `json:"variant,omitempty"`
	Arrows    []coachArrow `json:"arrows,omitempty"`
	Played    string       `json:"played,omitempty"`
	BestLine  []string     `json:"bestLine,omitempty"`
	Curve     []coachPoint `json:"curve,omitempty"`
	Estimates []string     `json:"estimates,omitempty"`
	NoteTR    string       `json:"noteTr,omitempty"`
}

type coachPoint struct {
	Ply            int     `json:"ply"`
	WinProbability float64 `json:"winProbability"`
	Estimate       bool    `json:"estimate"`
}

func coachPosition(req coachRequest) (chess.Position, string, error) {
	variant := chess.NormalizeVariant(req.Variant)
	fen := strings.TrimSpace(req.FEN)
	var pos chess.Position
	if fen != "" {
		p, err := chess.FromFEN(fen)
		if err != nil {
			return pos, variant, err
		}
		pos = p
	} else {
		switch variant {
		case string(chess.VariantKOTH):
			pos = chess.NewKOTHGame()
		case string(chess.VariantAtomic):
			pos = chess.NewAtomicGame()
		case string(chess.VariantThreeCheck):
			pos = chess.NewThreeCheckGame()
		case string(chess.VariantChess960):
			pos = chess.Chess960StartPosition(518)
		case string(chess.VariantCrazyhouse):
			pos = chess.NewCrazyhouseGame()
		case string(chess.VariantAntichess):
			pos = chess.NewAntichessGame()
		default:
			pos = chess.NewGame()
		}
	}
	// The FEN carries its variant suffix; keep the explicit variant too.
	if pos.Variant == "" {
		pos.Variant = variant
	}
	return pos, variant, nil
}

func coachBudget(req coachRequest) time.Duration {
	budget := time.Duration(req.BudgetMS) * time.Millisecond
	if budget <= 0 {
		budget = 120 * time.Millisecond
	}
	if budget > coachMaxBudget {
		budget = coachMaxBudget
	}
	return budget
}

func handleCoachThreats(w http.ResponseWriter, r *http.Request) {
	var req coachRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, coachResponse{Error: "invalid JSON"})
		return
	}
	pos, variant, err := coachPosition(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, coachResponse{Error: err.Error()})
		return
	}
	result := ai.AnalyzePositionWithCancel(&pos, variant, coachMaxArrows, coachBudget(req), r.Context().Done())
	if result.CompletedDepth <= 0 {
		writeJSON(w, http.StatusOK, coachResponse{OK: true, Variant: variant, NoteTR: "Arama tamamlanmadı; ok tahmini çizilmedi."})
		return
	}
	arrows := []coachArrow{}
	for _, line := range result.Lines {
		mv, ok := parseUCIMove(&pos, line.Move)
		if !ok {
			continue // only legal squares are rendered
		}
		arrows = append(arrows, coachArrow{
			From: chess.SquareName(mv.From), To: chess.SquareName(mv.To), SAN: line.SAN,
		})
	}
	writeJSON(w, http.StatusOK, coachResponse{OK: true, Variant: variant, Arrows: arrows, NoteTR: "Oklar tahmini tehditlerdir; kesin güç göstergesi değildir."})
}

func handleCoachRefutation(w http.ResponseWriter, r *http.Request) {
	var req coachRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, coachResponse{Error: "invalid JSON"})
		return
	}
	pos, variant, err := coachPosition(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, coachResponse{Error: err.Error()})
		return
	}
	result := ai.AnalyzePositionWithCancel(&pos, variant, 3, coachBudget(req), r.Context().Done())
	if result.CompletedDepth <= 0 || len(result.Lines) == 0 {
		writeJSON(w, http.StatusOK, coachResponse{OK: true, Variant: variant, NoteTR: "Arama tamamlanmadı; güvenilir karşılık yok."})
		return
	}
	played := ""
	if mv, ok := parseUCIMove(&pos, req.PlayedUCI); ok {
		played = chess.MoveToSAN(&pos, mv)
	}
	best := result.Lines[0]
	// PV entries are drawn only from the completed exact line.
	line := append([]string{best.Move}, best.PV...)
	writeJSON(w, http.StatusOK, coachResponse{
		OK: true, Variant: variant, Played: played, BestLine: line,
		NoteTR: "Seçilen hat tamamlanmış aramanın tahmini en iyi hattıdır.",
	})
}

// winProbability maps a centipawn/mate evaluation to an estimate in [0,1].
// Mate scores saturate, the curve is monotone, and an uncompleted search is
// rejected by the caller before it reaches this function.
func winProbability(cp, mate int) float64 {
	if mate > 0 {
		return 0.99
	}
	if mate < 0 {
		return 0.01
	}
	return 1.0 / (1.0 + math.Exp(-float64(cp)/400.0))
}

func handleCoachCurve(w http.ResponseWriter, r *http.Request) {
	var req coachRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, coachResponse{Error: "invalid JSON"})
		return
	}
	out := []coachPoint{}
	for _, p := range req.Points {
		if p.Depth <= 0 {
			continue // never plot an early-exit score
		}
		out = append(out, coachPoint{
			Ply: p.Ply, WinProbability: math.Round(winProbability(p.EvalCp, p.MateIn)*1000) / 1000,
			Estimate: true,
		})
	}
	writeJSON(w, http.StatusOK, coachResponse{OK: true, Curve: out, NoteTR: "Kazanma olasılığı tahminidir; mutlak güç göstergesi değildir."})
}

func handleCoachTurningPoints(w http.ResponseWriter, r *http.Request) {
	var req coachRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, coachResponse{Error: "invalid JSON"})
		return
	}
	estimates := []string{}
	valid := make([]struct {
		Ply   int
		SAN   string
		Color string
		Swing int
	}, 0, len(req.Points))
	for _, p := range req.Points {
		if p.Depth <= 0 {
			continue
		}
		valid = append(valid, struct {
			Ply   int
			SAN   string
			Color string
			Swing int
		}{Ply: p.Ply, SAN: p.SAN, Color: p.Color, Swing: p.EvalCp})
	}
	sort.SliceStable(valid, func(i, j int) bool { return valid[i].Ply < valid[j].Ply })
	for i := 1; i < len(valid); i++ {
		swing := valid[i].Swing - valid[i-1].Swing
		if valid[i].Color == "b" {
			swing = -swing
		}
		if swing >= 60 {
			estimates = append(estimates, valid[i].SAN+" hamlesi tahmini olarak durumu lehine çevirdi (+"+coachItoa(swing)+" cp)")
		} else if swing <= -60 {
			estimates = append(estimates, valid[i].SAN+" hamlesi tahmini olarak durumunu zayıflattı ("+coachItoa(swing)+" cp)")
		}
	}
	writeJSON(w, http.StatusOK, coachResponse{OK: true, Estimates: estimates, NoteTR: "Dönüm noktaları tahmini değerlendirme farklarına dayanır."})
}

func coachItoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	buf := [20]byte{}
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// handleCoachSession is a bounded, cancellation-aware analysis request. The
// deep evaluator is intentionally not started here: a disconnected client
// must not leave a detached search running.
func handleCoachSession(w http.ResponseWriter, r *http.Request) {
	if requestCanceled(w, r) {
		return
	}
	var req coachRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, coachResponse{Error: "invalid JSON"})
		return
	}
	pos, variant, err := coachPosition(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, coachResponse{Error: err.Error()})
		return
	}
	result := ai.AnalyzePositionWithCancel(&pos, variant, 3, coachBudget(req), r.Context().Done())
	if result.CompletedDepth <= 0 {
		writeJSON(w, http.StatusOK, coachResponse{OK: true, Variant: variant, NoteTR: "Arama iptal edildi veya tamamlanmadı."})
		return
	}
	writeJSON(w, http.StatusOK, coachResponse{OK: true, Variant: variant, NoteTR: "Tahmini analiz tamamlandı."})
}
