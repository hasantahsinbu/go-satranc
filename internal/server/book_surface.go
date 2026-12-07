package server

import (
	"path/filepath"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
)

// BookMoveDTO is one weighted Polyglot continuation for a position.
type BookMoveDTO struct {
	UCI         string  `json:"uci"`
	SAN         string  `json:"san"`
	Weight      int     `json:"weight"`
	Probability float64 `json:"probability"`
}

// BookInfoDTO is the optional book payload surfaced on analysis endpoints.
// Path is always a basename so an external book's directory never leaks.
type BookInfoDTO struct {
	Source      string        `json:"source"`
	Path        string        `json:"path,omitempty"`
	Entries     int           `json:"entries"`
	Found       bool          `json:"found"`
	TotalWeight int           `json:"totalWeight,omitempty"`
	Moves       []BookMoveDTO `json:"moves,omitempty"`
	Reason      string        `json:"reason,omitempty"`
}

func bookInfoFor(pos *chess.Position) *BookInfoDTO {
	if pos == nil {
		return nil
	}
	info := ai.OpeningBookInfo()
	out := &BookInfoDTO{
		Source: info.Source, Entries: info.Entries, Found: false,
		Path: basenameBookPath(info.Path),
	}
	if !info.Enabled {
		out.Reason = "opening book disabled"
		return out
	}
	if _, ok := ai.PolyglotHash(*pos); !ok {
		out.Reason = "polyglot book supports standard chess only"
		return out
	}
	moves := ai.BookMoves(*pos)
	if len(moves) == 0 {
		out.Reason = "no book entry for this position"
		return out
	}
	out.Found = true
	total := 0
	for _, m := range moves {
		total += m.Weight
	}
	out.TotalWeight = total
	out.Moves = make([]BookMoveDTO, 0, len(moves))
	for _, m := range moves {
		prob := 0.0
		if total > 0 {
			prob = float64(m.Weight) / float64(total)
		}
		out.Moves = append(out.Moves, BookMoveDTO{
			UCI: m.UCI, SAN: m.SAN, Weight: m.Weight, Probability: prob,
		})
	}
	return out
}

func basenameBookPath(path string) string {
	if path == "" {
		return ""
	}
	return filepath.Base(path)
}
