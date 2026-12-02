package server

import (
	"sort"
	"strconv"

	"go-satranc/internal/chess"
	"go-satranc/internal/realtime"
)

// pairSwissLocked creates one Swiss round from the waiting players. The
// caller holds ArenaManager.mu (write).
func (m *ArenaManager) pairSwissLocked(a *Arena, waiting []*arenaPlayer) {
	players := make([]SwissPlayer, 0, len(waiting))
	for _, p := range waiting {
		players = append(players, SwissPlayer{ID: p.ID, Score: p.Score, GamesPlayed: p.GamesPlayed})
	}
	played := map[string]bool{}
	whiteCounts := map[string]int{}
	for _, pair := range a.Pairings {
		played[pairKey(pair.White, pair.Black)] = true
		whiteCounts[pair.White]++
	}
	pairs, bye := swissPairing(players, played, whiteCounts)
	if bye != "" {
		if p := a.Players[bye]; p != nil {
			if a.Byes == nil {
				a.Byes = make(map[string]bool)
			}
			if !a.Byes[bye] {
				p.Score += arenaWinPoints
				p.GamesPlayed++
				a.Byes[bye] = true
			}
			p.Status = "waiting"
		}
	}
	for _, pair := range pairs {
		white, black := a.Players[pair.White], a.Players[pair.Black]
		if white == nil || black == nil {
			continue
		}
		room, hostID := m.rooms.CreateWithVisibility(a.Settings, chess.White, false)
		room.mu.Lock()
		hostToken := room.Host.Token
		room.mu.Unlock()
		newPair := &arenaPairing{
			ID: realtime.RoomID(), White: white.ID, Black: black.ID, RoomID: room.ID,
			WhiteClientID: hostID, WhiteToken: hostToken,
		}
		a.Pairings = append(a.Pairings, newPair)
		white.Status, black.Status = "playing", "playing"
		white.LastOpponent, black.LastOpponent = black.ID, white.ID
		payload := map[string]any{"arenaId": a.ID, "roomId": room.ID, "white": white.ID, "black": black.ID}
		m.transport.Publish(room.ID, realtime.NewEvent("arena_pairing", room.ID, payload))
		m.transport.Publish("arena:"+a.ID, realtime.NewEvent("arena_pairing", "arena:"+a.ID, payload))
	}
}

// swissStateExtras builds tiebreaks and crosstable from finished pairings.
func swissStateExtras(a *Arena) (map[string]float64, map[string]int, map[string]map[string]string) {
	players := make([]SwissPlayer, 0, len(a.Players))
	for _, p := range a.Players {
		players = append(players, SwissPlayer{ID: p.ID, Score: p.Score, GamesPlayed: p.GamesPlayed})
	}
	results := make([]swissResult, 0, len(a.Pairings))
	for _, pair := range a.Pairings {
		if !pair.Finished {
			continue
		}
		results = append(results, swissResult{White: pair.White, Black: pair.Black, Result: pair.Result})
	}
	sb, bh := swissTiebreaks(players, results)
	return sb, bh, swissCrosstable(results)
}

// SwissPlayer is the minimal standings input required for Swiss pairing.
type SwissPlayer struct {
	ID          string
	Score       int
	GamesPlayed int
}

// swissPair is one pairing; White and Black are player IDs.
type swissPair struct {
	White string
	Black string
}

// swissPairing produces a deterministic score-group pairing. Already played
// pairs are skipped; colours are balanced using the supplied white counts.
// A lone lowest-ranked player receives a bye.
func swissPairing(players []SwissPlayer, played map[string]bool, whiteCounts map[string]int) (pairs []swissPair, bye string) {
	ordered := append([]SwissPlayer(nil), players...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].Score != ordered[j].Score {
			return ordered[i].Score > ordered[j].Score
		}
		if ordered[i].GamesPlayed != ordered[j].GamesPlayed {
			return ordered[i].GamesPlayed < ordered[j].GamesPlayed
		}
		return ordered[i].ID < ordered[j].ID
	})
	used := make([]bool, len(ordered))
	for i := range ordered {
		if used[i] {
			continue
		}
		best := -1
		bestDist := int(^uint(0) >> 1)
		for j := i + 1; j < len(ordered); j++ {
			if used[j] || played[pairKey(ordered[i].ID, ordered[j].ID)] {
				continue
			}
			dist := absInt(ordered[i].Score - ordered[j].Score)
			if dist < bestDist {
				best, bestDist = j, dist
			}
		}
		if best < 0 {
			bye = ordered[i].ID
			used[i] = true
			continue
		}
		first, second := ordered[i], ordered[best]
		if whiteCounts[first.ID] > whiteCounts[second.ID] ||
			(whiteCounts[first.ID] == whiteCounts[second.ID] && first.ID > second.ID) {
			first, second = second, first
		}
		pairs = append(pairs, swissPair{White: first.ID, Black: second.ID})
		whiteCounts[first.ID]++
		used[i], used[best] = true, true
	}
	return pairs, bye
}

// swissResult is one completed pairing used for tiebreak computation.
type swissResult struct {
	White  string
	Black  string
	Result string
}

func resultFor(result, player string) string {
	switch result {
	case "1-0":
		if player == "white" {
			return "1"
		}
		return "0"
	case "0-1":
		if player == "white" {
			return "0"
		}
		return "1"
	default:
		return "1/2"
	}
}

// swissTiebreaks returns Sonneborn-Berger and Buchholz values per player.
func swissTiebreaks(players []SwissPlayer, results []swissResult) (map[string]float64, map[string]int) {
	scores := map[string]int{}
	for _, p := range players {
		scores[p.ID] = p.Score
	}
	sb := map[string]float64{}
	bh := map[string]int{}
	for _, p := range players {
		sb[p.ID], bh[p.ID] = 0, 0
	}
	for _, r := range results {
		bh[r.White] += scores[r.Black]
		bh[r.Black] += scores[r.White]
		switch r.Result {
		case "1-0":
			sb[r.White] += float64(scores[r.Black])
		case "0-1":
			sb[r.Black] += float64(scores[r.White])
		default:
			sb[r.White] += float64(scores[r.Black]) / 2
			sb[r.Black] += float64(scores[r.White]) / 2
		}
	}
	return sb, bh
}

// swissCrosstable maps each player to each opponent and the result from the
// player's perspective ("1", "1/2" or "0").
func swissCrosstable(results []swissResult) map[string]map[string]string {
	out := map[string]map[string]string{}
	add := func(player, opponent, value string) {
		if out[player] == nil {
			out[player] = map[string]string{}
		}
		out[player][opponent] = value
	}
	for _, r := range results {
		add(r.White, r.Black, resultFor(r.Result, "white"))
		add(r.Black, r.White, resultFor(r.Result, "black"))
	}
	return out
}

// formatSwissTiebreak renders a tiebreak with a stable fixed precision.
func formatSwissTiebreak(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) }
