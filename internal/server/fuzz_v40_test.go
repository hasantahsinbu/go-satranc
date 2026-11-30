package server

import (
	"net/http/httptest"
	"strings"
	"testing"

	"go-satranc/internal/storage"
)

// V40-57/58/59: fuzz targets for the sanitizer, rematch state machine and
// profanity normalizer. No target may panic or exceed a bounded output.
func FuzzArticleSanitizer(f *testing.F) {
	for _, seed := range []string{"plain text", "<script>alert(1)</script>", "[%csl e2e4]", "javascript:alert(1)"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		if len(text) > 4096 {
			return
		}
		blocks, err := SanitizeArticleBlocks([]storage.ContentBlock{{Type: "paragraph", Text: text}})
		if err == nil && len(blocks) != 1 {
			t.Fatal("sanitizer returned an invalid block count")
		}
		if err == nil && strings.Contains(blocks[0].Text, "<script>") {
			t.Fatal("sanitizer retained a script tag")
		}
	})
}

func FuzzRematchMachine(f *testing.F) {
	f.Add("room", "host", "guest", "nonce")
	f.Fuzz(func(t *testing.T, roomID, from, to, nonce string) {
		if len(roomID) > 64 || len(from) > 64 || len(to) > 64 || len(nonce) > 64 {
			return
		}
		mgr := newTestManager()
		service := NewRematchService(mgr.Rooms())
		_, _ = service.Offer(roomID, from)
		_, _ = service.Accept(roomID, to, nonce)
		_ = service.Decline(roomID, from)
		_, _ = service.State(roomID)
	})
}

func FuzzProfanityNormalization(f *testing.F) {
	f.Add("hello")
	f.Add("s.i.k")
	f.Add("javascript:alert(1)")
	f.Fuzz(func(t *testing.T, text string) {
		if len(text) > 4096 {
			return
		}
		normalized := NormalizeChatText(text)
		if len(normalized) > len(text)+8 {
			t.Fatal("normalizer expanded input")
		}
		_ = ClassifyChatText(text, DefaultProfanityPolicy())
	})
}

func FuzzArticleCodecRequest(f *testing.F) {
	f.Add(`{"text":"[Event \"x\"] 1. e4"}`)
	f.Add(`{"text":"8/8/8/8/8/8/8/4K3 w - - 0 1"}`)
	f.Fuzz(func(t *testing.T, body string) {
		if len(body) > 4096 {
			return
		}
		rec := httptest.NewRecorder()
		h := APIHandler(newTestManager())
		h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/clipboard/import", strings.NewReader(body)))
		if rec.Code == 0 {
			t.Fatal("no response")
		}
	})
}
