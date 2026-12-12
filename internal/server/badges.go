package server

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

// Badge is one award in the deterministic badge engine. Predicates are evaluated only
// from server-verified events. Client progress, replayed event IDs and forged
// timestamps cannot unlock an award.
type Badge struct {
	ID            string `json:"id"`
	NameTR        string `json:"nameTr"`
	DescriptionTR string `json:"descriptionTr"`
	Predicate     string `json:"predicate"`
}

type BadgeEvent struct {
	ID       string    `json:"id"`
	UserID   string    `json:"userId"`
	Type     string    `json:"type"`
	At       time.Time `json:"at"`
	Verified bool      `json:"verified"`
	Value    int       `json:"value,omitempty"`
}

type BadgeAward struct {
	ID       string    `json:"id"`
	UserID   string    `json:"userId"`
	BadgeID  string    `json:"badgeId"`
	Unlocked time.Time `json:"unlocked"`
	Proof    string    `json:"proof"`
}

var badgeCatalog = []Badge{
	{ID: "ilk-zafer", NameTR: "İlk Zafer", DescriptionTR: "Doğrulanmış bir oyun kazandınız.", Predicate: "verified win >= 1"},
	{ID: "seri-uc", NameTR: "Üçlü Seri", DescriptionTR: "Üç doğrulanmış galibiyet serisi yaptınız.", Predicate: "verified win streak >= 3"},
	{ID: "bulmaca-ustasi", NameTR: "Bulmaca Ustası", DescriptionTR: "On doğrulanmış bulmacayı çözdünüz.", Predicate: "verified puzzle solved >= 10"},
	{ID: "ders-tamamla", NameTR: "Ders Tamamlandı", DescriptionTR: "Bir dersin tüm adımlarını tamamladınız.", Predicate: "verified lesson complete >= 1"},
}

// EvaluateBadges computes awards from a verified event stream. Only events
// with Verified=true, a non-empty ID and a non-future timestamp are counted;
// duplicate IDs are collapsed deterministically.
func EvaluateBadges(userID string, now time.Time, events []BadgeEvent) []BadgeAward {
	seen := map[string]bool{}
	wins, streak, bestStreak, puzzles, lessons := 0, 0, 0, 0, 0
	sorted := append([]BadgeEvent(nil), events...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].At.Equal(sorted[j].At) {
			return sorted[i].ID < sorted[j].ID
		}
		return sorted[i].At.Before(sorted[j].At)
	})
	for _, ev := range sorted {
		if ev.UserID != userID || !ev.Verified || ev.ID == "" || seen[ev.ID] {
			continue
		}
		if ev.At.After(now) {
			continue
		}
		seen[ev.ID] = true
		switch ev.Type {
		case "game.win":
			wins++
			streak++
			if streak > bestStreak {
				bestStreak = streak
			}
		case "game.loss", "game.draw":
			streak = 0
		case "puzzle.solved":
			puzzles++
		case "lesson.complete":
			lessons++
		}
	}
	counts := map[string]int{
		"ilk-zafer": wins, "seri-uc": bestStreak, "bulmaca-ustasi": puzzles, "ders-tamamla": lessons,
	}
	out := []BadgeAward{}
	for _, badge := range badgeCatalog {
		if counts[badge.ID] <= 0 {
			continue
		}
		threshold := 1
		if badge.ID == "seri-uc" {
			threshold = 3
		}
		if badge.ID == "bulmaca-ustasi" {
			threshold = 10
		}
		if counts[badge.ID] < threshold {
			continue
		}
		proofData := fmt.Sprintf("%s|%s|%d", userID, badge.ID, counts[badge.ID])
		sum := sha256.Sum256([]byte(proofData))
		out = append(out, BadgeAward{
			ID: badge.ID + "-" + hex.EncodeToString(sum[:])[:12], UserID: userID,
			BadgeID: badge.ID, Unlocked: now, Proof: hex.EncodeToString(sum[:]),
		})
	}
	return out
}

// verifiedBadgeEvents derives badge inputs exclusively from durable server
// state. Client events, timestamps and progress flags cannot reach it.
func verifiedBadgeEvents(mgr *Manager, userID string) []BadgeEvent {
	events := []BadgeEvent{}
	if mgr == nil || mgr.Store() == nil {
		return events
	}
	games, _ := mgr.Store().ListGames()
	for _, game := range games {
		if game.WhiteID != userID && game.BlackID != userID {
			continue
		}
		typ := "game.draw"
		if game.Result == "1-0" && game.WhiteID == userID || game.Result == "0-1" && game.BlackID == userID {
			typ = "game.win"
		} else if game.Result != "1/2-1/2" {
			typ = "game.loss"
		}
		events = append(events, BadgeEvent{
			ID: "game-" + game.ID, UserID: userID, Type: typ,
			At: game.UpdatedAt, Verified: true,
		})
	}
	sessions, _ := mgr.Store().ListRushSessions(userID)
	for _, session := range sessions {
		if session.Status != "finished" && session.Status != "expired" {
			continue
		}
		for _, ev := range session.Events {
			if ev.Outcome == "solved" {
				events = append(events, BadgeEvent{
					ID: "rush-" + session.ID + "-" + ev.EventID, UserID: userID,
					Type: "puzzle.solved", At: ev.At, Verified: true,
				})
			}
		}
	}
	return events
}

type badgeRequest struct {
	UserID       string       `json:"userId"`
	Events       []BadgeEvent `json:"events"`
	SessionToken string       `json:"sessionToken"`
}

type badgeResponse struct {
	OK     bool         `json:"ok"`
	Error  string       `json:"error,omitempty"`
	Badges []Badge      `json:"badges,omitempty"`
	Awards []BadgeAward `json:"awards,omitempty"`
}

func handleBadgeCatalog(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, badgeResponse{OK: true, Badges: badgeCatalog})
}

func handleBadgeEvaluate(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req badgeRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, badgeResponse{Error: "invalid JSON"})
		return
	}
	token := req.SessionToken
	if token == "" {
		if cookie, err := r.Cookie(sessionCookieName); err == nil {
			token = cookie.Value
		}
	}
	identity := IdentityFromToken(mgr.Sessions(), token)
	if identity == "" || (req.UserID != "" && identity != req.UserID) {
		writeJSON(w, http.StatusForbidden, badgeResponse{Error: "Bu işlem için giriş yapılmalı"})
		return
	}
	// Never trust a client-supplied `verified` flag: rebuild the event stream
	// from server records only. The request body is accepted for backwards
	// compatibility but its events are discarded.
	verified := verifiedBadgeEvents(mgr, identity)
	awards := EvaluateBadges(identity, time.Now().UTC(), verified)
	for _, award := range awards {
		Audit(identity, "badge.unlock", map[string]any{"badgeId": award.BadgeID, "proof": award.Proof})
	}
	writeJSON(w, http.StatusOK, badgeResponse{OK: true, Awards: awards})
}

// badgeSessionProof binds a lesson completion to a verified session id so a
// client cannot forge progress with an arbitrary string.
func badgeSessionProof(sessionID string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(sessionID)))
	return hex.EncodeToString(sum[:])
}
