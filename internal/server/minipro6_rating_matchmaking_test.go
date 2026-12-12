package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/rating"
	"go-satranc/internal/storage"
)

// minipro6RatedRoom builds a public timed standard room whose two seats are
// bound to the existing "host"/"guest" users of ratingTestManager.
func minipro6RatedRoom(t *testing.T, mgr *Manager, id string) *Room {
	t.Helper()
	room, _ := mgr.Rooms().CreateWithVisibility(Settings{
		Variant: string(chess.VariantStandard), BaseSeconds: 180,
	}, chess.White, true)
	room.mu.Lock()
	room.ID = id
	room.Host.Identity = "host"
	room.Guest = &Seat{ID: "guest-6", Token: "gt6", Identity: "guest", Color: chess.Black, Connected: true}
	room.mu.Unlock()
	return room
}

func minipro6StoredRating(t *testing.T, store storage.Store, user, variant string) (storage.Rating, bool) {
	t.Helper()
	rec, ok, err := store.GetRating(user, variant)
	if err != nil {
		t.Fatal(err)
	}
	return rec, ok
}

// TestMinipro6RecordRoomResultIdempotentConcurrent hammers the same finished
// game result into RecordRoomResult from 32 goroutines plus sequential
// repeats: the ratings must move exactly once and exactly two history
// events must be written (§3 exactly-once).
func TestMinipro6RecordRoomResultIdempotentConcurrent(t *testing.T) {
	mgr, store := ratingTestManager(t)
	defer store.Close()
	room := minipro6RatedRoom(t, mgr, "minipro6-idem-room")
	room.mu.Lock()
	room.FinishedAt = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	room.mu.Unlock()
	result := chess.Win(chess.White, "checkmate")

	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			mgr.Ratings().RecordRoomResult(room, result)
		}()
	}
	wg.Wait()
	mgr.Ratings().RecordRoomResult(room, result)
	mgr.Ratings().RecordRoomResult(room, result)

	wantHost := rating.Update(rating.New(), []rating.Outcome{{Opponent: rating.New(), Score: 1}})
	wantGuest := rating.Update(rating.New(), []rating.Outcome{{Opponent: rating.New(), Score: 0}})
	host, ok := minipro6StoredRating(t, store, "host", "standard")
	if !ok || host.Rating != wantHost.Rating || host.Deviation != wantHost.Deviation {
		t.Fatalf("host rating after 34 submissions = %+v (ok=%v), want single application %+v", host, ok, wantHost)
	}
	guest, ok := minipro6StoredRating(t, store, "guest", "standard")
	if !ok || guest.Rating != wantGuest.Rating || guest.Deviation != wantGuest.Deviation {
		t.Fatalf("guest rating after 34 submissions = %+v (ok=%v), want single application %+v", guest, ok, wantGuest)
	}
	events, err := store.GameEvents(room.ID)
	if err != nil {
		t.Fatal(err)
	}
	history := 0
	for _, e := range events {
		if e.Type == "rating.history" {
			history++
		}
	}
	if history != 2 {
		t.Fatalf("rating.history events = %d, want exactly 2 (one per player, once)", history)
	}
}

// TestMinipro6RecordRoomResultNextGameAppliesAgain: idempotency is keyed to
// the finished game, not the room — after a rematch resets FinishedAt and a
// second finalization sets a new one, the second game's result must rate.
func TestMinipro6RecordRoomResultNextGameAppliesAgain(t *testing.T) {
	mgr, store := ratingTestManager(t)
	defer store.Close()
	room := minipro6RatedRoom(t, mgr, "minipro6-rematch-room")
	t1 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	room.mu.Lock()
	room.FinishedAt = t1
	room.mu.Unlock()
	mgr.Ratings().RecordRoomResult(room, chess.Win(chess.White, "checkmate"))
	first, _ := minipro6StoredRating(t, store, "host", "standard")

	// Rematch: finalizeGame zeroed FinishedAt, the next finish stamps a new one.
	room.mu.Lock()
	room.FinishedAt = t1.Add(time.Minute)
	room.mu.Unlock()
	mgr.Ratings().RecordRoomResult(room, chess.Win(chess.Black, "checkmate"))
	second, _ := minipro6StoredRating(t, store, "host", "standard")
	if second.Rating >= first.Rating {
		t.Fatalf("second game (host loss) did not re-rate: first=%f second=%f", first.Rating, second.Rating)
	}
	events, err := store.GameEvents(room.ID)
	if err != nil {
		t.Fatal(err)
	}
	history := 0
	for _, e := range events {
		if e.Type == "rating.history" {
			history++
		}
	}
	if history != 4 {
		t.Fatalf("rating.history events = %d, want 4 (2 per game × 2 games)", history)
	}
}

// TestMinipro6RecordRoomResultSkipsUnratedAbortSelfAndGuest: casual/unrated
// rooms, aborted games, self-pairings and guest seats must never move a
// rating (§3).
func TestMinipro6RecordRoomResultSkipsUnratedAbortSelfAndGuest(t *testing.T) {
	cases := []struct {
		name  string
		setup func(mgr *Manager) *Room
	}{
		{"unrated zero-clock room", func(mgr *Manager) *Room {
			room, _ := mgr.Rooms().CreateWithVisibility(Settings{Variant: string(chess.VariantStandard)}, chess.White, true)
			room.mu.Lock()
			room.Host.Identity = "host"
			room.Guest = &Seat{ID: "g", Token: "t", Identity: "guest", Color: chess.Black, Connected: true}
			room.mu.Unlock()
			return room
		}},
		{"explicitly unrated room", func(mgr *Manager) *Room {
			room := minipro6RatedRoom(t, mgr, "minipro6-unrated")
			room.mu.Lock()
			room.Settings.Unrated = true
			room.mu.Unlock()
			return room
		}},
		{"self pairing same user both seats", func(mgr *Manager) *Room {
			room := minipro6RatedRoom(t, mgr, "minipro6-self")
			room.mu.Lock()
			room.Guest.Identity = "host"
			room.mu.Unlock()
			return room
		}},
		{"guest seat is not a user", func(mgr *Manager) *Room {
			room := minipro6RatedRoom(t, mgr, "minipro6-guest")
			room.mu.Lock()
			room.Guest.Identity = "no-such-user"
			room.mu.Unlock()
			return room
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mgr, store := ratingTestManager(t)
			defer store.Close()
			room := tc.setup(mgr)
			mgr.Ratings().RecordRoomResult(room, chess.Win(chess.White, "checkmate"))
			if rec, ok := minipro6StoredRating(t, store, "host", "standard"); ok {
				t.Fatalf("host rating written for skipped game: %+v", rec)
			}
			if rec, ok := minipro6StoredRating(t, store, "guest", "standard"); ok {
				t.Fatalf("guest rating written for skipped game: %+v", rec)
			}
		})
	}
	// Abort on an otherwise rated room.
	t.Run("aborted game", func(t *testing.T) {
		mgr, store := ratingTestManager(t)
		defer store.Close()
		room := minipro6RatedRoom(t, mgr, "minipro6-abort")
		mgr.Ratings().RecordRoomResult(room, chess.Draw("game aborted"))
		if rec, ok := minipro6StoredRating(t, store, "host", "standard"); ok {
			t.Fatalf("abort moved host rating: %+v", rec)
		}
	})
}

// flakyRatingRepo fails the Nth PutRating (1-based; 0 = never) to simulate a
// store failure between the two players' rating writes.
type flakyRatingRepo struct {
	mu     sync.Mutex
	data   map[string]storage.Rating
	failAt int
	puts   int
}

func (f *flakyRatingRepo) PutRating(r storage.Rating) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.puts++
	if f.failAt > 0 && f.puts == f.failAt {
		return errors.New("simulated store failure")
	}
	f.data[r.UserID+"\x00"+r.Variant] = r
	return nil
}

func (f *flakyRatingRepo) GetRating(userID, variant string) (storage.Rating, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rec, ok := f.data[userID+"\x00"+variant]
	return rec, ok, nil
}

func (f *flakyRatingRepo) ListRatings(userID string) ([]storage.Rating, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []storage.Rating
	for _, rec := range f.data {
		if rec.UserID == userID {
			out = append(out, rec)
		}
	}
	return out, nil
}

// TestMinipro6RecordRoomResultAtomicOnStoreFailure: if the second player's
// write fails, the first player's write must be rolled back and the result
// must NOT be marked applied — a retry after the failure then applies cleanly
// exactly once (§3 pair atomicity).
func TestMinipro6RecordRoomResultAtomicOnStoreFailure(t *testing.T) {
	_, realStore := ratingTestManager(t)
	defer realStore.Close()
	repo := &flakyRatingRepo{data: map[string]storage.Rating{}, failAt: 2}
	svc := &RatingService{store: repo, users: realStore}
	mgr, _ := ratingTestManager(t)
	defer mgr.Store().Close()
	room := minipro6RatedRoom(t, mgr, "minipro6-atomic")
	room.mu.Lock()
	room.FinishedAt = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	room.mu.Unlock()
	result := chess.Win(chess.White, "checkmate")

	svc.RecordRoomResult(room, result)
	// Host write succeeded, guest write failed -> host must be rolled back.
	host, hostOk, _ := repo.GetRating("host", "standard")
	if hostOk && (host.Rating != rating.New().Rating || host.Deviation != rating.New().Deviation) {
		t.Fatalf("half-applied pair: host=%+v after guest write failure (want rolled back to provisional)", host)
	}
	if _, guestOk, _ := repo.GetRating("guest", "standard"); guestOk {
		t.Fatal("guest rating present although its write failed")
	}

	// Retry with a healthy store: applies exactly once.
	repo.failAt = 0
	svc.RecordRoomResult(room, result)
	wantHost := rating.Update(rating.New(), []rating.Outcome{{Opponent: rating.New(), Score: 1}})
	host, hostOk, _ = repo.GetRating("host", "standard")
	if !hostOk || host.Rating != wantHost.Rating {
		t.Fatalf("retry did not apply host rating: %+v ok=%v want %+v", host, hostOk, wantHost)
	}
	if guest, guestOk, _ := repo.GetRating("guest", "standard"); !guestOk || guest.Rating >= 1500 {
		t.Fatalf("retry did not apply guest rating: %+v ok=%v", guest, guestOk)
	}
	// And a further duplicate submission is a no-op.
	svc.RecordRoomResult(room, result)
	host2, _, _ := repo.GetRating("host", "standard")
	if host2 != host {
		t.Fatalf("duplicate after retry re-applied: %+v -> %+v", host, host2)
	}
}

// TestMinipro6MatchmakingThirdPartyPollCannotDrainQueue: poll() by an
// identity that is not part of a pairing must not consume other players'
// pairing into a delivered limbo (§4 — a queued player can only be matched
// together with the poller).
func TestMinipro6MatchmakingThirdPartyPollCannotDrainQueue(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	service := mgr.Matchmaking()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	join := func(id string) {
		req := httptest.NewRequest(http.MethodPost, "/api/matchmaking/join", nil)
		if _, err := service.join(mgr, req, MatchmakingRequest{ClientID: id, Variant: "standard", TimeControl: "3+0"}); err != nil {
			t.Fatalf("join %s: %v", id, err)
		}
	}
	join("a")
	join("b")
	if got := service.poll("ghost-not-queued"); got != nil {
		t.Fatalf("outsider poll returned a match: %+v", got)
	}
	if mgr.MatchQueue().Len() != 2 {
		t.Fatalf("outsider poll drained the queue: len=%d want 2", mgr.MatchQueue().Len())
	}
	m := service.poll("a")
	if m == nil || m.OpponentID != "b" {
		t.Fatalf("paired poll after outsider attempt = %+v, want a-vs-b", m)
	}
	if mgr.MatchQueue().Len() != 0 {
		t.Fatalf("paired players remained queued: len=%d", mgr.MatchQueue().Len())
	}
}

// TestMinipro6MatchmakingJoinAfterDeliveryExpiry: once a delivered match has
// expired, join must accept the player again instead of reporting the stale
// delivery forever (until some poll happens to clean it). The fake clock
// drives expiry deterministically (§4 disconnect/expiry cleanup).
func TestMinipro6MatchmakingJoinAfterDeliveryExpiry(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	service := mgr.Matchmaking()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	join := func(id string) error {
		req := httptest.NewRequest(http.MethodPost, "/api/matchmaking/join", nil)
		_, err := service.join(mgr, req, MatchmakingRequest{ClientID: id, Variant: "standard", TimeControl: "3+0"})
		return err
	}
	if err := join("a"); err != nil {
		t.Fatal(err)
	}
	if err := join("b"); err != nil {
		t.Fatal(err)
	}
	if m := service.poll("a"); m == nil {
		t.Fatal("expected a-b delivery")
	}
	// Delivery expires; neither player ever polls again.
	now = now.Add(matchmakingDeliveryTTL + time.Second)
	if err := join("a"); err != nil {
		t.Fatalf("re-join after delivery expiry rejected: %v", err)
	}
	if mgr.MatchQueue().Len() != 1 {
		t.Fatalf("queue len after re-join = %d, want 1", mgr.MatchQueue().Len())
	}
	if m := service.poll("b"); m != nil {
		t.Fatalf("stale opponent delivery resurrected for b: %+v", m)
	}
}

// TestMinipro6AnalyticsRoundingMatchesRatingsDTO: the analytics endpoint
// must round stored float ratings exactly like the ratings DTO
// (math.Round), not truncate (§2 rounding consistency).
func TestMinipro6AnalyticsRoundingMatchesRatingsDTO(t *testing.T) {
	srv, mgr, store := authServer(t, t.TempDir())
	defer srv.Close()
	defer store.Close()
	reg := authRequest(t, srv.Config.Handler, "/api/auth/register", `{"username":"rounduser","password":"password123"}`)
	var auth AuthResponse
	if err := json.Unmarshal(reg.Body.Bytes(), &auth); err != nil {
		t.Fatal(err)
	}
	if err := store.PutRating(storage.Rating{UserID: auth.User.ID, Variant: "standard",
		Rating: 1500.6, Deviation: 123.6, Volatility: 0.06}); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/analytics", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: authToken(t, reg), Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	rec := httptest.NewRecorder()
	handleAnalytics(rec, req, mgr)
	if rec.Code != http.StatusOK {
		t.Fatalf("analytics status %d: %s", rec.Code, rec.Body.String())
	}
	var resp AnalyticsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	var dto *RatingDTO
	for i := range mgr.Ratings().All(auth.User.ID) {
		if mgr.Ratings().All(auth.User.ID)[i].Variant == "standard" {
			dto = &mgr.Ratings().All(auth.User.ID)[i]
		}
	}
	var ana *RatingDTO
	for i := range resp.Ratings {
		if resp.Ratings[i].Variant == "standard" {
			ana = &resp.Ratings[i]
		}
	}
	if dto == nil || ana == nil {
		t.Fatalf("standard rating missing: dto=%+v analytics=%+v", dto, ana)
	}
	if ana.Rating != dto.Rating || ana.Deviation != dto.Deviation {
		t.Fatalf("analytics (%d/%d) != ratings DTO (%d/%d): rounding inconsistency",
			ana.Rating, ana.Deviation, dto.Rating, dto.Deviation)
	}
	if ana.Rating != 1501 || ana.Deviation != 124 {
		t.Fatalf("expected math.Round values 1501/124, got %d/%d", ana.Rating, ana.Deviation)
	}
}
