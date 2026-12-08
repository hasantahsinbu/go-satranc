package server

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/coach"
)

type coachReportRequest struct {
	GameID  string `json:"gameId,omitempty"`
	PGN     string `json:"pgn,omitempty"`
	Locale  string `json:"locale,omitempty"`
	Variant string `json:"variant,omitempty"`
}

type coachCacheEntry struct {
	hash string
	rep  coach.Report
}

// HandleCoachReport builds the deterministic Turkish report. Game IDs are
// owner-authorized; a bounded PGN body works without an owner. Reports are
// recomputed (or served from a bounded content-hash cache) and never persisted.
func HandleCoachReport(mgr *Manager) http.HandlerFunc {
	var mu sync.Mutex
	cache := make(map[string]coachCacheEntry)
	order := []string{}
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, APIError{Error: "method not allowed"})
			return
		}
		var req coachReportRequest
		if err := decode(r, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid JSON"})
			return
		}
		if strings.TrimSpace(req.GameID) == "" && strings.TrimSpace(req.PGN) == "" {
			writeJSON(w, http.StatusBadRequest, APIError{Error: "gameId or pgn required"})
			return
		}
		if len(req.PGN) > 512*1024 {
			writeJSON(w, http.StatusBadRequest, APIError{Error: "PGN too large"})
			return
		}
		locale := strings.ToLower(strings.TrimSpace(req.Locale))
		if locale == "" {
			locale = "tr"
		}
		var cr coach.Request
		if strings.TrimSpace(req.GameID) != "" {
			g, ok := mgr.Get(req.GameID)
			if !ok {
				writeJSON(w, http.StatusNotFound, APIError{Error: "game not found"})
				return
			}
			if !authorizeGame(mgr, r, g, "") {
				writeJSON(w, http.StatusForbidden, APIError{Error: "game owner required"})
				return
			}
			g.mu.Lock()
			cr = coach.Request{GameID: g.ID, StartFEN: g.initialFEN, Moves: append([]chess.Move(nil), g.history...),
				SANs: append([]string(nil), g.san...), Variant: g.pos.Variant,
				ECO: g.opening.Code, Opening: openingNameFor(g)}
			cr.White, cr.Black = coachNames(g)
			cr.Result = coachResult(g.result)
			g.mu.Unlock()
		} else {
			parsed, err := chess.ParsePGN(req.PGN)
			if err != nil {
				writeJSON(w, http.StatusUnprocessableEntity, APIError{Error: "PGN could not be replayed"})
				return
			}
			cr = coach.Request{StartFEN: parsed.StartFEN, Moves: parsed.Moves, SANs: parsed.SANs,
				Variant: parsed.Variant, White: parsed.Tags["White"], Black: parsed.Tags["Black"],
				Result: parsed.Tags["Result"], ECO: parsed.Tags["ECO"], Opening: parsed.Tags["Opening"]}
		}
		if len(cr.Moves) == 0 {
			writeJSON(w, http.StatusUnprocessableEntity, APIError{Error: "no reportable game"})
			return
		}
		if len(cr.Moves) > coach.MaxPlies {
			cr.Moves = cr.Moves[:coach.MaxPlies]
			cr.SANs = cr.SANs[:coach.MaxPlies]
		}
		rep := coach.Build(cr)
		rep.GeneratedAt = time.Now().UTC()
		// Cache by content hash + version + locale. Ownership was checked
		// before this point, and the cached value contains no private chat.
		key := rep.ContentHash + "|" + coach.Version + "|" + locale
		mu.Lock()
		if entry, ok := cache[key]; ok {
			rep = entry.rep
			rep.GeneratedAt = time.Now().UTC()
		} else {
			cache[key] = coachCacheEntry{hash: rep.ContentHash, rep: rep}
			order = append(order, key)
			if len(order) > 64 {
				delete(cache, order[0])
				order = order[1:]
			}
		}
		mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": rep.Version,
			"gameId": rep.GameID, "players": map[string]any{"white": rep.White, "black": rep.Black,
				"whiteElo": rep.WhiteElo, "blackElo": rep.BlackElo},
			"result": rep.Result, "opening": map[string]any{"eco": rep.OpeningECO, "name": rep.OpeningName},
			"accuracy":   map[string]any{"white": rep.WhiteAccuracy, "black": rep.BlackAccuracy},
			"keyMoments": rep.KeyMoments, "summary": rep.Summary, "features": rep.Features,
			"truncated": rep.Truncated, "contentHash": rep.ContentHash, "generatedAt": rep.GeneratedAt})
	}
}

func coachNames(g *Game) (string, string) {
	if g.multiplayer {
		if g.playerColor == chess.Black {
			return "Guest", "Host"
		}
		return "Host", "Guest"
	}
	if g.playerColor == chess.Black {
		return "Engine", "Human"
	}
	return "Human", "Engine"
}

func coachResult(res chess.Result) string {
	if !res.Over {
		return "*"
	}
	if res.Winner == chess.White {
		return "1-0"
	}
	if res.Winner == chess.Black {
		return "0-1"
	}
	return "1/2-1/2"
}

func openingNameFor(g *Game) string {
	if g.opening.Name != "" {
		return g.opening.Name
	}
	return ""
}
