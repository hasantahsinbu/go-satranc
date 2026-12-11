package server

import (
	"math"
	"net/http"
	"sort"
	"time"

	"go-satranc/internal/storage"
)

const (
	defaultEasiness = 2.5
	minEasiness     = 1.3
	maxReviewQueue  = 20
	// maxIntervalDays caps SM-2 growth (MINIPRO-7): uncapped, repeated
	// perfect grades multiply the interval until DueAt leaves the
	// marshalable year range and every later PutReview fails.
	maxIntervalDays = 36500
)

// ApplySM2 updates one card with the standard SM-2 grading rule. It is a pure
// function of the card, grade and timestamp, so identical inputs always yield
// identical intervals — no wall-clock RNG is involved.
func ApplySM2(card storage.ReviewRecord, grade int, now time.Time) storage.ReviewRecord {
	if grade < 0 {
		grade = 0
	}
	if grade > 5 {
		grade = 5
	}
	if card.Easiness <= 0 {
		card.Easiness = defaultEasiness
	}
	q := float64(5 - grade)
	card.Easiness = math.Max(minEasiness, card.Easiness+0.1-q*(0.08+q*0.02))
	if grade < 3 {
		card.Repetitions = 0
		card.IntervalDays = 1
	} else {
		card.Repetitions++
		switch card.Repetitions {
		case 1:
			card.IntervalDays = 1
		case 2:
			card.IntervalDays = 6
		default:
			card.IntervalDays = int(math.Round(float64(card.IntervalDays) * card.Easiness))
		}
	}
	if card.IntervalDays < 1 {
		card.IntervalDays = 1
	}
	if card.IntervalDays > maxIntervalDays {
		card.IntervalDays = maxIntervalDays
	}
	card.LastGrade = grade
	card.Attempts++
	card.DueAt = now.AddDate(0, 0, card.IntervalDays)
	card.UpdatedAt = now.UTC()
	return card
}

func reviewCardID(owner, repertoireID, moveUCI string) string {
	return owner + "\x00" + repertoireID + "\x00" + moveUCI
}

type ReviewRequest struct {
	RepertoireID string `json:"repertoireId"`
	MoveUCI      string `json:"moveUci"`
	Grade        int    `json:"grade"`
	SessionToken string `json:"sessionToken,omitempty"`
}

type ReviewCardDTO struct {
	ID           string  `json:"id"`
	RepertoireID string  `json:"repertoireId"`
	MoveUCI      string  `json:"moveUci"`
	Easiness     float64 `json:"easiness"`
	IntervalDays int     `json:"intervalDays"`
	Repetitions  int     `json:"repetitions"`
	Attempts     int     `json:"attempts"`
	LastGrade    int     `json:"lastGrade"`
	DueAt        string  `json:"dueAt"`
}

type ReviewResponse struct {
	OK    bool            `json:"ok"`
	Error string          `json:"error,omitempty"`
	Card  *ReviewCardDTO  `json:"card,omitempty"`
	Cards []ReviewCardDTO `json:"cards,omitempty"`
	Hint  string          `json:"hint,omitempty"`
}

func reviewDTO(card storage.ReviewRecord) ReviewCardDTO {
	return ReviewCardDTO{
		ID: card.ID, RepertoireID: card.RepertoireID, MoveUCI: card.MoveUCI,
		Easiness: card.Easiness, IntervalDays: card.IntervalDays,
		Repetitions: card.Repetitions, Attempts: card.Attempts, LastGrade: card.LastGrade,
		DueAt: card.DueAt.UTC().Format(time.RFC3339),
	}
}

func handleReviewSubmit(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	store := mgr.Store()
	if store == nil {
		writeJSON(w, http.StatusServiceUnavailable, ReviewResponse{Error: "storage unavailable"})
		return
	}
	var req ReviewRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, ReviewResponse{Error: "invalid JSON"})
		return
	}
	owner := repertoireOwner(r, mgr, req.SessionToken)
	id := reviewCardID(owner, req.RepertoireID, req.MoveUCI)
	// Serialise the read-modify-write (MINIPRO-7): each submission must
	// count exactly once in Attempts/Repetitions.
	mgr.writeMu.Lock()
	defer mgr.writeMu.Unlock()
	existing, found, err := store.GetReview(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, ReviewResponse{Error: "storage error"})
		return
	}
	if !found {
		existing = storage.ReviewRecord{
			ID: id, OwnerID: owner, RepertoireID: req.RepertoireID, MoveUCI: req.MoveUCI,
			Easiness: defaultEasiness,
		}
	}
	updated := ApplySM2(existing, req.Grade, time.Now().UTC())
	if err := store.PutReview(updated); err != nil {
		writeJSON(w, http.StatusInternalServerError, ReviewResponse{Error: "storage error"})
		return
	}
	dto := reviewDTO(updated)
	writeJSON(w, http.StatusOK, ReviewResponse{OK: true, Card: &dto})
}

func handleReviewList(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	store := mgr.Store()
	if store == nil {
		writeJSON(w, http.StatusServiceUnavailable, ReviewResponse{Error: "storage unavailable"})
		return
	}
	owner := repertoireOwner(r, mgr, "")
	records, err := store.ListReviews(owner)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, ReviewResponse{Error: "storage error"})
		return
	}
	// One card per move, oldest due first, bounded. A duplicate submission
	// therefore cannot inflate the review queue.
	seen := map[string]bool{}
	cards := make([]ReviewCardDTO, 0, len(records))
	for _, record := range records {
		if seen[record.MoveUCI] || time.Now().Before(record.DueAt) {
			continue
		}
		seen[record.MoveUCI] = true
		cards = append(cards, reviewDTO(record))
	}
	sort.Slice(cards, func(i, j int) bool {
		if cards[i].DueAt != cards[j].DueAt {
			return cards[i].DueAt < cards[j].DueAt
		}
		return cards[i].MoveUCI < cards[j].MoveUCI
	})
	if len(cards) > maxReviewQueue {
		cards = cards[:maxReviewQueue]
	}
	writeJSON(w, http.StatusOK, ReviewResponse{OK: true, Cards: cards})
}

// handleReviewHint returns the expected move only after at least one attempt.
// A first-time hint would bypass the practice loop entirely.
func handleReviewHint(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	store := mgr.Store()
	if store == nil {
		writeJSON(w, http.StatusServiceUnavailable, ReviewResponse{Error: "storage unavailable"})
		return
	}
	owner := repertoireOwner(r, mgr, "")
	id := reviewCardID(owner, r.URL.Query().Get("repertoireId"), r.URL.Query().Get("moveUci"))
	card, found, err := store.GetReview(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, ReviewResponse{Error: "storage error"})
		return
	}
	hint := ""
	if found && card.Attempts > 0 {
		hint = card.MoveUCI
	}
	writeJSON(w, http.StatusOK, ReviewResponse{OK: true, Hint: hint})
}
