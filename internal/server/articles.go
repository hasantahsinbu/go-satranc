package server

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

// V40-16: structured-content sanitizer. No raw HTML reaches storage or the
// DOM. Text is plain; diagrams carry validated FEN/PGN strings only.
var (
	htmlTagRE      = regexp.MustCompile(`<[^>]*>`)
	dangerousURLRE = regexp.MustCompile(`(?i)(javascript|data|vbscript):`)
	articleIDRE    = regexp.MustCompile(`^[\pL0-9 _-]{3,80}$`)
)

const maxArticleBlocks = 128

func sanitizeText(s string) string {
	s = htmlTagRE.ReplaceAllString(s, "")
	s = dangerousURLRE.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
}

// SanitizeArticleBlocks rejects unknown block types and strips HTML from
// every text-bearing field. A diagram block must have a valid FEN.
func SanitizeArticleBlocks(blocks []storage.ContentBlock) ([]storage.ContentBlock, error) {
	if len(blocks) == 0 || len(blocks) > maxArticleBlocks {
		return nil, ErrArticleInvalid
	}
	out := make([]storage.ContentBlock, 0, len(blocks))
	for _, block := range blocks {
		clean := storage.ContentBlock{Type: strings.ToLower(strings.TrimSpace(block.Type))}
		switch clean.Type {
		case "paragraph", "heading":
			clean.Text = sanitizeText(block.Text)
			if clean.Text == "" {
				return nil, ErrArticleInvalid
			}
		case "fen", "pgn":
			clean.Text = sanitizeText(block.Text)
			clean.Caption = sanitizeText(block.Caption)
			if clean.Type == "fen" {
				if err := chess.ValidateFEN(block.FEN); err != nil {
					return nil, err
				}
				clean.FEN = block.FEN
			} else {
				clean.PGN = sanitizeText(block.PGN)
				if clean.PGN == "" {
					return nil, ErrArticleInvalid
				}
			}
		default:
			return nil, ErrArticleInvalid
		}
		out = append(out, clean)
	}
	return out, nil
}

var (
	ErrArticleInvalid  = &articleError{"invalid article"}
	ErrArticleReadOnly = &articleError{"article is read-only"}
)

type articleError struct{ message string }

func (e *articleError) Error() string { return e.message }

type articleRequest struct {
	ID           string                 `json:"id,omitempty"`
	Title        string                 `json:"title"`
	Summary      string                 `json:"summary"`
	Category     string                 `json:"category"`
	Tags         []string               `json:"tags"`
	Blocks       []storage.ContentBlock `json:"blocks"`
	Status       string                 `json:"status"`
	Comment      string                 `json:"comment,omitempty"`
	SessionToken string                 `json:"sessionToken,omitempty"`
	ActorID      string                 `json:"actorId,omitempty"`
}

type articleResponse struct {
	OK       bool                     `json:"ok"`
	Error    string                   `json:"error,omitempty"`
	Article  *storage.Article         `json:"article,omitempty"`
	Articles []storage.Article        `json:"articles,omitempty"`
	Comments []storage.ArticleComment `json:"comments,omitempty"`
}

// ArticleComment is a moderated comment on an article. Pending comments are
// visible only to the article owner (the moderator).
type storageArticleCommentAlias = storage.ArticleComment

func articleOwner(r *http.Request, mgr *Manager, explicit string) string {
	token := strings.TrimSpace(explicit)
	if token == "" {
		if cookie, err := r.Cookie(sessionCookieName); err == nil {
			token = cookie.Value
		}
	}
	return IdentityFromToken(mgr.Sessions(), token)
}

func handleArticleCreate(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req articleRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, articleResponse{Error: "invalid JSON"})
		return
	}
	owner := articleOwner(r, mgr, req.SessionToken)
	if owner == "" {
		writeJSON(w, http.StatusForbidden, articleResponse{Error: "authentication required"})
		return
	}
	blocks, err := SanitizeArticleBlocks(req.Blocks)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, articleResponse{Error: err.Error()})
		return
	}
	title := sanitizeText(req.Title)
	if len(title) < 4 || len(title) > 120 {
		writeJSON(w, http.StatusBadRequest, articleResponse{Error: "invalid title"})
		return
	}
	status := req.Status
	if status != "published" {
		status = "draft"
	}
	sum := sha256.Sum256([]byte(owner + "\x00" + title))
	record := storage.Article{
		ID: "ar-" + hex.EncodeToString(sum[:])[:16], OwnerID: owner, Title: title,
		Summary: sanitizeText(req.Summary), Category: sanitizeText(req.Category),
		Tags: normalizeTags(req.Tags), Blocks: blocks, Status: status,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if mgr.Store() == nil {
		writeJSON(w, http.StatusServiceUnavailable, articleResponse{Error: "storage unavailable"})
		return
	}
	if err := mgr.Store().PutArticle(record); err != nil {
		writeJSON(w, http.StatusInternalServerError, articleResponse{Error: err.Error()})
		return
	}
	Audit(owner, "article.create", map[string]any{"articleId": record.ID})
	writeJSON(w, http.StatusOK, articleResponse{OK: true, Article: &record})
}

func handleArticleList(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	all := []storage.Article{}
	if mgr.Store() != nil {
		all, _ = mgr.Store().ListArticles()
	}
	category := strings.TrimSpace(r.URL.Query().Get("category"))
	tag := strings.TrimSpace(r.URL.Query().Get("tag"))
	bookmarkOf := strings.TrimSpace(r.URL.Query().Get("bookmarksOf"))
	out := []storage.Article{}
	for _, article := range all {
		if article.Status != "published" && articleOwner(r, mgr, "") != article.OwnerID {
			continue
		}
		if category != "" && article.Category != category {
			continue
		}
		if tag != "" && !containsTag(article.Tags, tag) {
			continue
		}
		if bookmarkOf != "" && (mgr.Store() == nil || !mgr.Store().HasArticleReaction(article.ID, bookmarkOf, "bookmark")) {
			continue
		}
		out = append(out, article)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	writeJSON(w, http.StatusOK, articleResponse{OK: true, Articles: out})
}

func handleArticleGet(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if mgr.Store() == nil {
		writeJSON(w, http.StatusServiceUnavailable, articleResponse{Error: "storage unavailable"})
		return
	}
	article, found, _ := mgr.Store().GetArticle(id)
	if !found || (article.Status != "published" && articleOwner(r, mgr, "") != article.OwnerID) {
		writeJSON(w, http.StatusNotFound, articleResponse{Error: "article not found"})
		return
	}
	writeJSON(w, http.StatusOK, articleResponse{OK: true, Article: &article})
}

func handleArticleUpdate(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req articleRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, articleResponse{Error: "invalid JSON"})
		return
	}
	owner := articleOwner(r, mgr, req.SessionToken)
	if owner == "" {
		writeJSON(w, http.StatusForbidden, articleResponse{Error: "authentication required"})
		return
	}
	if mgr.Store() == nil {
		writeJSON(w, http.StatusServiceUnavailable, articleResponse{Error: "storage unavailable"})
		return
	}
	article, found, _ := mgr.Store().GetArticle(req.ID)
	if !found {
		writeJSON(w, http.StatusNotFound, articleResponse{Error: "article not found"})
		return
	}
	if article.OwnerID != owner {
		writeJSON(w, http.StatusForbidden, articleResponse{Error: ErrArticleReadOnly.Error()})
		return
	}
	blocks, err := SanitizeArticleBlocks(req.Blocks)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, articleResponse{Error: err.Error()})
		return
	}
	article.Title = sanitizeText(req.Title)
	article.Summary = sanitizeText(req.Summary)
	article.Category = sanitizeText(req.Category)
	article.Tags = normalizeTags(req.Tags)
	article.Blocks = blocks
	if req.Status == "published" || req.Status == "draft" {
		article.Status = req.Status
	}
	article.UpdatedAt = time.Now().UTC()
	if err := mgr.Store().PutArticle(article); err != nil {
		writeJSON(w, http.StatusInternalServerError, articleResponse{Error: err.Error()})
		return
	}
	Audit(owner, "article.update", map[string]any{"articleId": article.ID})
	writeJSON(w, http.StatusOK, articleResponse{OK: true, Article: &article})
}

func handleArticleDelete(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req articleRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, articleResponse{Error: "invalid JSON"})
		return
	}
	owner := articleOwner(r, mgr, req.SessionToken)
	article, found, _ := mgr.Store().GetArticle(req.ID)
	if !found || owner == "" || article.OwnerID != owner {
		writeJSON(w, http.StatusForbidden, articleResponse{Error: ErrArticleReadOnly.Error()})
		return
	}
	if err := mgr.Store().DeleteArticle(article.ID); err != nil {
		writeJSON(w, http.StatusInternalServerError, articleResponse{Error: err.Error()})
		return
	}
	Audit(owner, "article.delete", map[string]any{"articleId": article.ID})
	writeJSON(w, http.StatusOK, articleResponse{OK: true})
}

// V40-18: bookmarks, upvotes and comments. All reactions are identity-scoped
// and deduplicated; comments enter a pending queue for owner moderation.
func handleArticleReact(w http.ResponseWriter, r *http.Request, mgr *Manager, kind string) {
	var req articleRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, articleResponse{Error: "invalid JSON"})
		return
	}
	owner := articleOwner(r, mgr, req.SessionToken)
	if owner == "" {
		writeJSON(w, http.StatusForbidden, articleResponse{Error: "authentication required"})
		return
	}
	if mgr.Store() == nil {
		writeJSON(w, http.StatusServiceUnavailable, articleResponse{Error: "storage unavailable"})
		return
	}
	if _, found, _ := mgr.Store().GetArticle(req.ID); !found {
		writeJSON(w, http.StatusNotFound, articleResponse{Error: "article not found"})
		return
	}
	switch kind {
	case "bookmark":
		if err := mgr.Store().PutArticleReaction(storage.ArticleReaction{ArticleID: req.ID, UserID: owner, Kind: "bookmark", At: time.Now().UTC()}); err != nil {
			writeJSON(w, http.StatusInternalServerError, articleResponse{Error: err.Error()})
			return
		}
	case "unbookmark":
		if err := mgr.Store().DeleteArticleReaction(req.ID, owner, "bookmark"); err != nil {
			writeJSON(w, http.StatusInternalServerError, articleResponse{Error: err.Error()})
			return
		}
	case "upvote":
		if err := mgr.Store().PutArticleReaction(storage.ArticleReaction{ArticleID: req.ID, UserID: owner, Kind: "upvote", At: time.Now().UTC()}); err != nil {
			writeJSON(w, http.StatusInternalServerError, articleResponse{Error: err.Error()})
			return
		}
	case "comment":
		text := sanitizeText(req.Comment)
		if text == "" || len(text) > 2000 {
			writeJSON(w, http.StatusBadRequest, articleResponse{Error: "invalid comment"})
			return
		}
		if err := mgr.Store().PutArticleComment(storage.ArticleComment{
			ID:        "co-" + hex.EncodeToString(sha256.New().Sum([]byte(owner + req.ID + text)))[:12],
			ArticleID: req.ID, AuthorID: owner, Text: text, Status: "pending", CreatedAt: time.Now().UTC(),
		}); err != nil {
			writeJSON(w, http.StatusInternalServerError, articleResponse{Error: err.Error()})
			return
		}
	}
	writeJSON(w, http.StatusOK, articleResponse{OK: true})
}

func handleArticleComments(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	viewer := articleOwner(r, mgr, "")
	all, _ := mgr.Store().ListArticleComments(id)
	visible := []storage.ArticleComment{}
	article, found, _ := mgr.Store().GetArticle(id)
	isOwner := found && article.OwnerID == viewer && viewer != ""
	for _, comment := range all {
		if comment.Status == "approved" || isOwner {
			visible = append(visible, comment)
		}
	}
	writeJSON(w, http.StatusOK, articleResponse{OK: true, Comments: visible})
}

func handleArticleModerate(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req struct {
		CommentID    string `json:"commentId"`
		Decision     string `json:"decision"`
		SessionToken string `json:"sessionToken,omitempty"`
	}
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, articleResponse{Error: "invalid JSON"})
		return
	}
	owner := articleOwner(r, mgr, req.SessionToken)
	comment, found, _ := mgr.Store().GetArticleComment(req.CommentID)
	article, articleFound, _ := mgr.Store().GetArticle(comment.ArticleID)
	if !found || !articleFound || owner == "" || article.OwnerID != owner {
		writeJSON(w, http.StatusForbidden, articleResponse{Error: ErrArticleReadOnly.Error()})
		return
	}
	if req.Decision != "approve" && req.Decision != "reject" {
		writeJSON(w, http.StatusBadRequest, articleResponse{Error: "invalid decision"})
		return
	}
	comment.Status = "rejected"
	if req.Decision == "approve" {
		comment.Status = "approved"
	}
	if err := mgr.Store().PutArticleComment(comment); err != nil {
		writeJSON(w, http.StatusInternalServerError, articleResponse{Error: err.Error()})
		return
	}
	Audit(owner, "article.comment.moderated", map[string]any{"commentId": req.CommentID, "decision": req.Decision})
	writeJSON(w, http.StatusOK, articleResponse{OK: true})
}

func handleArticleModerationQueue(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	owner := articleOwner(r, mgr, "")
	if owner == "" {
		writeJSON(w, http.StatusForbidden, articleResponse{Error: "authentication required"})
		return
	}
	all, _ := mgr.Store().ListArticles()
	pending := []storage.ArticleComment{}
	for _, article := range all {
		if article.OwnerID != owner {
			continue
		}
		comments, _ := mgr.Store().ListArticleComments(article.ID)
		for _, comment := range comments {
			if comment.Status == "pending" {
				pending = append(pending, comment)
			}
		}
	}
	writeJSON(w, http.StatusOK, articleResponse{OK: true, Comments: pending})
}
