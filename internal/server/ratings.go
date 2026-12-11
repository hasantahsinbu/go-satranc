package server

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/rating"
	"go-satranc/internal/storage"
)

// ratedVariants is the complete set of per-variant rating pools. Keeping the
// pools separate avoids mixing skill estimates across rule sets.
var ratedVariants = []string{
	string(chess.VariantStandard), string(chess.VariantChess960),
	string(chess.VariantThreeCheck), string(chess.VariantKOTH),
	string(chess.VariantAtomic), string(chess.VariantCrazyhouse),
	string(chess.VariantAntichess),
}

// ratedVariantFor returns the canonical pool name only when the stored variant
// is one of the rated rule sets. Unknown/custom strings must not be normalized
// into the standard pool by accident.
func ratedVariantFor(variant string) (string, bool) {
	raw := strings.TrimSpace(variant)
	if raw != "" {
		known := false
		for _, name := range ratedVariants {
			if raw == name {
				known = true
				break
			}
		}
		if !known {
			return "", false
		}
	}
	normalized := chess.NormalizeVariant(raw)
	for _, name := range ratedVariants {
		if normalized == name {
			return normalized, true
		}
	}
	return "", false
}

// RatingService stores one Glicko-2 rating per user and variant.
type RatingService struct {
	store storage.RatingRepository
	users storage.UserRepository
	mu    sync.Mutex
	// applied is the exactly-once ledger for RecordRoomResult, keyed by the
	// finished game (room + finish stamp + result + players). finalizeGame
	// already guarantees a single hook call per finished game in the room
	// flow; this ledger makes the rating update itself idempotent against
	// duplicate/concurrent submissions regardless of the caller
	// (MINIPRO-6). It is bounded FIFO so a long-lived process cannot leak
	// one entry per game forever; replays arrive promptly (retry window),
	// so evicting entries older than appliedRatingsCap is safe.
	applied      map[string]struct{}
	appliedOrder []string
}

const appliedRatingsCap = 8192

func (s *RatingService) alreadyAppliedLocked(key string) bool {
	_, ok := s.applied[key]
	return ok
}

func (s *RatingService) markAppliedLocked(key string) {
	if s.applied == nil {
		s.applied = make(map[string]struct{})
	}
	if _, dup := s.applied[key]; dup {
		return
	}
	s.applied[key] = struct{}{}
	s.appliedOrder = append(s.appliedOrder, key)
	if len(s.appliedOrder) > 2*appliedRatingsCap {
		n := len(s.appliedOrder) / 2
		for _, old := range s.appliedOrder[:n] {
			delete(s.applied, old)
		}
		s.appliedOrder = append([]string(nil), s.appliedOrder[n:]...)
	}
}

func NewRatingService(store storage.Store) *RatingService {
	if store == nil {
		return &RatingService{}
	}
	return &RatingService{store: store, users: store}
}

func (s *RatingService) Get(userID, variant string) rating.Rating {
	if s == nil || s.store == nil || userID == "" {
		return rating.New()
	}
	variant = chess.NormalizeVariant(variant)
	rec, ok, err := s.store.GetRating(userID, variant)
	if err == nil && ok {
		return rating.Rating{Rating: rec.Rating, Deviation: rec.Deviation, Volatility: rec.Volatility}
	}
	return rating.New()
}

func (s *RatingService) Record(userID, variant string, outcome rating.Outcome) rating.Rating {
	if s == nil || s.store == nil || userID == "" {
		return rating.New()
	}
	variant = chess.NormalizeVariant(variant)
	s.mu.Lock()
	defer s.mu.Unlock()
	updated := rating.Update(s.Get(userID, variant), []rating.Outcome{outcome})
	_ = s.store.PutRating(storage.Rating{
		UserID: userID, Variant: variant, Rating: updated.Rating,
		Deviation: updated.Deviation, Volatility: updated.Volatility, UpdatedAt: time.Now().UTC(),
	})
	return updated
}

func (s *RatingService) All(userID string) []RatingDTO {
	out := make([]RatingDTO, 0, len(ratedVariants))
	for _, variant := range ratedVariants {
		r := s.Get(userID, variant)
		out = append(out, RatingDTO{
			Variant: variant, Rating: int(math.Round(r.Rating)),
			Deviation: int(math.Round(r.Deviation)), Volatility: r.Volatility,
		})
	}
	return out
}

func (s *RatingService) isUser(userID string) bool {
	if s == nil || s.users == nil || userID == "" {
		return false
	}
	_, ok, err := s.users.GetUser(userID)
	return err == nil && ok
}

// RecordRoomResult applies one finished rated room to both participants.
// Guest-only tables are skipped so guest play stays unaffected.
//
// The update is pair-atomic and exactly-once (MINIPRO-6 §3): both new
// ratings are computed from one snapshot and written under the service
// lock, serialized with Record; if the second write fails the first is
// rolled back to the pre-game record and the game is NOT marked applied,
// so a retry can apply it cleanly. A submission for an already-applied
// finished game (same room, finish stamp, result and players) is a no-op.
// The key includes FinishedAt, which finalizeGame stamps per finished game
// and rematch resets, so the next game in the same room rates normally.
func (s *RatingService) RecordRoomResult(room *Room, result chess.Result) {
	if s == nil || room == nil || !result.Over || result.Reason == "game aborted" {
		return
	}
	room.mu.Lock()
	hostID, guestID := "", ""
	variant, rated := ratedVariantFor(room.Settings.Variant)
	if room.Settings.Unrated {
		rated = false
	}
	if room.Host != nil {
		hostID = room.Host.Identity
		if hostID == "" {
			hostID = room.Host.ID
		}
	}
	if room.Guest != nil {
		guestID = room.Guest.Identity
		if guestID == "" {
			guestID = room.Guest.ID
		}
	}
	hostColor := hostColor(room)
	finishedAt := room.FinishedAt
	room.mu.Unlock()
	if !rated || s.store == nil || hostID == "" || guestID == "" || hostID == guestID ||
		!s.isUser(hostID) || !s.isUser(guestID) {
		return
	}
	hostScore, guestScore := 0.5, 0.5
	if result.Winner != 0 {
		hostWon := (result.Winner == chess.White && hostColor == "w") ||
			(result.Winner == chess.Black && hostColor == "b")
		if hostWon {
			hostScore, guestScore = 1, 0
		} else {
			hostScore, guestScore = 0, 1
		}
	}
	key := fmt.Sprintf("%s|%d|%d|%s|%s|%s|%s", room.ID, finishedAt.UnixNano(), result.Winner,
		result.Reason, hostID, guestID, variant)
	s.mu.Lock()
	if s.alreadyAppliedLocked(key) {
		s.mu.Unlock()
		return
	}
	hostRating := s.Get(hostID, variant)
	guestRating := s.Get(guestID, variant)
	updatedHost := rating.Update(hostRating, []rating.Outcome{{Opponent: guestRating, Score: hostScore}})
	updatedGuest := rating.Update(guestRating, []rating.Outcome{{Opponent: hostRating, Score: guestScore}})
	stamp := time.Now().UTC()
	record := func(userID string, value rating.Rating) storage.Rating {
		return storage.Rating{
			UserID: userID, Variant: variant, Rating: value.Rating,
			Deviation: value.Deviation, Volatility: value.Volatility, UpdatedAt: stamp,
		}
	}
	if batch, ok := any(s.store).(interface{ PutRatingsAtomic([]storage.Rating) error }); ok {
		// Crash-atomic pair (MINIPRO-7): both records ride one durable log
		// line, so recovery applies both or neither. On error nothing is
		// marked applied and a retry re-applies cleanly.
		if err := batch.PutRatingsAtomic([]storage.Rating{
			record(hostID, updatedHost), record(guestID, updatedGuest),
		}); err != nil {
			s.mu.Unlock()
			return
		}
	} else {
		put := func(rec storage.Rating) error { return s.store.PutRating(rec) }
		if err := put(record(hostID, updatedHost)); err != nil {
			s.mu.Unlock()
			return
		}
		if err := put(record(guestID, updatedGuest)); err != nil {
			// Roll the host back to the pre-game record: the pair is applied
			// both-or-never from the caller's point of view, and because the
			// game is not marked applied a retry re-applies it exactly once.
			_ = put(record(hostID, hostRating))
			s.mu.Unlock()
			return
		}
	}
	s.markAppliedLocked(key)
	s.mu.Unlock()
	if events, ok := s.store.(storage.GameEventRepository); ok {
		at := time.Now().UTC()
		for _, point := range []struct {
			owner string
			value rating.Rating
		}{{hostID, updatedHost}, {guestID, updatedGuest}} {
			payload, _ := json.Marshal(ratingHistoryEvent{OwnerID: point.owner, Variant: chess.NormalizeVariant(variant),
				Rating: int(math.Round(point.value.Rating)), Deviation: int(math.Round(point.value.Deviation)), At: at})
			_ = events.AppendGameEvent(storage.GameEvent{GameID: room.ID, Type: "rating.history", Payload: string(payload), CreatedAt: at})
		}
	}
}

func handleRatingsMe(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	if requestCanceled(w, r) {
		return
	}
	var req AuthRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, RatingsResponse{Error: "invalid JSON"})
		return
	}
	user, err := mgr.Accounts().Current(requestToken(r, req.Token))
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, RatingsResponse{Error: "Bu işlem için giriş yapılmalı"})
		return
	}
	writeJSON(w, http.StatusOK, RatingsResponse{
		OK: true, UserID: user.ID, Username: user.Username, Ratings: mgr.Ratings().All(user.ID),
	})
}

func handleRatingsPublic(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	if requestCanceled(w, r) {
		return
	}
	userID := strings.TrimSpace(r.URL.Query().Get("userId"))
	username := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("username")))
	if mgr.Store() == nil {
		writeJSON(w, http.StatusServiceUnavailable, RatingsResponse{Error: "ratings unavailable"})
		return
	}
	user, found, err := mgr.Accounts().Find(userID, username)
	if err != nil || !found {
		writeJSON(w, http.StatusNotFound, RatingsResponse{Error: "user not found"})
		return
	}
	writeJSON(w, http.StatusOK, RatingsResponse{
		OK: true, UserID: user.ID, Username: user.Username, Ratings: mgr.Ratings().All(user.ID),
	})
}

// AnalyticsBucket is one grouped statistic. SampleSize is always reported so
// a small sample can never be mistaken for a reliable skill estimate.
type AnalyticsBucket struct {
	Key        string `json:"key"`
	Games      int    `json:"games"`
	Wins       int    `json:"wins"`
	Draws      int    `json:"draws"`
	Losses     int    `json:"losses"`
	Points     int    `json:"points"`
	SampleSize int    `json:"sampleSize"`
}

type AccuracyPoint struct {
	Label      string  `json:"label"`
	Estimated  float64 `json:"estimated"`
	SampleSize int     `json:"sampleSize"`
}

type AnalyticsResponse struct {
	OK            bool              `json:"ok"`
	Error         string            `json:"error,omitempty"`
	OwnerID       string            `json:"ownerId,omitempty"`
	Overall       AnalyticsBucket   `json:"overall"`
	ByVariant     []AnalyticsBucket `json:"byVariant"`
	ByColor       []AnalyticsBucket `json:"byColor"`
	ByTimeControl []AnalyticsBucket `json:"byTimeControl"`
	ByECO         []AnalyticsBucket `json:"byECO"`
	Ratings       []RatingDTO       `json:"ratings"`
	AccuracyTrend []AccuracyPoint   `json:"accuracyTrend"`
	Note          string            `json:"note"`
}

var (
	analyticsECO = regexp.MustCompile(`\[ECO\s+"([^"]*)"\]`)
	analyticsTC  = regexp.MustCompile(`\[TimeControl\s+"([^"]*)"\]`)
)

func analyticsBucket(key string) *AnalyticsBucket { return &AnalyticsBucket{Key: key} }

func (b *AnalyticsBucket) add(result string, points int) {
	b.Games++
	b.SampleSize++
	b.Points += points
	switch result {
	case "1-0":
		b.Wins++
	case "0-1":
		b.Losses++
	default:
		b.Draws++
	}
}

func sortedBuckets(m map[string]*AnalyticsBucket) []AnalyticsBucket {
	out := make([]AnalyticsBucket, 0, len(m))
	for _, b := range m {
		b.SampleSize = b.Games
		out = append(out, *b)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Games != out[j].Games {
			return out[i].Games > out[j].Games
		}
		return out[i].Key < out[j].Key
	})
	return out
}

// handleAnalytics aggregates archived games and ratings for one caller. Every
// figure is labelled with its sample size; the response explicitly says these
// are estimates from limited samples, not objective skill measurements.
func handleAnalytics(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	owner := repertoireOwner(r, mgr, "")
	resp := AnalyticsResponse{
		OK: true, OwnerID: owner,
		Overall:   *analyticsBucket("overall"),
		ByVariant: []AnalyticsBucket{}, ByColor: []AnalyticsBucket{},
		ByTimeControl: []AnalyticsBucket{}, ByECO: []AnalyticsBucket{},
		Ratings: []RatingDTO{}, AccuracyTrend: []AccuracyPoint{},
		Note: "İstatistikler sınırlı örneklemeye dayalı tahminlerdir; nesnel beceri ölçümü değildir.",
	}
	variants, colors, controls, ecos := map[string]*AnalyticsBucket{}, map[string]*AnalyticsBucket{}, map[string]*AnalyticsBucket{}, map[string]*AnalyticsBucket{}
	get := func(m map[string]*AnalyticsBucket, key string) *AnalyticsBucket {
		if m[key] == nil {
			m[key] = analyticsBucket(key)
		}
		return m[key]
	}
	if store := mgr.Store(); store != nil {
		games, err := store.ListGames()
		if err == nil {
			for _, game := range games {
				color := ""
				if game.WhiteID == owner {
					color = "white"
				} else if game.BlackID == owner {
					color = "black"
				} else {
					continue
				}
				points := 0
				switch game.Result {
				case "1-0":
					if color == "white" {
						points = 1
					}
				case "0-1":
					if color == "black" {
						points = 1
					}
				default:
					points = 0
				}
				resp.Overall.add(game.Result, points)
				get(variants, game.Variant).add(game.Result, points)
				get(colors, color).add(game.Result, points)
				tc := "casual"
				if m := analyticsTC.FindStringSubmatch(game.PGN); len(m) > 1 && m[1] != "" {
					tc = m[1]
				}
				get(controls, tc).add(game.Result, points)
				eco := "-"
				if m := analyticsECO.FindStringSubmatch(game.PGN); len(m) > 1 && m[1] != "" {
					eco = m[1]
				}
				get(ecos, eco).add(game.Result, points)
			}
		}
		ratings, err := store.ListRatings(owner)
		if err == nil {
			for _, rec := range ratings {
				// Round exactly like RatingService.All: truncating here
				// disagreed with /api/ratings/me by up to a point
				// (MINIPRO-6).
				resp.Ratings = append(resp.Ratings, RatingDTO{
					Variant: rec.Variant, Rating: int(math.Round(rec.Rating)),
					Deviation: int(math.Round(rec.Deviation)), Volatility: rec.Volatility,
				})
			}
		}
		sort.Slice(resp.Ratings, func(i, j int) bool { return resp.Ratings[i].Variant < resp.Ratings[j].Variant })
		if progress, found, err := store.GetPuzzleProgress(owner); err == nil && found {
			resp.AccuracyTrend = append(resp.AccuracyTrend, AccuracyPoint{
				Label: "puzzle rating (estimate)", Estimated: progress.Rating,
				SampleSize: len(progress.SolvedIDs),
			})
		}
	}
	resp.Overall.SampleSize = resp.Overall.Games
	resp.ByVariant = sortedBuckets(variants)
	resp.ByColor = sortedBuckets(colors)
	resp.ByTimeControl = sortedBuckets(controls)
	resp.ByECO = sortedBuckets(ecos)
	writeJSON(w, http.StatusOK, resp)
}
