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
		writeJSON(w, http.StatusForbidden, articleResponse{Error: "Bu işlem için giriş yapılmalı"})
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

// starterArticles are built-in Turkish chess guides shipped with the
// server so the article list is useful on the very first visit, before any
// user has published. They are read-only (owner "go-satranc") and are
// merged into list/get responses only when no stored article reuses their
// id.
func starterArticles() []storage.Article {
	created := time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)
	para := func(text string) storage.ContentBlock { return storage.ContentBlock{Type: "paragraph", Text: text} }
	head := func(text string) storage.ContentBlock { return storage.ContentBlock{Type: "heading", Text: text} }
	return []storage.Article{
		{
			ID: "baslangic-acilis-ilkeleri", OwnerID: "go-satranc",
			Title:    "Satrançta Açılış İlkeleri: İlk Hamlelerde Üç Kural",
			Summary:  "Merkezi kontrol edin, taşlarınızı geliştirin ve şahınızı güvende tutun. İlk beş hamlede oyunu kazandıran alışkanlıklar.",
			Category: "Açılış", Tags: []string{"başlangıç", "açılış"},
			Blocks: []storage.ContentBlock{
				head("Neden ilk hamleler önemlidir?"),
				para("Açılış, oyunun geri kalanının sahnesidir. Ezbere uzun varyantlar öğrenmek yerine üç basit ilkeyi uygulamak, her pozisyonda size yol gösterir: merkez karelerini (d4, e4, d5, e5) piyonlarla tutun, at ve fillerinizi geliştirin ve şahınızı rok ile köşeye hazırlayın."),
				head("1. Merkezi piyonlarla tutun"),
				para("1.e4 veya 1.d4 gibi merkezden açılan hamleler hem alan kazandırır hem de fil ve vezirinizin yollarını açar. Piyonu iki kare sürmek temposu kaybetmeden gelişim sağlar."),
				head("2. Taşları geliştirin, erken vezir çıkarmayın"),
				para("Atları önce merkeze yakın karelere (f3, c3, f6, c6) geliştirin. Veziri erken çıkarmak rakibin tempolu ataklarına davetiye çıkarır; vezir genellikle gelişim tamamlandıktan sonra en güçlüdür."),
				para("3. Erken rok atın. Şahınızı merkezde bırakmak, özellikle açık hatlarda karşı taktiklere açık kapı bırakır. Rok, aynı zamanda kalenizi köşeden merkeze getirir."),
				{Type: "fen", FEN: "rnbqkbnr/pppppppp/8/8/4P3/8/PPPP1PPP/RNBQKBNR b KQkq - 0 1", Caption: "1.e4: merkez piyonu, gelişim yolları açık."},
				head("Özet"),
				para("Merkez, gelişim, güvenlik. Bu üç ilkeyi ilk beş hamlenizde uyguladığınızda açılışınız, uzun ezberlerden daha dayanıklı olacaktır."),
			},
			Status: "published", CreatedAt: created, UpdatedAt: created,
		},
		{
			ID: "baslangic-taktik-catala-acmaz", OwnerID: "go-satranc",
			Title:    "Çatal ve Açmaz: En Temel İki Taktik Motif",
			Summary:  "Bir taşla iki hedefe birden saldırmak (çatal) ve rakibin taşını şahına mıhlamak (açmaz): oyun kazandıran iki temel fikir.",
			Category: "Taktik", Tags: []string{"taktik", "çatal", "açmaz"},
			Blocks: []storage.ContentBlock{
				head("Çatal nedir?"),
				para("Çatal, bir taşın aynı anda iki (veya daha fazla) rakibe saldırmasıdır. En sık atlarla yapılır çünkü atın L biçimindeki hamlesi uzak hedeflere sıçrayabilir. Şaha çatal atıldığında kral kaçmak zorundadır; at dönerken ikinci hedefi de alır."),
				{Type: "fen", FEN: "3q3k/8/3N4/8/8/8/8/6K1 w - - 0 1", Caption: "At d6'dan f7'ye: şah h8'de ve vezir d8'de aynı anda tehdit altında."},
				head("Açmaz nedir?"),
				para("Açmaz, bir taşın arkasındaki daha değerli bir taşın (genellikle şahın) korumasına kaldığı için kımıldayamadığı durumdur. Açmaz edilmiş taşa saldırmak güvenlidir: savunan taş, şahı tehlikeye atmamak için onu koruyamaz. Açmazdaki taşa bir kez daha saldırın, materyal kazanın."),
				head("Nasıl çalışırsınız?"),
				para("Her hamlenizden önce rakibin açık hatlarını ve zayıf karelerini tarayın. Atlarınızı çatal atabileceği merkez karelere yerleştirin, fillerinizle çaprazları açın ve açmaz edilmiş taşlara ikinci bir saldırgan yöneltin. Bulmacalar sayfasındaki çatal ve açmaz görevleri bu gözü eğitir."),
			},
			Status: "published", CreatedAt: created, UpdatedAt: created,
		},
		{
			ID: "baslangic-oyun-sonu-kral", OwnerID: "go-satranc",
			Title:    "Oyun Sonunda Kralı Aktifleştirin",
			Summary:  "Oyun sonunda kral saklanmaz, savaşır: merkezileşen kral hem piyon terfisini korur hem de karşı piyonları toplar.",
			Category: "Oyun Sonu", Tags: []string{"oyun sonu", "kral"},
			Blocks: []storage.ContentBlock{
				head("Kral neden oyunun sonunda güçlenir?"),
				para("Tahtadaki taş sayısı azaldıkça mat tehdidi uzaklaşır ve kralın değeri artar. Orta oyunda dokunulmaz köşesinde duran kral, oyun sonunda en aktif savaşçılardan biridir: karşı piyonları kovalar, kendi piyonunu korur ve köşe sıkışmalarını çözer."),
				head("Üç pratik kural"),
				para("Birinci kural: kralınızı merkeze yürütün. İkinci kural: ilerleyen piyonunuzun yanında durun; piyonun önünde değil, yanındaki kareler güvenli ve etkilidir. Üçüncü kural: karşılaştırma yapın — rakibin kralı piyonunuzdan uzaksa terfi yarışı sizindir."),
				{Type: "fen", FEN: "8/8/4k3/8/4P3/4K3/8/8 w - - 0 1", Caption: "Beyaz kral merkezde: hem kendi piyonunu koruyor hem rakibi uzaklaştırıyor."},
				head("Unutmayın"),
				para("Şah-piyon oyun sonlarında tempo her şeydir. Kralınızı erken merkeze getirmek, rakibin kralından önce kritik karelere varmanızı sağlar."),
			},
			Status: "published", CreatedAt: created, UpdatedAt: created,
		},
	}
}

func starterArticleByID(id string) (storage.Article, bool) {
	for _, article := range starterArticles() {
		if article.ID == id {
			return article, true
		}
	}
	return storage.Article{}, false
}

func handleArticleList(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	all := []storage.Article{}
	if mgr.Store() != nil {
		all, _ = mgr.Store().ListArticles()
	}
	stored := map[string]bool{}
	for _, article := range all {
		stored[article.ID] = true
	}
	for _, starter := range starterArticles() {
		if !stored[starter.ID] {
			all = append(all, starter)
		}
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
	var article storage.Article
	found := false
	if mgr.Store() != nil {
		article, found, _ = mgr.Store().GetArticle(id)
	}
	if !found {
		if starter, ok := starterArticleByID(id); ok {
			writeJSON(w, http.StatusOK, articleResponse{OK: true, Article: &starter})
			return
		}
	}
	if !found || (article.Status != "published" && articleOwner(r, mgr, "") != article.OwnerID) {
		writeJSON(w, http.StatusNotFound, articleResponse{Error: "makale bulunamadı"})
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
		writeJSON(w, http.StatusForbidden, articleResponse{Error: "Bu işlem için giriş yapılmalı"})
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
		writeJSON(w, http.StatusForbidden, articleResponse{Error: "Bu işlem için giriş yapılmalı"})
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
		writeJSON(w, http.StatusForbidden, articleResponse{Error: "Bu işlem için giriş yapılmalı"})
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
