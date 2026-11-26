package server

import (
	"net/http"
	"strconv"
	"strings"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
)

// OpeningMoveStats combines ECO book data with saved-game statistics.
type OpeningMoveStats struct {
	UCI   string `json:"uci"`
	SAN   string `json:"san"`
	Code  string `json:"code,omitempty"`
	Name  string `json:"name,omitempty"`
	Games int    `json:"games"`
	White int    `json:"white"`
	Draw  int    `json:"draw"`
	Black int    `json:"black"`
}

// OpeningExplorerResponse is the opening explorer payload.
type OpeningExplorerResponse struct {
	OK    bool               `json:"ok"`
	Error string             `json:"error,omitempty"`
	FEN   string             `json:"fen"`
	Moves []OpeningMoveStats `json:"moves"`
}

func fenPrefix(fen string) string {
	fields := strings.Fields(fen)
	if len(fields) < 4 {
		return ""
	}
	return strings.Join(fields[:4], "|")
}

func fenPly(fen string) int {
	fields := strings.Fields(fen)
	if len(fields) < 2 {
		return 0
	}
	full, _ := strconv.Atoi(fields[5])
	if full < 1 {
		full = 1
	}
	ply := (full - 1) * 2
	if fields[1] == "b" {
		ply++
	}
	return ply
}

func resultBucket(result string) string {
	switch result {
	case "1-0":
		return "white"
	case "0-1":
		return "black"
	default:
		return "draw"
	}
}

func handleOpeningExplorer(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	fen := strings.TrimSpace(r.URL.Query().Get("fen"))
	if fen == "" {
		p := chess.NewGame()
		fen = p.FEN()
	}
	if err := chess.ValidateFEN(fen); err != nil {
		writeJSON(w, http.StatusBadRequest, OpeningExplorerResponse{Error: err.Error()})
		return
	}
	target := fenPrefix(fen)
	ply := fenPly(fen)
	stats := make(map[string]*OpeningMoveStats)
	for _, m := range ai.OpeningMoves(fen) {
		stats[m.UCI] = &OpeningMoveStats{UCI: m.UCI, SAN: m.SAN, Code: m.Code, Name: m.Name}
	}
	if mgr.Store() != nil {
		games, err := mgr.Store().ListGames()
		if err == nil {
			for _, rec := range games {
				parsed, err := chess.ParsePGN(rec.PGN)
				if err != nil {
					continue
				}
				pos := chess.NewGame()
				for i := 0; i < ply && i < len(parsed.Moves); i++ {
					chess.MakeMove(&pos, parsed.Moves[i])
				}
				if fenPrefix(pos.FEN()) != target || len(parsed.Moves) <= ply {
					continue
				}
				next := moveToUCI(parsed.Moves[ply])
				s, ok := stats[next]
				if !ok {
					s = &OpeningMoveStats{UCI: next, SAN: chess.MoveToSAN(&pos, parsed.Moves[ply])}
					stats[next] = s
				}
				s.Games++
				bucket := resultBucket(rec.Result)
				switch bucket {
				case "white":
					s.White++
				case "black":
					s.Black++
				default:
					s.Draw++
				}
			}
		}
	}
	out := make([]OpeningMoveStats, 0, len(stats))
	for _, s := range stats {
		out = append(out, *s)
	}
	writeJSON(w, http.StatusOK, OpeningExplorerResponse{OK: true, FEN: fen, Moves: out})
}
