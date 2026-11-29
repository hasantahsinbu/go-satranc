package server

import (
	"net/http"
	"sort"
)

// isMistakeClassification reports whether a classification belongs in the
// review queue. Good and brilliant moves are intentionally excluded.
func isMistakeClassification(classification string) bool {
	switch classification {
	case "Inaccuracy", "Mistake", "Blunder", "?!", "?", "??":
		return true
	default:
		return false
	}
}

// moverAdvantageEstimate converts a White-perspective evaluation into the
// mover's perspective. It is used only for estimate labels, never to claim an
// objective skill measurement.
func moverAdvantageEstimate(cp int, color string) int {
	if color == "black" {
		return -cp
	}
	return cp
}

// buildPostGameInsights derives a deterministic phase breakdown, missed wins,
// blunders and key moments from one classified game. Every accuracy number is
// an estimate from a bounded-depth search; the response says so explicitly.
func buildPostGameInsights(plies []AnalyzePly) (phases []AnalysisPhaseSummary, missedWins, blunders, keyMoments []AnalysisKeyMoment) {
	phases = []AnalysisPhaseSummary{}
	missedWins, blunders, keyMoments = []AnalysisKeyMoment{}, []AnalysisKeyMoment{}, []AnalysisKeyMoment{}
	type phaseLosses struct {
		white, black []int
		summary      *AnalysisPhaseSummary
	}
	order := []string{"opening", "middlegame", "endgame"}
	buckets := map[string]*phaseLosses{}
	for _, name := range order {
		s := AnalysisPhaseSummary{Phase: name}
		phases = append(phases, s)
		buckets[name] = &phaseLosses{summary: &phases[len(phases)-1]}
	}
	for _, p := range plies {
		phase := p.Phase
		if phase == "" {
			phase = "opening"
		}
		b := buckets[phase]
		if b == nil {
			b = buckets["opening"]
		}
		b.summary.Plies++
		if p.Color == "white" {
			b.white = append(b.white, p.Loss)
		} else {
			b.black = append(b.black, p.Loss)
		}
		blunder := p.Loss >= 200 || p.Classification == "Blunder" || p.Classification == "??"
		if blunder {
			b.summary.Blunders++
			blunders = append(blunders, AnalysisKeyMoment{
				Ply: p.Ply, SAN: p.SAN, Color: p.Color, Classification: p.Classification,
				Loss: p.Loss, Note: "Büyük değerlendirme kaybı (tahmin)",
			})
		}
		if p.Loss >= 300 && p.BestAltUCI != "" && moverAdvantageEstimate(p.Centipawns, p.Color) >= 200 {
			missedWins = append(missedWins, AnalysisKeyMoment{
				Ply: p.Ply, SAN: p.SAN, Color: p.Color, Classification: p.Classification,
				Loss: p.Loss, Note: "Kaçan galibiyet fırsatı (tahmin)",
			})
		}
		if p.Loss >= 100 {
			keyMoments = append(keyMoments, AnalysisKeyMoment{
				Ply: p.Ply, SAN: p.SAN, Color: p.Color, Classification: p.Classification,
				Loss: p.Loss, Note: "Kritik an (tahmin)",
			})
		}
	}
	for _, b := range buckets {
		b.summary.WhiteAccuracyEstimate = accuracyFor(b.white)
		b.summary.BlackAccuracyEstimate = accuracyFor(b.black)
	}
	sort.SliceStable(keyMoments, func(i, j int) bool {
		if keyMoments[i].Loss != keyMoments[j].Loss {
			return keyMoments[i].Loss > keyMoments[j].Loss
		}
		return keyMoments[i].Ply < keyMoments[j].Ply
	})
	if len(keyMoments) > 5 {
		keyMoments = keyMoments[:5]
	}
	return phases, missedWins, blunders, keyMoments
}

// handleAnalyzeMistakes converts a game analysis into a replayable queue of
// mistakes. Each entry carries the position before and after the mistake plus
// the engine's best move, so a client can jump to the mistake and replay both
// the played move and the stronger alternative.
func handleAnalyzeMistakes(w http.ResponseWriter, r *http.Request) {
	if requestCanceled(w, r) {
		return
	}
	var req AnalyzeRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, MistakesResponse{Error: "invalid JSON"})
		return
	}
	result, status := analyzeGame(r, req)
	if status != http.StatusOK {
		writeJSON(w, status, MistakesResponse{Error: result.Error})
		return
	}
	out := MistakesResponse{OK: true, Variant: result.Variant, Mistakes: []Mistake{}}
	for _, p := range result.Plies {
		if !isMistakeClassification(p.Classification) {
			continue
		}
		out.Mistakes = append(out.Mistakes, Mistake{
			Ply:            p.Ply,
			SAN:            p.SAN,
			Color:          p.Color,
			FEN:            p.PrevFEN,
			NextFEN:        p.FEN,
			PlayedUCI:      p.Move,
			BestMoveUCI:    p.BestAltUCI,
			BestMoveSAN:    p.BestAltSAN,
			Classification: p.Classification,
			Loss:           p.Loss,
		})
	}
	writeJSON(w, http.StatusOK, out)
}
