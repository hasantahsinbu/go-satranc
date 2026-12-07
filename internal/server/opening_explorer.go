package server

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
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
	// BookWeight/BookSource surface Polyglot weights alongside saved-game
	// statistics. Zero means the move is not in the book.
	BookWeight int    `json:"bookWeight,omitempty"`
	BookSource string `json:"bookSource,omitempty"`
	// Continuations expose aggregate reference counts only. Private game IDs
	// are never serialized by this public endpoint.
	Continuations []ContinuationStats `json:"continuations,omitempty"`
}

type ContinuationStats struct {
	UCI   string `json:"uci"`
	SAN   string `json:"san"`
	Games int    `json:"games"`
}

// OpeningExplorerResponse is the opening explorer payload.
type OpeningExplorerResponse struct {
	OK         bool               `json:"ok"`
	Error      string             `json:"error,omitempty"`
	FEN        string             `json:"fen"`
	Code       string             `json:"code,omitempty"`
	Name       string             `json:"name,omitempty"`
	SampleSize int                `json:"sampleSize"`
	Moves      []OpeningMoveStats `json:"moves"`
	Book       *BookInfoDTO       `json:"book,omitempty"`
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

// The explorer once reparsed every stored PGN on each request. Cache parsed
// statistics by position plus a cheap store signature derived from game
// metadata; new or updated games invalidate the entry automatically.
var (
	explorerMu    sync.Mutex
	explorerCache = make(map[string]OpeningExplorerResponse)
)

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
	var games []storage.GameRecord
	signature := ""
	if mgr.Store() != nil {
		stored, err := mgr.Store().ListGames()
		if err == nil {
			games = stored
			var b strings.Builder
			for _, rec := range stored {
				b.WriteString(rec.ID)
				b.WriteString(rec.UpdatedAt.String())
			}
			signature = b.String()
		}
	}
	cacheKey := fen + "\x00" + signature
	explorerMu.Lock()
	if cached, ok := explorerCache[cacheKey]; ok {
		explorerMu.Unlock()
		writeJSON(w, http.StatusOK, cached)
		return
	}
	explorerMu.Unlock()
	stats := make(map[string]*OpeningMoveStats)
	for _, m := range ai.OpeningMoves(fen) {
		stats[m.UCI] = &OpeningMoveStats{UCI: m.UCI, SAN: m.SAN, Code: m.Code, Name: m.Name}
	}
	if len(games) > 0 {
		{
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
				if len(parsed.Moves) > ply+1 {
					contUCI := moveToUCI(parsed.Moves[ply+1])
					found := false
					for i := range s.Continuations {
						if s.Continuations[i].UCI == contUCI {
							s.Continuations[i].Games++
							found = true
							break
						}
					}
					if !found {
						s.Continuations = append(s.Continuations, ContinuationStats{
							UCI: contUCI, Games: 1,
						})
					}
				}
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
	for _, s := range out {
		sort.Slice(s.Continuations, func(i, j int) bool {
			if s.Continuations[i].Games != s.Continuations[j].Games {
				return s.Continuations[i].Games > s.Continuations[j].Games
			}
			return s.Continuations[i].UCI < s.Continuations[j].UCI
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Games != out[j].Games {
			return out[i].Games > out[j].Games
		}
		return out[i].UCI < out[j].UCI
	})
	sample := 0
	for _, s := range out {
		sample += s.Games
	}
	response := OpeningExplorerResponse{OK: true, FEN: fen, Moves: out, SampleSize: sample}
	if pos, err := chess.FromFEN(fen); err == nil {
		book := bookInfoFor(&pos)
		response.Book = book
		if book != nil && book.Found {
			seen := make(map[string]bool, len(out))
			for i := range out {
				seen[out[i].UCI] = true
				for _, bm := range book.Moves {
					if bm.UCI == out[i].UCI {
						out[i].BookWeight = bm.Weight
						out[i].BookSource = book.Source
					}
				}
			}
			for _, bm := range book.Moves {
				if seen[bm.UCI] {
					continue
				}
				out = append(out, OpeningMoveStats{
					UCI: bm.UCI, SAN: bm.SAN, BookWeight: bm.Weight, BookSource: book.Source,
				})
			}
			response.Moves = out
		}
	}
	// ECO metadata comes only from the verified local lookup table.
	if opening, ok := ai.LookupOpening(fen); ok {
		response.Code = opening.Code
		response.Name = opening.Name
	}
	explorerMu.Lock()
	if len(explorerCache) > 64 {
		explorerCache = make(map[string]OpeningExplorerResponse)
	}
	explorerCache[cacheKey] = response
	explorerMu.Unlock()
	writeJSON(w, http.StatusOK, response)
}
