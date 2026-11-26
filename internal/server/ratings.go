package server

import (
	"math"
	"net/http"
	"strings"
	"sync"

	"go-satranc/internal/chess"
	"go-satranc/internal/rating"
	"go-satranc/internal/storage"
)

// ratedVariants is the complete set of per-variant rating pools. Keeping the
// pools separate avoids mixing skill estimates across rule sets.
var ratedVariants = []string{
	string(chess.VariantStandard), string(chess.VariantChess960),
	string(chess.VariantThreeCheck), string(chess.VariantKOTH),
	string(chess.VariantAtomic),
}

// RatingService stores one Glicko-2 rating per user and variant.
type RatingService struct {
	store storage.RatingRepository
	users storage.UserRepository
	mu    sync.Mutex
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
		Deviation: updated.Deviation, Volatility: updated.Volatility,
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
func (s *RatingService) RecordRoomResult(room *Room, result chess.Result) {
	if s == nil || room == nil || !result.Over {
		return
	}
	room.mu.Lock()
	hostID, guestID := "", ""
	variant := room.Settings.Variant
	if room.Host != nil {
		hostID = room.Host.ID
	}
	if room.Guest != nil {
		guestID = room.Guest.ID
	}
	hostColor := hostColor(room)
	room.mu.Unlock()
	if !s.isUser(hostID) || !s.isUser(guestID) {
		return
	}
	hostRating := s.Get(hostID, variant)
	guestRating := s.Get(guestID, variant)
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
	s.Record(hostID, variant, rating.Outcome{Opponent: guestRating, Score: hostScore})
	s.Record(guestID, variant, rating.Outcome{Opponent: hostRating, Score: guestScore})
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
	user, err := mgr.Accounts().Current(req.Token)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, RatingsResponse{Error: "authentication required"})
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
