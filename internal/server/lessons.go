package server

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"go-satranc/internal/chess"
)

//go:embed lessons_data.json
var lessonContent embed.FS

// LessonStep is one validated position/move pair. Move is UCI; narrationTr is
// the Turkish explanation shown after the learner commits a legal move.
type LessonStep struct {
	FEN         string `json:"fen"`
	Move        string `json:"move"`
	NarrationTR string `json:"narrationTr"`
	Hint        string `json:"hint"`
}

// Lesson is one embedded, versioned, source-attributed lesson.
type Lesson struct {
	ID       string       `json:"id"`
	Version  int          `json:"version"`
	TitleTR  string       `json:"titleTr"`
	Source   string       `json:"source"`
	Steps    []LessonStep `json:"steps"`
}

var (
	lessons          []Lesson
	lessonsByID      map[string]Lesson
	lessonSchemaErr  error
)

func init() {
	data, err := lessonContent.ReadFile("lessons_data.json")
	if err != nil {
		lessonSchemaErr = err
		return
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields() // schema rejects unknown fields
	if err := dec.Decode(&lessons); err != nil {
		lessonSchemaErr = err
		return
	}
	lessonsByID = make(map[string]Lesson, len(lessons))
	for _, lesson := range lessons {
		if err := ValidateLesson(lesson); err != nil {
			lessonSchemaErr = err
			return
		}
		lessonsByID[lesson.ID] = lesson
	}
}

// ValidateLesson enforces the embedded content contract: versioned,
// attributed, Turkish prose, legal steps. No external fetch is allowed.
func ValidateLesson(lesson Lesson) error {
	if lesson.ID == "" || lesson.Version < 1 {
		return fmt.Errorf("lesson %q has no id or version", lesson.ID)
	}
	if strings.TrimSpace(lesson.Source) == "" {
		return fmt.Errorf("lesson %q has no source attribution", lesson.ID)
	}
	if !hasTurkishMarker(lesson.TitleTR) {
		return fmt.Errorf("lesson %q title is not Turkish", lesson.ID)
	}
	if len(lesson.Steps) == 0 {
		return fmt.Errorf("lesson %q has no steps", lesson.ID)
	}
	for i, step := range lesson.Steps {
		if err := chess.ValidateFEN(step.FEN); err != nil {
			return fmt.Errorf("lesson %q step %d: %w", lesson.ID, i, err)
		}
		if !hasTurkishMarker(step.NarrationTR) || !hasTurkishMarker(step.Hint) {
			return fmt.Errorf("lesson %q step %d prose is not Turkish", lesson.ID, i)
		}
		pos, err := chess.FromFEN(step.FEN)
		if err != nil {
			return err
		}
		if !hasLegalUCI(pos, step.Move) {
			return fmt.Errorf("lesson %q step %d move %s is illegal", lesson.ID, i, step.Move)
		}
	}
	return nil
}

func hasTurkishMarker(s string) bool {
	return strings.ContainsAny(s, "çğıöşüÇĞİÖŞÜ") || strings.Contains(strings.ToLower(s), " ve ") ||
		strings.Contains(strings.ToLower(s), "için") || strings.Contains(strings.ToLower(s), "hamle")
}

func hasLegalUCI(pos chess.Position, uci string) bool {
	if len(uci) < 4 || len(uci) > 5 {
		return false
	}
	from, to := chess.ParseSquare(uci[:2]), chess.ParseSquare(uci[2:4])
	var promo chess.Piece = chess.Empty
	if len(uci) == 5 {
		switch strings.ToLower(uci[4:5]) {
		case "q":
			promo = chess.Queen
		case "r":
			promo = chess.Rook
		case "b":
			promo = chess.Bishop
		case "n":
			promo = chess.Knight
		}
	}
	for _, m := range chess.GenerateLegalMoves(&pos) {
		if m.From == from && m.To == to && m.Promo == promo {
			return true
		}
	}
	return false
}

type lessonRequest struct {
	LessonID  string `json:"lessonId"`
	StepIndex int    `json:"stepIndex"`
	From      string `json:"from"`
	To        string `json:"to"`
	Promo     string `json:"promo"`
	Attempted bool   `json:"attempted"`
}

type lessonResponse struct {
	OK          bool       `json:"ok"`
	Error       string     `json:"error,omitempty"`
	Lessons     []Lesson   `json:"lessons,omitempty"`
	Lesson      *Lesson    `json:"lesson,omitempty"`
	StepIndex   int        `json:"stepIndex,omitempty"`
	Completed   bool       `json:"completed,omitempty"`
	NarrationTR string     `json:"narrationTr,omitempty"`
	HintFrom    string     `json:"hintFrom,omitempty"`
	HintTo      string     `json:"hintTo,omitempty"`
}

func handleLessonList(w http.ResponseWriter, r *http.Request) {
	if lessonSchemaErr != nil {
		writeJSON(w, http.StatusInternalServerError, lessonResponse{Error: lessonSchemaErr.Error()})
		return
	}
	writeJSON(w, http.StatusOK, lessonResponse{OK: true, Lessons: lessons})
}

// handleLessonStep validates every move with GenerateLegalMoves in the exact
// lesson position. A wrong move never advances the step.
func handleLessonStep(w http.ResponseWriter, r *http.Request) {
	var req lessonRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, lessonResponse{Error: "invalid JSON"})
		return
	}
	lesson, ok := lessonsByID[req.LessonID]
	if !ok {
		writeJSON(w, http.StatusNotFound, lessonResponse{Error: "unknown lesson"})
		return
	}
	if req.StepIndex < 0 || req.StepIndex >= len(lesson.Steps) {
		writeJSON(w, http.StatusBadRequest, lessonResponse{Error: "invalid step"})
		return
	}
	step := lesson.Steps[req.StepIndex]
	pos, err := chess.FromFEN(step.FEN)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, lessonResponse{Error: err.Error()})
		return
	}
	uci := strings.ToLower(req.From+req.To) + strings.ToLower(req.Promo)
	if !hasLegalUCI(pos, uci) || uci != step.Move {
		writeJSON(w, http.StatusOK, lessonResponse{OK: true, StepIndex: req.StepIndex})
		return
	}
	next := req.StepIndex + 1
	writeJSON(w, http.StatusOK, lessonResponse{
		OK: true, StepIndex: next, Completed: next >= len(lesson.Steps),
		NarrationTR: step.NarrationTR,
	})
}

// handleLessonHint reveals only the origin square until the learner has made
// an attempt; the full arrow is a reward for trying, not a free solution.
func handleLessonHint(w http.ResponseWriter, r *http.Request) {
	var req lessonRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, lessonResponse{Error: "invalid JSON"})
		return
	}
	lesson, ok := lessonsByID[req.LessonID]
	if !ok || req.StepIndex < 0 || req.StepIndex >= len(lesson.Steps) {
		writeJSON(w, http.StatusBadRequest, lessonResponse{Error: "invalid lesson step"})
		return
	}
	move := lesson.Steps[req.StepIndex].Move
	resp := lessonResponse{OK: true, HintFrom: move[:2], HintTo: move[2:4], NarrationTR: lesson.Steps[req.StepIndex].Hint}
	if !req.Attempted {
		resp.HintTo = ""
	}
	writeJSON(w, http.StatusOK, resp)
}

var errLessonNotFound = errors.New("lesson not found")
