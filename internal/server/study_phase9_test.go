package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

func studyManager(t *testing.T) (*Manager, *storage.FileStore) {
	t.Helper()
	st, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	mgr := NewManagerWithConfig("internal", "")
	mgr.SetStore(st)
	return mgr, st
}

func studyTree() []*chess.TreeNode {
	return []*chess.TreeNode{{
		SAN: "e4", Comment: "Merkez",
		Arrows:         []chess.TreeNodeArrow{{From: "e2", To: "e4", Color: "green"}},
		Highlights:     []string{"e4"},
		Variations:     []*chess.TreeNode{{SAN: "e5", Comment: "Simetrik"}},
		SideVariations: []*chess.TreeNode{{SAN: "d4", Comment: "Alternatif"}},
	}}
}

func TestStudyGetChapterTreeAndBounds(t *testing.T) {
	mgr, st := studyManager(t)
	h := APIHandler(mgr)
	owner, err := mgr.Sessions().Issue("", "owner")
	if err != nil {
		t.Fatal(err)
	}
	other, _ := mgr.Sessions().Issue("", "other")

	tree := studyTree()
	body, _ := json.Marshal(map[string]any{
		"name": "Ağaç",
		"chapters": []map[string]any{{
			"id": "c1", "name": "Ana hat", "startFen": testStartFEN(),
			"tree": tree,
			"nags": map[string]string{"1": "$1"},
		}},
	})
	created := sessionPost(t, h, http.MethodPost, "/api/study", string(body), owner.Token)
	var createResp StudyResponse
	if err := json.Unmarshal(created.Body.Bytes(), &createResp); err != nil || !createResp.OK {
		t.Fatalf("create study: %v %s", err, created.Body.String())
	}

	get := sessionPost(t, h, http.MethodGet, "/api/study/get?id="+createResp.ID, "", owner.Token)
	var full StudyResponse
	if err := json.Unmarshal(get.Body.Bytes(), &full); err != nil || full.Record == nil {
		t.Fatalf("study get: %v %s", err, get.Body.String())
	}
	stored := full.Record
	if len(stored.Chapters) != 1 || len(stored.Chapters[0].Tree) != 1 {
		t.Fatalf("tree not round-tripped: %+v", stored.Chapters)
	}
	chapter := stored.Chapters[0]
	if chapter.PGN == "" || !strings.Contains(chapter.PGN, "e4") || !strings.Contains(chapter.PGN, "d4") {
		t.Fatalf("PGN not derived from tree: %q", chapter.PGN)
	}
	if chapter.Tree[0].Comment != "Merkez" || len(chapter.Tree[0].SideVariations) != 1 {
		t.Fatalf("tree annotations lost: %+v", chapter.Tree[0])
	}

	if rec := sessionPost(t, h, http.MethodGet, "/api/study/get?id="+createResp.ID, "", other.Token); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-owner get = %d", rec.Code)
	}
	if rec := sessionPost(t, h, http.MethodGet, "/api/study/get?id=missing", "", owner.Token); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown get = %d", rec.Code)
	}

	// List keeps legacy chapters but strips trees and adds summaries/counts.
	list := sessionPost(t, h, http.MethodGet, "/api/study", "", owner.Token)
	var listed StudyResponse
	if err := json.Unmarshal(list.Body.Bytes(), &listed); err != nil || len(listed.Studies) != 1 {
		t.Fatalf("study list: %v %s", err, list.Body.String())
	}
	if listed.Studies[0].ChapterCount != 1 || len(listed.Studies[0].ChapterSummaries) != 1 {
		t.Fatalf("list summaries = %+v", listed.Studies[0])
	}
	if listed.Studies[0].Chapters[0].Tree != nil {
		t.Fatal("list included a full tree")
	}
	if strings.Contains(list.Body.String(), `"tree"`) {
		t.Fatal("list payload contains tree JSON")
	}

	// Share always exposes shareToken (and the compatibility alias share).
	share := sessionPost(t, h, http.MethodPost, "/api/study/share", `{"id":"`+createResp.ID+`"}`, owner.Token)
	var shareResp StudyResponse
	if err := json.Unmarshal(share.Body.Bytes(), &shareResp); err != nil || shareResp.Share == "" || shareResp.ShareAlias != shareResp.Share {
		t.Fatalf("share response = %v %s", err, share.Body.String())
	}
	shared := sessionPost(t, h, http.MethodGet, "/api/study/shared?token="+shareResp.Share, "", "")
	if shared.Code != http.StatusOK {
		t.Fatalf("shared get = %d: %s", shared.Code, shared.Body.String())
	}
	sharedBody := shared.Body.String()
	if strings.Contains(sharedBody, `"ownerId"`) || strings.Contains(sharedBody, `"shareToken"`) || strings.Contains(sharedBody, shareResp.Share) {
		t.Fatalf("shared payload leaked private fields: %s", sharedBody)
	}
	var sharedOut StudyResponse
	if err := json.Unmarshal(shared.Body.Bytes(), &sharedOut); err != nil || sharedOut.Shared == nil || !sharedOut.Shared.ReadOnly {
		t.Fatalf("shared read-only: %v %s", err, shared.Body.String())
	}

	// Backup/restore keeps the structured tree.
	backup, err := storage.CreateBackup(st, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	target := t.TempDir()
	if err := storage.RestoreBackup(target, backup); err != nil {
		t.Fatal(err)
	}
	restored, err := storage.Open(target)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	rec, found, err := restored.GetStudy(createResp.ID)
	if err != nil || !found || len(rec.Chapters) != 1 || len(rec.Chapters[0].Tree) != 1 {
		t.Fatalf("restored study tree = %+v err=%v found=%v", rec, err, found)
	}
}

func TestStudyValidationBounds(t *testing.T) {
	mgr, _ := studyManager(t)
	h := APIHandler(mgr)
	owner, _ := mgr.Sessions().Issue("", "owner")
	save := func(chapter map[string]any) (int, StudyResponse) {
		body, _ := json.Marshal(map[string]any{"name": "X", "chapters": []map[string]any{chapter}})
		rec := sessionPost(t, h, http.MethodPost, "/api/study", string(body), owner.Token)
		var out StudyResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	cases := []map[string]any{
		{"id": "c1", "name": "bad fen", "startFen": "not a fen", "pgn": "1. e4 *"},
		{"id": "c2", "name": "bad pgn", "pgn": "1. e5 *"},
		{"id": "c3", "name": "illegal branch", "startFen": testStartFEN(), "tree": []any{
			map[string]any{"san": "e4", "variations": []any{map[string]any{"san": "e5x"}}},
		}},
		{"id": "c4", "name": "empty"},
		{"id": "c5", "name": "comment", "startFen": testStartFEN(), "tree": []any{
			map[string]any{"san": "e4", "comment": strings.Repeat("x", maxStudyCommentLength+1)},
		}},
		{"id": "c6", "name": "arrows", "startFen": testStartFEN(), "tree": []any{
			map[string]any{"san": "e4", "arrows": makeArrows(maxStudyArrows + 1)},
		}},
		{"id": "c7", "name": "highlights", "startFen": testStartFEN(), "tree": []any{
			map[string]any{"san": "e4", "highlights": makeStrings(maxStudyHighlights + 1)},
		}},
		{"id": "c8", "name": "nodes", "startFen": testStartFEN(), "tree": makeNodes(maxStudyNodes + 1)},
		{"id": "c9", "name": "", "pgn": "1. e4 *"},
	}
	for i, chapter := range cases {
		if status, resp := save(chapter); status != http.StatusBadRequest || resp.OK {
			t.Fatalf("case %d accepted: %d %+v", i, status, resp)
		}
	}

	// Too many chapters is rejected before validation work.
	chapters := make([]map[string]any, maxStudyChapters+1)
	for i := range chapters {
		chapters[i] = map[string]any{"id": "c", "name": "N", "pgn": "1. e4 *"}
	}
	body, _ := json.Marshal(map[string]any{"name": "Many", "chapters": chapters})
	if rec := sessionPost(t, h, http.MethodPost, "/api/study", string(body), owner.Token); rec.Code != http.StatusBadRequest {
		t.Fatalf("chapter cap status = %d", rec.Code)
	}
}

func makeArrows(n int) []map[string]string {
	out := make([]map[string]string, n)
	for i := range out {
		out[i] = map[string]string{"from": "e2", "to": "e4", "color": "green"}
	}
	return out
}

func makeStrings(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "e4"
	}
	return out
}

func makeNodes(n int) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = map[string]any{"san": "e4"}
	}
	return out
}

func TestStudyGetRequiresOwnerIdentity(t *testing.T) {
	h := APIHandler(NewManagerWithConfig("internal", ""))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/study/get?id=x", nil))
	if rec.Code != http.StatusForbidden && rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("unauthenticated get = %d", rec.Code)
	}
}
