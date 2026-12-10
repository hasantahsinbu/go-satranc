package server

import (
	"encoding/json"
	"math"
	"net/http"
	"sort"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

type RatingHistoryPoint struct {
	GameID    string    `json:"gameId,omitempty"`
	Variant   string    `json:"variant"`
	Rating    int       `json:"rating"`
	Deviation int       `json:"deviation"`
	At        time.Time `json:"at"`
	Current   bool      `json:"current,omitempty"`
}

type ProgressWDL struct {
	Games  int `json:"games"`
	Wins   int `json:"wins"`
	Draws  int `json:"draws"`
	Losses int `json:"losses"`
}

type VariantPerformance struct {
	Variant string  `json:"variant"`
	Games   int     `json:"games"`
	Wins    int     `json:"wins"`
	Draws   int     `json:"draws"`
	Losses  int     `json:"losses"`
	WinRate float64 `json:"winRate"`
}

type ProgressResponse struct {
	OK            bool                 `json:"ok"`
	Error         string               `json:"error,omitempty"`
	OwnerID       string               `json:"ownerId,omitempty"`
	RatingHistory []RatingHistoryPoint `json:"ratingHistory"`
	Results       ProgressWDL          `json:"results"`
	Variants      []VariantPerformance `json:"variants"`
	RatingNote    string               `json:"ratingNote"`
}

type ratingHistoryEvent struct {
	OwnerID   string    `json:"ownerId"`
	Variant   string    `json:"variant"`
	Rating    int       `json:"rating"`
	Deviation int       `json:"deviation"`
	At        time.Time `json:"at"`
}

func ratedParticipant(store storage.Store, id string) bool {
	if store == nil || id == "" {
		return false
	}
	_, found, err := store.GetUser(id)
	return err == nil && found
}

func abortedGameRecord(rec storage.GameRecord) bool {
	var snapshot struct {
		Result chess.Result
	}
	if json.Unmarshal([]byte(rec.SnapshotJSON), &snapshot) == nil {
		return snapshot.Result.Over && snapshot.Result.Reason == "game aborted"
	}
	return false
}

// handleProgress returns only the authenticated account's rated history. Guest
// and single-player games are excluded, as are aborted/unfinished records.
func handleProgress(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	owner, ok := exportIdentity(r, mgr)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, ProgressResponse{Error: "Bu işlem için giriş yapılmalı"})
		return
	}
	if mgr.Store() == nil {
		writeJSON(w, http.StatusServiceUnavailable, ProgressResponse{Error: "storage unavailable"})
		return
	}
	response := ProgressResponse{OK: true, OwnerID: owner, RatingHistory: []RatingHistoryPoint{}, Variants: []VariantPerformance{},
		RatingNote: "Rating points are persisted after rated games; a current-only point is marked when no history exists."}
	games, err := mgr.Store().ListGames()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, ProgressResponse{Error: "storage error"})
		return
	}
	sort.Slice(games, func(i, j int) bool {
		if !games[i].UpdatedAt.Equal(games[j].UpdatedAt) {
			return games[i].UpdatedAt.Before(games[j].UpdatedAt)
		}
		return games[i].ID < games[j].ID
	})
	variants := make(map[string]*VariantPerformance)
	for _, game := range games {
		color := ""
		if game.WhiteID == owner {
			color = "white"
		} else if game.BlackID == owner {
			color = "black"
		} else {
			continue
		}
		if !ratedParticipant(mgr.Store(), game.WhiteID) || !ratedParticipant(mgr.Store(), game.BlackID) || abortedGameRecord(game) {
			continue
		}
		outcome := ""
		switch game.Result {
		case "1-0":
			if color == "white" {
				outcome = "win"
			} else {
				outcome = "loss"
			}
		case "0-1":
			if color == "black" {
				outcome = "win"
			} else {
				outcome = "loss"
			}
		case "1/2-1/2":
			outcome = "draw"
		default:
			continue
		}
		response.Results.Games++
		variant := chess.NormalizeVariant(game.Variant)
		bucket := variants[variant]
		if bucket == nil {
			bucket = &VariantPerformance{Variant: variant}
			variants[variant] = bucket
		}
		bucket.Games++
		switch outcome {
		case "win":
			response.Results.Wins++
			bucket.Wins++
		case "loss":
			response.Results.Losses++
			bucket.Losses++
		default:
			response.Results.Draws++
			bucket.Draws++
		}
		events, eventErr := mgr.Store().GameEvents(game.ID)
		if eventErr != nil {
			continue
		}
		for _, event := range events {
			if event.Type != "rating.history" {
				continue
			}
			var point ratingHistoryEvent
			if json.Unmarshal([]byte(event.Payload), &point) != nil || point.OwnerID != owner {
				continue
			}
			response.RatingHistory = append(response.RatingHistory, RatingHistoryPoint{
				GameID: game.ID, Variant: chess.NormalizeVariant(point.Variant), Rating: point.Rating,
				Deviation: point.Deviation, At: point.At,
			})
		}
	}
	for _, bucket := range variants {
		if bucket.Games > 0 {
			bucket.WinRate = math.Round(float64(bucket.Wins)*10000/float64(bucket.Games)) / 100
		}
		response.Variants = append(response.Variants, *bucket)
	}
	sort.Slice(response.Variants, func(i, j int) bool { return response.Variants[i].Variant < response.Variants[j].Variant })
	if len(response.RatingHistory) == 0 {
		ratings, listErr := mgr.Store().ListRatings(owner)
		if listErr == nil {
			for _, current := range ratings {
				response.RatingHistory = append(response.RatingHistory, RatingHistoryPoint{
					Variant: chess.NormalizeVariant(current.Variant), Rating: int(math.Round(current.Rating)),
					Deviation: int(math.Round(current.Deviation)), At: current.UpdatedAt, Current: true,
				})
			}
		}
	}
	sort.Slice(response.RatingHistory, func(i, j int) bool {
		if !response.RatingHistory[i].At.Equal(response.RatingHistory[j].At) {
			return response.RatingHistory[i].At.Before(response.RatingHistory[j].At)
		}
		if response.RatingHistory[i].Variant != response.RatingHistory[j].Variant {
			return response.RatingHistory[i].Variant < response.RatingHistory[j].Variant
		}
		return response.RatingHistory[i].GameID < response.RatingHistory[j].GameID
	})
	writeJSON(w, http.StatusOK, response)
}
