package server

// MINIPRO-10 coverage top-up: small, critical branches that the final
// regression found under-covered (matchmaking expiry sweep, OAuth
// username derivation, fair-play verdict scoring, public ratings
// branches, league membership/history read paths, room seat lookup).
// Game/clock/rating functions were already ≥90% (see report); these
// close the remaining honest gaps rather than padding getters.

import (
	"encoding/json"

	"go-satranc/internal/chess"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go-satranc/internal/storage"
)

func TestMinipro10MatchmakingSweepExpiresQueueAndDelivery(t *testing.T) {
	srv, mgr, store := authServer(t, t.TempDir())
	defer srv.Close()
	defer store.Close()
	h := srv.Config.Handler

	join := func(id string) string {
		rec := authRequest(t, h, "/api/matchmaking/join",
			`{"clientId":"`+id+`","variant":"standard","timeControl":"3+0"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("join %s = %d %s", id, rec.Code, rec.Body.String())
		}
		return authToken(t, rec)
	}
	tokA := join("sweep-a")
	join("sweep-b")
	// Both queued; poll once so a delivery exists for sweep-a/b.
	poll := authRequest(t, h, "/api/matchmaking/poll", `{"clientId":"sweep-a","token":"`+tokA+`"}`)
	var out MatchmakingResponse
	if err := json.Unmarshal(poll.Body.Bytes(), &out); err != nil || out.Match == nil {
		t.Fatalf("poll = %d %s", poll.Code, poll.Body.String())
	}

	svc := mgr.match
	svc.mu.Lock()
	deliveredBefore := len(svc.delivered)
	svc.mu.Unlock()
	if deliveredBefore == 0 {
		t.Fatal("expected a delivery to sweep")
	}

	// Far future: queue TTL (15m) and delivery TTL (2m) both lapse.
	svc.Sweep(time.Now().Add(24 * time.Hour))

	svc.mu.Lock()
	remaining := len(svc.delivered)
	svc.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("delivered after sweep = %d, want 0", remaining)
	}
	if mgr.MatchQueue().Len() != 0 {
		t.Fatalf("queue after sweep = %d, want 0", mgr.MatchQueue().Len())
	}
	// Sweeping again is a no-op (idempotent janitor path).
	svc.Sweep(time.Now().Add(48 * time.Hour))
}

func TestMinipro10OAuthUsernameDerivation(t *testing.T) {
	cases := []struct{ username, provider, externalID, want string }{
		{"Alice", "google", "ext-1", "alice"},
		{"  Bob.Smith ", "google", "ext-1", "bob.smith"},
		{"admin", "google", "ext-1", "admin_google"},   // reserved (MINIPRO-8)
		{"SYSTEM", "github", "ext-2", "system_github"}, // reserved, any case
		{"", "google", "ext-3", ""},                    // pattern-miss → provider_sha8 below
	}
	for _, tc := range cases {
		got := sanitizeOAuthUsername(tc.username, tc.provider, tc.externalID)
		if tc.want == "" {
			// Unusable profile name falls back to provider_<sha8>.
			if len(got) != len(tc.provider)+9 || got[:len(tc.provider)+1] != tc.provider+"_" {
				t.Fatalf("sanitize(%q) = %q, want provider_sha8 fallback", tc.username, got)
			}
			continue
		}
		if got != tc.want {
			t.Fatalf("sanitize(%q,%q) = %q, want %q", tc.username, tc.provider, got, tc.want)
		}
	}
	// Overlong names fail the {3,32} username pattern and take the
	// provider_sha8 fallback (the trailing 32-char truncation is a
	// defensive backstop the pattern already enforces).
	long := sanitizeOAuthUsername("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "google", "x")
	if long != sanitizeOAuthUsername("", "google", "x") {
		t.Fatalf("overlong sanitize = %q, want same sha fallback as empty profile", long)
	}
}

func TestMinipro10OAuthFindOrCreateIdempotentAndCollision(t *testing.T) {
	mgr := authenticatedTestManager(t)
	h := APIHandler(mgr)
	reg := authRequest(t, h, "/api/auth/register", `{"username":"takenname","password":"password123"}`)
	if reg.Code != http.StatusOK {
		t.Fatalf("seed register = %d %s", reg.Code, reg.Body.String())
	}

	first, sess, err := findOrCreateOAuthUser(mgr, "google", "ext-42", "TakenName")
	if err != nil {
		t.Fatalf("findOrCreate: %v", err)
	}
	if first.Username == "takenname" {
		t.Fatalf("collision not suffixed: %q", first.Username)
	}
	if sess.Token == "" {
		t.Fatal("findOrCreate returned an empty session")
	}
	second, _, err := findOrCreateOAuthUser(mgr, "google", "ext-42", "TakenName")
	if err != nil {
		t.Fatalf("findOrCreate again: %v", err)
	}
	if second.ID != first.ID || second.Username != first.Username {
		t.Fatalf("same external identity reminted: %+v vs %+v", first, second)
	}
	// Sessions issued for OAuth users validate against the identity.
	if id := IdentityFromToken(mgr.Sessions(), sess.Token); id != first.ID {
		t.Fatalf("session identity = %q, want %q", id, first.ID)
	}
}

func TestMinipro10FairPlayVerdictTable(t *testing.T) {
	base := func() FairPlayReport {
		return FairPlayReport{EngineAgreement: 90, Timing: FairPlayTiming{Samples: 20, Consistency: 80, StddevMs: 200}}
	}
	cases := []struct {
		name    string
		mutate  func(*FairPlayReport)
		plies   int
		verdict string
		confMin int
	}{
		{"short game always clean", func(r *FairPlayReport) {}, 4, "clean", 0},
		{"strong agreement clean", func(r *FairPlayReport) {}, 40, "clean", 80},
		{"mid agreement still clean (15+15=30>=25)", func(r *FairPlayReport) { r.EngineAgreement = 70 }, 40, "clean", 80},
		{"low agreement review", func(r *FairPlayReport) { r.EngineAgreement = 30 }, 40, "review", 0},
		{"zero agreement neutral", func(r *FairPlayReport) { r.EngineAgreement = 0 }, 40, "watch", 0},
		{"uniform timing penalised", func(r *FairPlayReport) { r.Timing.StddevMs = 5 }, 40, "clean", 0},
		{"erratic consistency drops to watch (35-25=10)", func(r *FairPlayReport) { r.Timing.Consistency = 10 }, 40, "watch", 0},
		{"mid consistency small penalty", func(r *FairPlayReport) { r.Timing.Consistency = 40 }, 40, "clean", 0},
		{"few samples skip timing", func(r *FairPlayReport) { r.Timing.Samples = 3; r.Timing.Consistency = 0; r.Timing.StddevMs = 0 }, 40, "clean", 0},
		{"tab blurs penalised", func(r *FairPlayReport) { r.Telemetry.TabBlurs = 3; r.EngineAgreement = 60 }, 40, "watch", 0},
		{"hidden time penalised", func(r *FairPlayReport) { r.Telemetry.HiddenMs = 120000; r.EngineAgreement = 60 }, 40, "watch", 0},
		{"many criticals penalised", func(r *FairPlayReport) { r.Critical = make([]FairPlayCritical, 6); r.EngineAgreement = 60 }, 40, "watch", 0},
	}
	for _, tc := range cases {
		r := base()
		tc.mutate(&r)
		verdict, conf := fairPlayVerdict(r, tc.plies)
		if verdict != tc.verdict {
			t.Errorf("%s: verdict = %q (conf %d), want %q", tc.name, verdict, conf, tc.verdict)
		}
		if conf < tc.confMin {
			t.Errorf("%s: confidence = %d, want >= %d", tc.name, conf, tc.confMin)
		}
	}
}

func TestMinipro10RatingsPublicBranches(t *testing.T) {
	get := func(h http.Handler, path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}
	// No store → 503 (honest unavailable, not a fabricated rating).
	bare := NewManagerWithConfig("internal", "")
	if rec := get(APIHandler(bare), "/api/ratings?username=anyone"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("no-store public ratings = %d, want 503", rec.Code)
	}

	srv, _, store := authServer(t, t.TempDir())
	defer srv.Close()
	defer store.Close()
	h := srv.Config.Handler
	reg := authRequest(t, h, "/api/auth/register", `{"username":"ratedpub","password":"password123"}`)
	if reg.Code != http.StatusOK {
		t.Fatalf("register = %d", reg.Code)
	}
	var auth AuthResponse
	if err := json.Unmarshal(reg.Body.Bytes(), &auth); err != nil || auth.User == nil {
		t.Fatalf("register body: %s", reg.Body.String())
	}
	if rec := get(h, "/api/ratings?username=nosuchuser"); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown username = %d, want 404", rec.Code)
	}
	rec := get(h, "/api/ratings?userId="+auth.User.ID)
	if rec.Code != http.StatusOK {
		t.Fatalf("known userId = %d %s, want 200", rec.Code, rec.Body.String())
	}
	var out RatingsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || !out.OK || out.Username != "ratedpub" {
		t.Fatalf("public ratings body = %s", rec.Body.String())
	}
	if len(out.Ratings) == 0 {
		t.Fatal("public ratings empty")
	}
}

func TestMinipro10LeagueMembershipHistoryPaths(t *testing.T) {
	repo := &leagueMemory{byID: map[string]storage.LeagueMembership{}, weeks: map[string]storage.LeagueWeek{}}
	svc := NewLeagueService()
	svc.SetRepository(repo)
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC) // Monday of a new week
	svc.now = func() time.Time { return now }

	if _, err := svc.Join(""); err == nil {
		t.Fatal("Join with empty userID must fail")
	}
	joined, err := svc.Join("league-u1")
	if err != nil {
		t.Fatal(err)
	}
	if joined.Tier != 0 || joined.Points != 0 {
		t.Fatalf("fresh membership = %+v, want tier 0 / 0 points", joined)
	}
	again, err := svc.Join("league-u1")
	if err != nil || again.UserID != joined.UserID || again.Tier != joined.Tier || again.Points != joined.Points || again.WeekKey != joined.WeekKey {
		t.Fatalf("re-Join = %+v,%v, want idempotent same record", again, err)
	}

	// Backdate the membership to last week with points: Membership()
	// must settle it (promote zone of a 1-member tier-0 week = rank 1).
	m := joined
	m.WeekKey = WeekKey(now.AddDate(0, 0, -7))
	m.Points = 25
	m.WeekWins = 3
	repo.byID[m.UserID] = m

	got, ok := svc.Membership("league-u1")
	if !ok {
		t.Fatal("membership missing after Join")
	}
	if got.Tier != 1 || got.Points != 0 || got.SettledWeek != WeekKey(now.AddDate(0, 0, -7)) {
		t.Fatalf("settled membership = %+v, want promoted tier1, points reset", got)
	}
	if _, ok := svc.Membership("ghost"); ok {
		t.Fatal("ghost membership reported found")
	}
	history := svc.History("league-u1")
	if len(history) != 1 || len(history[0].Entries) != 1 || history[0].Entries[0].UserID != "league-u1" {
		t.Fatalf("history = %+v, want one settled week entry", history)
	}
	if h := svc.History("ghost"); len(h) != 0 {
		t.Fatalf("ghost history = %v, want empty", h)
	}
	// Repository list path (used by internals) agrees.
	weeks, err := repo.ListLeagueWeeks()
	if err != nil || len(weeks) != 1 {
		t.Fatalf("repo weeks = %v, %v", weeks, err)
	}
}

func TestMinipro10RoomSeatOfLookup(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	room, hostID := mgr.Rooms().Create(Settings{TimeControl: "3+0", BaseSeconds: 180}, chess.White)
	guest, err := mgr.Rooms().Join(room.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if seat := mgr.Rooms().SeatOf(room, hostID); seat == nil || seat.ID != hostID {
		t.Fatalf("SeatOf(hostID) = %+v", seat)
	}
	if seat := mgr.Rooms().SeatOf(room, guest.Token); seat == nil || seat.ID != guest.ID {
		t.Fatalf("SeatOf(guest token) = %+v, want guest seat", seat)
	}
	if seat := mgr.Rooms().SeatOf(room, "nobody"); seat != nil {
		t.Fatalf("SeatOf(ghost) = %+v, want nil", seat)
	}
	if mgr.Rooms().Transport() == nil {
		t.Fatal("room transport is nil")
	}
}
