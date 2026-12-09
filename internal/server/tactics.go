package server

import (
	"errors"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/storage"
)

const (
	defaultPuzzleRating = 1200.0
	puzzleRatingK       = 32.0
	maxSolvedLedger     = 2000
)

// TurkishMotifs is the canonical terminology for verified tactical motifs.
// Keys are stable English identifiers; labels are the exact Turkish names
// required by the Turkish-first UI.
var TurkishMotifs = map[string]string{
	ai.MotifFork:             "Çatal",
	ai.MotifPin:              "Açmaz",
	ai.MotifSkewer:           "Şiş",
	ai.MotifDiscoveredCheck:  "Ara şah",
	ai.MotifSmotheredMate:    "Boğmaca matı",
	ai.MotifCorridorMate:     "Koridor matı",
	ai.MotifSacrificialMate:  "Fedalı mat",
	ai.MotifBackRank:         "Arka sıra matı",
	ai.MotifMateInN:          "Mat ağı",
	ai.MotifDiscoveredAttack: "Açılış saldırısı",
	ai.MotifTactic:           "Taktik",
}

type MotifDTO struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

type TacticsResponse struct {
	OK        bool         `json:"ok"`
	Error     string       `json:"error,omitempty"`
	Source    string       `json:"source,omitempty"`
	Motifs    []MotifDTO   `json:"motifs,omitempty"`
	Puzzles   []ai.Puzzle  `json:"puzzles,omitempty"`
	Meta      []PuzzleMeta `json:"meta,omitempty"`
	Generated bool         `json:"generated,omitempty"`
}

// verifiedPuzzles returns only puzzle-bank entries that passed engine
// verification, so theme filters never expose a fabricated solution.
func verifiedPuzzles() []ai.Puzzle {
	out := make([]ai.Puzzle, 0, len(ai.Puzzles))
	for _, p := range ai.Puzzles {
		if verified, ok := ai.PuzzleByID(p.ID); ok && verified.ID == p.ID {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// applyPuzzleResult is a pure rating/streak transition. A puzzle already in
// the solved ledger cannot be replayed to inflate the user's rating. Streaks
// advance only on consecutive UTC days and reset on a wrong answer or a gap.
func applyPuzzleResult(progress storage.PuzzleProgressRecord, puzzleID string, puzzleRating float64, correct bool, now time.Time) storage.PuzzleProgressRecord {
	for _, id := range progress.SolvedIDs {
		if id == puzzleID {
			return progress
		}
	}
	if progress.Rating <= 0 {
		progress.Rating = defaultPuzzleRating
	}
	if puzzleRating <= 0 {
		puzzleRating = defaultPuzzleRating
	}
	expected := 1.0 / (1.0 + math.Pow(10, (puzzleRating-progress.Rating)/400))
	score := 0.0
	if correct {
		score = 1.0
	}
	progress.Rating = math.Round((progress.Rating+puzzleRatingK*(score-expected))*10) / 10

	day := now.UTC().Format("2006-01-02")
	if correct {
		yesterday := now.UTC().AddDate(0, 0, -1).Format("2006-01-02")
		switch progress.LastDay {
		case yesterday:
			progress.Streak++
		case day:
			// Already practised today; the streak does not advance twice.
		default:
			progress.Streak = 1
		}
		if progress.Streak > progress.BestStreak {
			progress.BestStreak = progress.Streak
		}
		progress.LastDay = day
		progress.SolvedIDs = append(progress.SolvedIDs, puzzleID)
		if len(progress.SolvedIDs) > maxSolvedLedger {
			progress.SolvedIDs = progress.SolvedIDs[len(progress.SolvedIDs)-maxSolvedLedger:]
		}
	} else {
		progress.Streak = 0
		progress.LastDay = day
	}
	progress.UpdatedAt = now.UTC()
	return progress
}

type PuzzleResultRequest struct {
	PuzzleID     string `json:"puzzleId"`
	Correct      bool   `json:"correct,omitempty"` // ignored compatibility field
	FEN          string `json:"fen,omitempty"`
	From         string `json:"from,omitempty"`
	To           string `json:"to,omitempty"`
	Promo        string `json:"promo,omitempty"`
	SessionToken string `json:"sessionToken,omitempty"`
}

type PuzzleProgressDTO struct {
	Rating      float64         `json:"rating"`
	Streak      int             `json:"streak"`
	BestStreak  int             `json:"bestStreak"`
	Reviewed    int             `json:"reviewed"`
	ReviewQueue []ReviewCardDTO `json:"reviewQueue"`
}

type PuzzleProgressResponse struct {
	OK       bool               `json:"ok"`
	Error    string             `json:"error,omitempty"`
	Rating   float64            `json:"rating,omitempty"`
	Streak   int                `json:"streak"`
	Progress *PuzzleProgressDTO `json:"progress,omitempty"`
}

func handlePuzzleResult(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	store := mgr.Store()
	if store == nil {
		writeJSON(w, http.StatusServiceUnavailable, PuzzleProgressResponse{Error: "storage unavailable"})
		return
	}
	var req PuzzleResultRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, PuzzleProgressResponse{Error: "invalid JSON"})
		return
	}
	puzzle, record, resolveErr := resolvePuzzleRecord(mgr, r, req.PuzzleID)
	if resolveErr != nil {
		if errors.Is(resolveErr, errPuzzleForbidden) {
			writeJSON(w, http.StatusForbidden, PuzzleProgressResponse{Error: resolveErr.Error()})
			return
		}
		writeJSON(w, http.StatusNotFound, PuzzleProgressResponse{Error: "puzzle not found"})
		return
	}
	outcome, err := verifyPuzzleEventFor(puzzle, req.FEN, req.From, req.To, req.Promo)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, PuzzleProgressResponse{Error: err.Error()})
		return
	}
	owner := repertoireOwner(r, mgr, req.SessionToken)
	if record != nil && record.OwnerID != "" {
		owner = record.OwnerID
	}
	progress, found, err := store.GetPuzzleProgress(owner)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, PuzzleProgressResponse{Error: "storage error"})
		return
	}
	if !found {
		progress = storage.PuzzleProgressRecord{UserID: owner}
	}
	alreadySolved := false
	for _, id := range progress.SolvedIDs {
		if id == puzzle.ID {
			alreadySolved = true
			break
		}
	}
	updated := applyPuzzleResult(progress, puzzle.ID, float64(puzzle.Rating), outcome == "solved", time.Now())
	if err := store.PutPuzzleProgress(updated); err != nil {
		writeJSON(w, http.StatusInternalServerError, PuzzleProgressResponse{Error: "storage error"})
		return
	}
	if outcome == "solved" && !alreadySolved && owner != "" {
		if mgr.Quests() != nil {
			mgr.Quests().RecordEvent(owner, "puzzles", 1)
		}
		if mgr.League() != nil {
			_ = mgr.League().RecordPuzzle(owner)
		}
	}
	writeJSON(w, http.StatusOK, PuzzleProgressResponse{OK: true, Rating: updated.Rating, Streak: updated.Streak})
}

func handlePuzzleProgress(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	store := mgr.Store()
	if store == nil {
		writeJSON(w, http.StatusServiceUnavailable, PuzzleProgressResponse{Error: "storage unavailable"})
		return
	}
	owner := repertoireOwner(r, mgr, "")
	progress, found, err := store.GetPuzzleProgress(owner)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, PuzzleProgressResponse{Error: "storage error"})
		return
	}
	if !found {
		progress = storage.PuzzleProgressRecord{UserID: owner, Rating: defaultPuzzleRating}
	}
	reviews, err := store.ListReviews(owner)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, PuzzleProgressResponse{Error: "storage error"})
		return
	}
	queue := make([]ReviewCardDTO, 0, maxReviewQueue)
	for _, card := range reviews {
		if len(queue) >= maxReviewQueue {
			break
		}
		queue = append(queue, reviewDTO(card))
	}
	dto := PuzzleProgressDTO{
		Rating: progress.Rating, Streak: progress.Streak, BestStreak: progress.BestStreak,
		Reviewed: len(progress.SolvedIDs), ReviewQueue: queue,
	}
	writeJSON(w, http.StatusOK, PuzzleProgressResponse{OK: true, Progress: &dto})
}

func handleTacticsMotifs(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	counts := map[string]int{}
	for _, p := range verifiedPuzzles() {
		if p.Motif != "" {
			counts[p.Motif]++
		}
	}
	_, generated := generatedPuzzleRecords(r, mgr)
	for _, rec := range generated {
		if rec.Motif != "" {
			counts[rec.Motif]++
		}
	}
	out := make([]MotifDTO, 0, len(TurkishMotifs))
	for key, label := range TurkishMotifs {
		out = append(out, MotifDTO{Key: key, Label: label, Count: counts[key]})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	writeJSON(w, http.StatusOK, TacticsResponse{OK: true, Motifs: out})
}

func handleTacticsPuzzles(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	motif := strings.TrimSpace(r.URL.Query().Get("motif"))
	if motif != "" {
		if _, ok := TurkishMotifs[motif]; !ok {
			writeJSON(w, http.StatusBadRequest, TacticsResponse{Error: "unknown motif"})
			return
		}
	}
	source := strings.TrimSpace(r.URL.Query().Get("source"))
	if source == "" {
		source = "all"
	}
	switch source {
	case "bank", "generated", "all":
	default:
		writeJSON(w, http.StatusBadRequest, TacticsResponse{Error: "invalid source"})
		return
	}
	owner, generated := generatedPuzzleRecords(r, mgr)
	includeBank := source == "bank" || (source == "all" && owner == "")
	if source == "all" && owner != "" {
		includeBank = true
	}
	// A generated-only request without an identity falls back to the bank so
	// offline/guest clients still get a playable list.
	if source == "generated" && owner == "" {
		source, includeBank = "bank", true
	}
	out := []ai.Puzzle{}
	meta := []PuzzleMeta{}
	if includeBank {
		for _, p := range verifiedPuzzles() {
			if motif != "" && p.Motif != motif {
				continue
			}
			out = append(out, p)
			meta = append(meta, PuzzleMeta{ID: p.ID, Source: "bank", Motif: p.Motif, Rating: p.Rating})
		}
	}
	if source != "bank" && owner != "" {
		for _, rec := range generated {
			if motif != "" && rec.Motif != motif {
				continue
			}
			p, ok := puzzleRecordToAI(rec)
			if !ok {
				continue
			}
			out = append(out, p)
			meta = append(meta, PuzzleMeta{
				ID: rec.ID, Generated: true, Source: generatedPuzzleSource, Badge: "generated",
				GameID: rec.GameID, Title: rec.Title, Motif: rec.Motif, Rating: rec.Rating, Variant: rec.Variant,
			})
		}
	}
	writeJSON(w, http.StatusOK, TacticsResponse{
		OK: true, Source: source, Puzzles: out, Meta: meta,
		Generated: source != "bank" && owner != "",
	})
}
