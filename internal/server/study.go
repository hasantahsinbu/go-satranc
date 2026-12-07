package server

import (
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/realtime"
	"go-satranc/internal/storage"
)

type StudyRequest struct {
	ID           string                 `json:"id"`
	Name         string                 `json:"name"`
	Chapters     []storage.StudyChapter `json:"chapters"`
	SessionToken string                 `json:"sessionToken,omitempty"`
}

// SharedStudyDTO deliberately omits the owner id and private share token: a
// read-only link must never hand the bearer write access.
type SharedStudyDTO struct {
	ID       string                 `json:"id"`
	Name     string                 `json:"name"`
	Chapters []storage.StudyChapter `json:"chapters"`
	ReadOnly bool                   `json:"readOnly"`
}

type StudyResponse struct {
	OK      bool                  `json:"ok"`
	Error   string                `json:"error,omitempty"`
	ID      string                `json:"id,omitempty"`
	Share   string                `json:"shareToken,omitempty"`
	Studies []storage.StudyRecord `json:"studies,omitempty"`
	Shared  *SharedStudyDTO       `json:"study,omitempty"`
}

var (
	studyCommentRE   = regexp.MustCompile(`\{[^}]*\}`)
	studyVariationRE = regexp.MustCompile(`\([^()]*\)`)
)

// studyMainLine strips comments and variations so the tested PGN parser can
// validate the main line; the original text is stored verbatim for round trips.
func studyMainLine(pgn string) string {
	line := studyCommentRE.ReplaceAllString(pgn, " ")
	line = studyVariationRE.ReplaceAllString(line, " ")
	return line
}

func validateStudyChapter(chapter storage.StudyChapter) error {
	if strings.TrimSpace(chapter.Name) == "" {
		return errStudyChapterName
	}
	if strings.TrimSpace(chapter.PGN) != "" {
		if _, err := chess.ParsePGN(studyMainLine(chapter.PGN)); err != nil {
			return errStudyChapterPGN
		}
	}
	return nil
}

var (
	errStudyChapterName = &studyError{"chapter name required"}
	errStudyChapterPGN  = &studyError{"invalid chapter PGN"}
)

type studyError struct{ msg string }

func (e *studyError) Error() string { return e.msg }

func handleStudySave(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	store := mgr.Store()
	if store == nil {
		writeJSON(w, http.StatusServiceUnavailable, StudyResponse{Error: "storage unavailable"})
		return
	}
	var req StudyRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, StudyResponse{Error: "invalid JSON"})
		return
	}
	if len(req.Chapters) == 0 {
		writeJSON(w, http.StatusBadRequest, StudyResponse{Error: "at least one chapter required"})
		return
	}
	for _, chapter := range req.Chapters {
		if err := validateStudyChapter(chapter); err != nil {
			writeJSON(w, http.StatusBadRequest, StudyResponse{Error: err.Error()})
			return
		}
	}
	owner := repertoireOwner(r, mgr, req.SessionToken)
	now := time.Now().UTC()
	study := storage.StudyRecord{
		ID: req.ID, OwnerID: owner, Name: strings.TrimSpace(req.Name),
		Chapters: req.Chapters, CreatedAt: now, UpdatedAt: now,
	}
	if study.Name == "" {
		study.Name = "Çalışma"
	}
	if study.ID == "" {
		study.ID = realtime.RoomID()
	} else {
		existing, found, err := store.GetStudy(study.ID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, StudyResponse{Error: "storage error"})
			return
		}
		if !found || existing.OwnerID != owner {
			writeJSON(w, http.StatusForbidden, StudyResponse{Error: "not your study"})
			return
		}
		study.ShareToken = existing.ShareToken
		study.CreatedAt = existing.CreatedAt
	}
	if err := store.PutStudy(study); err != nil {
		writeJSON(w, http.StatusInternalServerError, StudyResponse{Error: "storage error"})
		return
	}
	writeJSON(w, http.StatusOK, StudyResponse{OK: true, ID: study.ID})
}

func handleStudyList(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	store := mgr.Store()
	if store == nil {
		writeJSON(w, http.StatusServiceUnavailable, StudyResponse{Error: "storage unavailable"})
		return
	}
	records, err := store.ListStudies(repertoireOwner(r, mgr, ""))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, StudyResponse{Error: "storage error"})
		return
	}
	sort.Slice(records, func(i, j int) bool { return records[i].ID < records[j].ID })
	writeJSON(w, http.StatusOK, StudyResponse{OK: true, Studies: records})
}

func handleStudyShare(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	store := mgr.Store()
	if store == nil {
		writeJSON(w, http.StatusServiceUnavailable, StudyResponse{Error: "storage unavailable"})
		return
	}
	var req StudyRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, StudyResponse{Error: "invalid JSON"})
		return
	}
	study, found, err := store.GetStudy(req.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, StudyResponse{Error: "storage error"})
		return
	}
	if !found || study.OwnerID != repertoireOwner(r, mgr, req.SessionToken) {
		writeJSON(w, http.StatusForbidden, StudyResponse{Error: "not your study"})
		return
	}
	if study.ShareToken == "" {
		study.ShareToken = realtime.RoomID() + realtime.RoomID()
		study.UpdatedAt = time.Now().UTC()
		if err := store.PutStudy(study); err != nil {
			writeJSON(w, http.StatusInternalServerError, StudyResponse{Error: "storage error"})
			return
		}
	}
	writeJSON(w, http.StatusOK, StudyResponse{OK: true, ID: study.ID, Share: study.ShareToken})
}

func handleStudyShared(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	store := mgr.Store()
	if store == nil {
		writeJSON(w, http.StatusServiceUnavailable, StudyResponse{Error: "storage unavailable"})
		return
	}
	study, found, err := store.FindStudyByShareToken(r.URL.Query().Get("token"))
	if err != nil || !found {
		writeJSON(w, http.StatusNotFound, StudyResponse{Error: "study not found"})
		return
	}
	shared := &SharedStudyDTO{ID: study.ID, Name: study.Name, Chapters: study.Chapters, ReadOnly: true}
	writeJSON(w, http.StatusOK, StudyResponse{OK: true, Shared: shared})
}

func handleStudyDelete(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	store := mgr.Store()
	if store == nil {
		writeJSON(w, http.StatusServiceUnavailable, StudyResponse{Error: "storage unavailable"})
		return
	}
	var req StudyRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, StudyResponse{Error: "invalid JSON"})
		return
	}
	study, found, err := store.GetStudy(req.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, StudyResponse{Error: "storage error"})
		return
	}
	if !found || study.OwnerID != repertoireOwner(r, mgr, req.SessionToken) {
		writeJSON(w, http.StatusForbidden, StudyResponse{Error: "not your study"})
		return
	}
	if err := store.DeleteStudy(req.ID); err != nil {
		writeJSON(w, http.StatusInternalServerError, StudyResponse{Error: "storage error"})
		return
	}
	writeJSON(w, http.StatusOK, StudyResponse{OK: true})
}
