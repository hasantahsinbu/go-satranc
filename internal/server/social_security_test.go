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

// V30-33: forged/expired/replayed/cross-user links, badges and leaderboards
// must never expose or mutate another account's private data.
func TestSocialSecurityRegression(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)
	srv := newServerForTest(t, mgr)
	defer srv.Close()

	room, _ := mgr.Rooms().CreateWithVisibility(settingsForRoom(), 0, false)
	_ = room
	for _, code := range []string{
		"", "bad.code", "1." + strings.Repeat("A", 64) + ".deadbeef",
	} {
		rec := postJSON(t, srv.Config.Handler, "/api/challenge/accept", `{"code":"`+code+`","roomId":"missing","clientId":"x"}`)
		if rec.Code == http.StatusOK {
			t.Fatalf("invalid challenge accepted: %q", code)
		}
	}
	// Cross-user badge evaluation cannot unlock another user's awards.
	sess, err := mgr.Sessions().Issue("", "u-1")
	if err != nil {
		t.Fatal(err)
	}
	body := `{"userId":"u-2","sessionToken":"` + sess.Token + `"}`
	rec := postJSON(t, srv.Config.Handler, "/api/badges/evaluate", body)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-user badge evaluation allowed: %d %s", rec.Code, rec.Body.String())
	}
	// No session token appears in any social payload.
	lb := httptest.NewRecorder()
	srv.Config.Handler.ServeHTTP(lb, httptest.NewRequest("GET", "/api/leaderboard", nil))
	if strings.Contains(lb.Body.String(), sess.Token) {
		t.Fatal("leaderboard leaked a session token")
	}
	var out leaderboardResponse
	_ = json.Unmarshal(lb.Body.Bytes(), &out)
	if !out.OK || !out.IsEstimate {
		t.Fatalf("leaderboard estimate flag missing: %+v", out)
	}
	_ = time.Now()
}
