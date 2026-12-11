package ai

import (
	"strconv"
	"strings"

	"go-satranc/internal/chess"
)

// TTWireEntry is the bounded, JSON-safe transposition-table hint exchanged by
// cluster nodes. It deliberately mirrors only public scalar fields.
type TTWireEntry struct {
	Key   uint64 `json:"key"`
	Depth int8   `json:"depth"`
	Score int32  `json:"score"`
	Flag  uint8  `json:"flag"`
	Move  string `json:"move,omitempty"`
}

// ExportTTHints copies at most limit occupied entries from the shared table.
// It never blocks on a search: each shard is locked briefly and released.
func ExportTTHints(limit int) []TTWireEntry {
	if limit <= 0 || limit > 4096 {
		limit = 4096
	}
	table := currentTTTable()
	var shards []ttShard
	if table != nil {
		shards = table.shards
	}
	out := make([]TTWireEntry, 0, limit)
	for i := range shards {
		sh := &shards[i]
		sh.mu.Lock()
		for j := range sh.entries {
			e := sh.entries[j]
			if !e.occupied {
				continue
			}
			out = append(out, TTWireEntry{Key: e.key, Depth: e.depth, Score: e.score,
				Flag: e.flag, Move: ttMoveUCI(e.move)})
			if len(out) >= limit {
				sh.mu.Unlock()
				return out
			}
		}
		sh.mu.Unlock()
	}
	return out
}

// ImportTTHints validates and stores bounded hints. Invalid entries are
// dropped, never fatal. The return value is the number imported.
func ImportTTHints(entries []TTWireEntry) int {
	if len(entries) == 0 {
		return 0
	}
	if len(entries) > 4096 {
		entries = entries[:4096]
	}
	gen := TTGeneration()
	imported := 0
	for _, e := range entries {
		if e.Key == 0 || e.Depth < 0 || e.Depth > 64 || e.Flag > ttUpper {
			continue
		}
		if e.Move != "" && !ttValidMoveEncoding(e.Move) {
			continue
		}
		TTStoreGen(ttEntry{key: e.Key, depth: e.Depth, score: e.Score, flag: e.Flag,
			move: ttParseMove(e.Move)}, gen)
		imported++
	}
	return imported
}

func ttMoveUCI(m chess.Move) string {
	if m.From == chess.NoSquare || m.To == chess.NoSquare {
		return ""
	}
	out := chess.SquareName(m.From) + chess.SquareName(m.To)
	if m.Flags.Has(chess.FlagPromotion) && m.Promo != chess.Empty {
		switch chess.PieceType(m.Promo) {
		case chess.Queen:
			out += "q"
		case chess.Rook:
			out += "r"
		case chess.Bishop:
			out += "b"
		case chess.Knight:
			out += "n"
		}
	}
	return out
}

func ttParseMove(uci string) chess.Move {
	// Length guard (MINIPRO-2): short inputs used to panic on the
	// uci[0:2] / uci[2:4] slices below. Callers validate first, but this
	// helper must be safe on any string.
	if len(uci) < 4 || len(uci) > 5 {
		return chess.Move{}
	}
	from := chess.ParseSquare(uci[0:2])
	to := chess.ParseSquare(uci[2:4])
	if from == chess.NoSquare || to == chess.NoSquare {
		return chess.Move{}
	}
	m := chess.Move{From: from, To: to}
	if len(uci) == 5 {
		switch uci[4] {
		case 'q':
			m.Promo, m.Flags = chess.Queen, chess.FlagPromotion
		case 'r':
			m.Promo, m.Flags = chess.Rook, chess.FlagPromotion
		case 'b':
			m.Promo, m.Flags = chess.Bishop, chess.FlagPromotion
		case 'n':
			m.Promo, m.Flags = chess.Knight, chess.FlagPromotion
		}
	}
	return m
}

func ttValidMoveEncoding(uci string) bool {
	if len(uci) != 4 && len(uci) != 5 {
		return false
	}
	if chess.ParseSquare(uci[0:2]) == chess.NoSquare || chess.ParseSquare(uci[2:4]) == chess.NoSquare {
		return false
	}
	if len(uci) == 5 {
		switch uci[4] {
		case 'q', 'r', 'b', 'n':
		default:
			return false
		}
	}
	return true
}

// ParseTTLimit is a small helper for tests and CLI parsing.
func ParseTTLimit(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n <= 0 {
		return 4096
	}
	if n > 4096 {
		return 4096
	}
	return n
}
