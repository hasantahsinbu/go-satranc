package server

import (
	"net/http"
	"sort"
	"strings"
)

// H2HScorecard is a head-to-head scorecard derived exclusively from durable game
// records. Duplicate/replayed archive entries are collapsed by game id so a
// replay cannot inflate a scorecard.
type H2HScorecard struct {
	PlayerA string   `json:"playerA"`
	PlayerB string   `json:"playerB"`
	WinsA   int      `json:"winsA"`
	WinsB   int      `json:"winsB"`
	Draws   int      `json:"draws"`
	Games   int      `json:"games"`
	Variant string   `json:"variant,omitempty"`
	GameIDs []string `json:"gameIds,omitempty"`
}

type h2hResponse struct {
	OK        bool           `json:"ok"`
	Error     string         `json:"error,omitempty"`
	Scorecard *H2HScorecard  `json:"scorecard,omitempty"`
	All       []H2HScorecard `json:"all,omitempty"`
}

func buildH2H(records []gameResultRecord, playerA, playerB, variant string) []H2HScorecard {
	type pairKey struct{ a, b, variant string }
	type acc struct {
		card H2HScorecard
		seen map[string]bool
	}
	cards := map[pairKey]*acc{}
	for _, rec := range records {
		if rec.whiteID == "" || rec.blackID == "" {
			continue
		}
		if variant != "" && rec.variant != variant {
			continue
		}
		a, b := rec.whiteID, rec.blackID
		if playerA != "" && playerB != "" {
			if !((a == playerA && b == playerB) || (a == playerB && b == playerA)) {
				continue
			}
			a, b = playerA, playerB
		}
		key := pairKey{a: a, b: b, variant: rec.variant}
		item := cards[key]
		if item == nil {
			item = &acc{card: H2HScorecard{PlayerA: a, PlayerB: b, Variant: rec.variant}, seen: map[string]bool{}}
			cards[key] = item
		}
		if item.seen[rec.id] {
			continue
		}
		item.seen[rec.id] = true
		item.card.Games++
		item.card.GameIDs = append(item.card.GameIDs, rec.id)
		switch rec.result {
		case "1-0":
			if rec.whiteID == a {
				item.card.WinsA++
			} else {
				item.card.WinsB++
			}
		case "0-1":
			if rec.blackID == a {
				item.card.WinsA++
			} else {
				item.card.WinsB++
			}
		default:
			item.card.Draws++
		}
	}
	out := []H2HScorecard{}
	for _, item := range cards {
		sort.Strings(item.card.GameIDs)
		out = append(out, item.card)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].PlayerA != out[j].PlayerA {
			return out[i].PlayerA < out[j].PlayerA
		}
		if out[i].PlayerB != out[j].PlayerB {
			return out[i].PlayerB < out[j].PlayerB
		}
		return out[i].Variant < out[j].Variant
	})
	return out
}

type gameResultRecord struct {
	id, whiteID, blackID, result, variant string
}

func handleHeadToHead(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	playerA := strings.TrimSpace(r.URL.Query().Get("playerA"))
	playerB := strings.TrimSpace(r.URL.Query().Get("playerB"))
	variant := strings.TrimSpace(r.URL.Query().Get("variant"))
	records := []gameResultRecord{}
	if mgr.Store() != nil {
		games, _ := mgr.Store().ListGames()
		for _, game := range games {
			records = append(records, gameResultRecord{
				id: game.ID, whiteID: game.WhiteID, blackID: game.BlackID,
				result: game.Result, variant: game.Variant,
			})
		}
	}
	cards := buildH2H(records, playerA, playerB, variant)
	resp := h2hResponse{OK: true, All: cards}
	if playerA != "" && playerB != "" && len(cards) > 0 {
		resp.Scorecard = &cards[0]
	}
	writeJSON(w, http.StatusOK, resp)
}
