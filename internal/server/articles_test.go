package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-satranc/internal/storage"
)

func TestArticleSecurityAndLocalization(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)
	srv := newServerForTest(t, mgr)
	defer srv.Close()
	h := srv.Config.Handler

	owner, err := mgr.Sessions().Issue("", "author")
	if err != nil {
		t.Fatal(err)
	}
	attacker, err := mgr.Sessions().Issue("", "attacker")
	if err != nil {
		t.Fatal(err)
	}
	// Raw HTML is stripped from structured blocks.
	createBody := `{"title":"Açılış Tuzakları","summary":"Tuzaklar","category":"Açılış",
	  "status":"published","sessionToken":"` + owner.Token + `","blocks":[
	  {"type":"paragraph","text":"Merkez <script>alert(1)</script> önemlidir"},
	  {"type":"heading","text":"Tuzak"},
	  {"type":"fen","fen":"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"}
	]}`
	created := postJSON(t, h, "/api/articles", createBody)
	var out articleResponse
	if err := json.Unmarshal(created.Body.Bytes(), &out); err != nil || !out.OK || out.Article == nil {
		t.Fatalf("create failed: %s (%v)", created.Body.String(), err)
	}
	if strings.Contains(created.Body.String(), "<script>") {
		t.Fatal("raw HTML stored in article")
	}
	id := out.Article.ID
	// Owner-only update.
	forbidden := postJSON(t, h, "/api/articles/update", `{"id":"`+id+`","title":"Başka","blocks":[{"type":"paragraph","text":"x"}],"sessionToken":"`+attacker.Token+`"}`)
	if forbidden.Code != 403 {
		t.Fatalf("foreign update allowed: %d %s", forbidden.Code, forbidden.Body.String())
	}
	// Bookmarks and upvotes are identity scoped.
	postJSON(t, h, "/api/articles/bookmark", `{"id":"`+id+`","sessionToken":"`+owner.Token+`"}`)
	list := httptest.NewRecorder()
	h.ServeHTTP(list, httptest.NewRequest("GET", "/api/articles?bookmarksOf=author", nil))
	var articles articleResponse
	_ = json.Unmarshal(list.Body.Bytes(), &articles)
	if len(articles.Articles) != 1 {
		t.Fatalf("bookmark list %+v", articles.Articles)
	}
	// Comments are moderated before publication.
	postJSON(t, h, "/api/articles/comment", `{"id":"`+id+`","comment":"Güzel <b>yazı</b>","sessionToken":"`+attacker.Token+`"}`)
	comments := httptest.NewRecorder()
	h.ServeHTTP(comments, httptest.NewRequest("GET", "/api/articles/comments?id="+id, nil))
	var c articleResponse
	_ = json.Unmarshal(comments.Body.Bytes(), &c)
	if len(c.Comments) != 0 {
		t.Fatalf("pending comment visible publicly: %+v", c.Comments)
	}
	queue := httptest.NewRecorder()
	queueReq := httptest.NewRequest("GET", "/api/articles/moderation", nil)
	queueReq.AddCookie(&http.Cookie{Name: sessionCookieName, Value: owner.Token, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	h.ServeHTTP(queue, queueReq)
	var q articleResponse
	_ = json.Unmarshal(queue.Body.Bytes(), &q)
	if len(q.Comments) != 1 {
		t.Fatalf("moderation queue empty: %+v", q)
	}
	postJSON(t, h, "/api/articles/moderate", `{"commentId":"`+q.Comments[0].ID+`","decision":"approve","sessionToken":"`+owner.Token+`"}`)
	comments2 := httptest.NewRecorder()
	h.ServeHTTP(comments2, httptest.NewRequest("GET", "/api/articles/comments?id="+id, nil))
	var c2 articleResponse
	_ = json.Unmarshal(comments2.Body.Bytes(), &c2)
	if len(c2.Comments) != 1 || strings.Contains(c2.Comments[0].Text, "<b>") {
		t.Fatalf("approved comment not sanitized: %+v", c2.Comments)
	}
	_ = time.Now()
}
