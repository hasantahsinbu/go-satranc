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
	OK         bool                  `json:"ok"`
	Error      string                `json:"error,omitempty"`
	ID         string                `json:"id,omitempty"`
	Share      string                `json:"shareToken,omitempty"`
	ShareAlias string                `json:"share,omitempty"`
	Studies    []storage.StudyRecord `json:"studies,omitempty"`
	Shared     *SharedStudyDTO       `json:"study,omitempty"`
	Record     *storage.StudyRecord  `json:"studyRecord,omitempty"`
}

const (
	maxStudyChapters      = 100
	maxStudyNodes         = 2000
	maxStudyDepth         = 64
	maxStudySANLength     = 12
	maxStudyCommentLength = 4000
	maxStudyArrows        = 16
	maxStudyHighlights    = 16
	maxStudyPayloadChars  = 10000
)

var (
	studyCommentRE   = regexp.MustCompile(`\{[^}]*\}`)
	studyVariationRE = regexp.MustCompile(`\([^()]*\)`)
	studySquareRE    = regexp.MustCompile(`^[a-h][1-8]$`)
	studyArrowColors = map[string]bool{
		"": true, "green": true, "red": true, "blue": true,
		"yellow": true, "orange": true, "purple": true, "grey": true, "gray": true,
	}
)

// studyMainLine strips comments and variations so the tested PGN parser can
// validate the main line; the original text is stored verbatim for round trips.
func studyMainLine(pgn string) string {
	line := studyCommentRE.ReplaceAllString(pgn, " ")
	line = studyVariationRE.ReplaceAllString(line, " ")
	return line
}

func normalizeStudySAN(san string) string {
	san = strings.TrimSpace(san)
	if idx := strings.IndexAny(san, "! ?"); idx >= 0 {
		san = san[:idx]
	}
	san = strings.TrimRight(san, "+#")
	san = strings.ReplaceAll(san, "0-0-0", "O-O-O")
	san = strings.ReplaceAll(san, "0-0", "O-O")
	return san
}

func studySANMove(pos *chess.Position, san string) (chess.Move, bool) {
	want := normalizeStudySAN(san)
	for _, mv := range chess.GenerateLegalMoves(pos) {
		if normalizeStudySAN(chess.MoveToSAN(pos, mv)) == want {
			return mv, true
		}
	}
	return chess.Move{}, false
}

func validateStudyArrow(arrow storage.StudyArrow) bool {
	if !studySquareRE.MatchString(arrow.From) || !studySquareRE.MatchString(arrow.To) {
		return false
	}
	return studyArrowColors[strings.ToLower(arrow.Color)]
}

func validateTreeNode(node *chess.TreeNode, pos chess.Position, depth int, count *int, payload *int) error {
	if node == nil {
		return nil
	}
	if depth > maxStudyDepth {
		return errStudyChapterDepth
	}
	*count = *count + 1
	if *count > maxStudyNodes {
		return errStudyChapterNodes
	}
	if len(node.SAN) == 0 || len(node.SAN) > maxStudySANLength {
		return errStudyChapterSAN
	}
	if len(node.Comment) > maxStudyCommentLength {
		return errStudyChapterComment
	}
	if len(node.Arrows) > maxStudyArrows {
		return errStudyChapterArrows
	}
	if len(node.Highlights) > maxStudyHighlights {
		return errStudyChapterHighlights
	}
	*payload += len(node.SAN) + len(node.Comment)
	for _, arrow := range node.Arrows {
		if !studySquareRE.MatchString(arrow.From) || !studySquareRE.MatchString(arrow.To) {
			return errStudyChapterArrows
		}
		if !studyArrowColors[strings.ToLower(arrow.Color)] {
			return errStudyChapterArrows
		}
		*payload += len(arrow.From) + len(arrow.To) + len(arrow.Color)
	}
	for _, sq := range node.Highlights {
		if !studySquareRE.MatchString(sq) {
			return errStudyChapterHighlights
		}
		*payload += len(sq)
	}
	if *payload > maxStudyPayloadChars {
		return errStudyChapterPayload
	}
	mv, ok := studySANMove(&pos, node.SAN)
	if !ok {
		return errStudyChapterSAN
	}
	next := pos.Clone()
	chess.MakeMove(&next, mv)
	for _, child := range node.Variations {
		if err := validateTreeNode(child, next, depth+1, count, payload); err != nil {
			return err
		}
	}
	// Side variations are encoded as parenthesised alternatives by the PGN
	// codec (played from the position before this node), while the visual tree
	// editor can attach a branch continuation after this node. Accept either
	// interpretation, but only when the whole subtree is legal from that base.
	for _, child := range node.SideVariations {
		savedCount, savedPayload := *count, *payload
		errAfter := validateTreeNode(child, next, depth+1, count, payload)
		if errAfter == nil {
			continue
		}
		*count, *payload = savedCount, savedPayload
		errBefore := validateTreeNode(child, pos, depth+1, count, payload)
		if errBefore != nil {
			if errAfter != nil {
				return errAfter
			}
			return errBefore
		}
	}
	return nil
}

func studyStartPosition(chapter storage.StudyChapter) (chess.Position, string, error) {
	if strings.TrimSpace(chapter.StartFEN) == "" {
		pos := chess.NewGame()
		return pos, string(chess.VariantStandard), nil
	}
	if err := chess.ValidateFEN(chapter.StartFEN); err != nil {
		return chess.Position{}, "", errStudyChapterFEN
	}
	pos, err := chess.FromFEN(chapter.StartFEN)
	if err != nil {
		return chess.Position{}, "", errStudyChapterFEN
	}
	variant := chess.NormalizeVariant(pos.Variant)
	if variant == "" {
		variant = string(chess.VariantStandard)
	}
	return pos, variant, nil
}

func validateStudyChapter(chapter storage.StudyChapter) error {
	_, err := normalizeStudyChapter(chapter)
	return err
}

func normalizeStudyChapter(chapter storage.StudyChapter) (storage.StudyChapter, error) {
	name := strings.TrimSpace(chapter.Name)
	if name == "" {
		return chapter, errStudyChapterName
	}
	chapter.Name = name
	if strings.TrimSpace(chapter.PGN) == "" && len(chapter.Tree) == 0 && strings.TrimSpace(chapter.StartFEN) == "" {
		return chapter, errStudyChapterEmpty
	}
	start, variant, err := studyStartPosition(chapter)
	if err != nil {
		return chapter, err
	}
	payload := len(chapter.Name) + len(chapter.PGN) + len(chapter.StartFEN)
	for _, nag := range chapter.NAGs {
		payload += len(nag)
	}
	for _, comment := range chapter.Comments {
		payload += len(comment)
	}
	for _, arrow := range chapter.Arrows {
		payload += len(arrow.From) + len(arrow.To) + len(arrow.Color)
	}
	for _, sq := range chapter.Highlights {
		payload += len(sq)
	}
	if strings.TrimSpace(chapter.PGN) != "" {
		if _, err := chess.ParsePGN(studyMainLine(chapter.PGN)); err != nil {
			return chapter, errStudyChapterPGN
		}
		info, tree := chess.ParsePGNTree(chapter.PGN)
		if chapter.StartFEN == "" && strings.TrimSpace(info.FEN) != "" {
			chapter.StartFEN = strings.TrimSpace(info.FEN)
			start, variant, err = studyStartPosition(chapter)
			if err != nil {
				return chapter, err
			}
		}
		if variant == string(chess.VariantStandard) && info.Variant != "" {
			variant = chess.NormalizeVariant(info.Variant)
			if variant != string(chess.VariantStandard) {
				start.Variant = variant
				start.Hash = start.ComputeHash()
			}
		}
		if len(chapter.Tree) == 0 {
			chapter.Tree = tree
		}
	}
	if len(chapter.Tree) > 0 {
		count, chars := 0, 0
		for _, node := range chapter.Tree {
			if err := validateTreeNode(node, start, 0, &count, &chars); err != nil {
				return chapter, err
			}
		}
		chess.AssignNodeIDs(chapter.Tree, "", 0)
		if chars+payload > maxStudyPayloadChars {
			return chapter, errStudyChapterPayload
		}
		if strings.TrimSpace(chapter.PGN) == "" {
			info := chess.PGNInfo{Result: "*"}
			if variant != string(chess.VariantStandard) {
				info.Variant = variant
				info.FEN = chapter.StartFEN
			}
			chapter.PGN = chess.ExportPGNTree(info, chapter.Tree)
		}
	}
	for _, arrow := range chapter.Arrows {
		if !validateStudyArrow(arrow) {
			return chapter, errStudyChapterArrows
		}
	}
	if len(chapter.Arrows) > maxStudyArrows {
		return chapter, errStudyChapterArrows
	}
	if len(chapter.Highlights) > maxStudyHighlights {
		return chapter, errStudyChapterHighlights
	}
	for _, sq := range chapter.Highlights {
		if !studySquareRE.MatchString(sq) {
			return chapter, errStudyChapterHighlights
		}
	}
	if len(chapter.PGN)+len(chapter.StartFEN)+payload > maxStudyPayloadChars {
		return chapter, errStudyChapterPayload
	}
	return chapter, nil
}

var (
	errStudyChapterName       = &studyError{"chapter name required"}
	errStudyChapterPGN        = &studyError{"invalid chapter PGN"}
	errStudyChapterFEN        = &studyError{"invalid chapter FEN"}
	errStudyChapterEmpty      = &studyError{"chapter requires a PGN, tree or start FEN"}
	errStudyChapterSAN        = &studyError{"illegal or oversized chapter SAN"}
	errStudyChapterDepth      = &studyError{"chapter tree is too deep"}
	errStudyChapterNodes      = &studyError{"chapter tree has too many nodes"}
	errStudyChapterComment    = &studyError{"chapter comment is too long"}
	errStudyChapterArrows     = &studyError{"invalid or too many arrows"}
	errStudyChapterHighlights = &studyError{"invalid or too many highlights"}
	errStudyChapterPayload    = &studyError{"chapter payload is too large"}
)

type studyError struct{ msg string }

func (e *studyError) Error() string { return e.msg }

func studySummary(record storage.StudyRecord) storage.StudyRecord {
	summaries := make([]storage.StudyChapterSummary, 0, len(record.Chapters))
	var countNodes func(nodes []*chess.TreeNode) int
	countNodes = func(nodes []*chess.TreeNode) int {
		count := 0
		for _, node := range nodes {
			if node == nil {
				continue
			}
			count++
			count += countNodes(node.Variations)
			count += countNodes(node.SideVariations)
		}
		return count
	}
	cloned := make([]storage.StudyChapter, len(record.Chapters))
	copy(cloned, record.Chapters)
	for i, chapter := range record.Chapters {
		summaries = append(summaries, storage.StudyChapterSummary{
			ID: chapter.ID, Name: chapter.Name, PGN: chapter.PGN, StartFEN: chapter.StartFEN,
			NodeCount: countNodes(chapter.Tree), NAGs: chapter.NAGs, Comments: chapter.Comments,
			Arrows: chapter.Arrows, Highlights: chapter.Highlights,
		})
		cloned[i].Tree = nil
	}
	out := record
	out.Chapters = cloned
	out.ChapterCount = len(cloned)
	out.ChapterSummaries = summaries
	return out
}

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
	if len(req.Chapters) > maxStudyChapters {
		writeJSON(w, http.StatusBadRequest, StudyResponse{Error: "too many chapters"})
		return
	}
	chapters := make([]storage.StudyChapter, 0, len(req.Chapters))
	for _, chapter := range req.Chapters {
		normalized, err := normalizeStudyChapter(chapter)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, StudyResponse{Error: err.Error()})
			return
		}
		chapters = append(chapters, normalized)
	}
	owner := repertoireOwner(r, mgr, req.SessionToken)
	now := time.Now().UTC()
	study := storage.StudyRecord{
		ID: req.ID, OwnerID: owner, Name: strings.TrimSpace(req.Name),
		Chapters: chapters, CreatedAt: now, UpdatedAt: now,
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
	records, err := store.ListStudies(repertoireOwner(r, mgr, r.URL.Query().Get("sessionToken")))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, StudyResponse{Error: "storage error"})
		return
	}
	sort.Slice(records, func(i, j int) bool { return records[i].ID < records[j].ID })
	for i := range records {
		records[i] = studySummary(records[i])
	}
	writeJSON(w, http.StatusOK, StudyResponse{OK: true, Studies: records})
}

func handleStudyGet(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	store := mgr.Store()
	if store == nil {
		writeJSON(w, http.StatusServiceUnavailable, StudyResponse{Error: "storage unavailable"})
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, StudyResponse{Error: "id required"})
		return
	}
	study, found, err := store.GetStudy(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, StudyResponse{Error: "storage error"})
		return
	}
	if !found {
		writeJSON(w, http.StatusNotFound, StudyResponse{Error: "study not found"})
		return
	}
	if study.OwnerID != repertoireOwner(r, mgr, r.URL.Query().Get("sessionToken")) {
		writeJSON(w, http.StatusForbidden, StudyResponse{Error: "not your study"})
		return
	}
	writeJSON(w, http.StatusOK, StudyResponse{OK: true, ID: study.ID, Record: &study})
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
	writeJSON(w, http.StatusOK, StudyResponse{OK: true, ID: study.ID, Share: study.ShareToken, ShareAlias: study.ShareToken})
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
	if !found {
		writeJSON(w, http.StatusNotFound, StudyResponse{Error: "study not found"})
		return
	}
	if study.OwnerID != repertoireOwner(r, mgr, req.SessionToken) {
		writeJSON(w, http.StatusForbidden, StudyResponse{Error: "not your study"})
		return
	}
	if err := store.DeleteStudy(req.ID); err != nil {
		writeJSON(w, http.StatusInternalServerError, StudyResponse{Error: "storage error"})
		return
	}
	writeJSON(w, http.StatusOK, StudyResponse{OK: true})
}
