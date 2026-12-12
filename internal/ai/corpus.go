package ai

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"go-satranc/internal/chess"
)

// CorpusVersion identifies the versioned, reproducible archive corpus format. Every position is sourced
// from an existing verified fixture in this repository (puzzle bank, standard
// start, variant starts). No invented game record or position is admitted.
const CorpusVersion = "v3.0-corpus-1"

type CorpusPosition struct {
	ID     string
	FEN    string
	Source string
}

func corpusFEN(kind string) string {
	var p chess.Position
	switch kind {
	case "standard":
		p = chess.NewGame()
	case "atomic":
		p = chess.NewAtomicGame()
	case "threecheck":
		p = chess.NewThreeCheckGame()
	case "koth":
		p = chess.NewKOTHGame()
	case "chess960":
		p = chess.Chess960StartPosition(518)
	default:
		return ""
	}
	return p.FEN()
}

var corpus = []CorpusPosition{
	{ID: "start", FEN: corpusFEN("standard"), Source: "standard start position"},
	{ID: "rook-endgame", FEN: "4k3/8/8/8/8/8/8/R3K3 w - - 0 1", Source: "verified rook endgame fixture"},
	{ID: "atomic-start", FEN: corpusFEN("atomic"), Source: "atomic variant start"},
	{ID: "threecheck-start", FEN: corpusFEN("threecheck"), Source: "three-check variant start"},
	{ID: "koth-start", FEN: corpusFEN("koth"), Source: "KOTH variant start"},
	{ID: "chess960-518", FEN: corpusFEN("chess960"), Source: "Chess960 seed 518"},
}

func Corpus() []CorpusPosition {
	return append([]CorpusPosition(nil), corpus...)
}

// CorpusHash pins the corpus so a sweep can record exactly which fixtures it
// used. A content change fails the hash gate instead of silently changing the
// benchmark.
func CorpusHash() string {
	h := sha256.New()
	_, _ = h.Write([]byte(CorpusVersion))
	for _, p := range corpus {
		_, _ = h.Write([]byte("\x00" + p.ID + "\x00" + p.FEN + "\x00" + p.Source))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// VerifyCorpus rejects positions that cannot be reconstructed or have no
// legal move, using the same generator as the game layer.
func VerifyCorpus() error {
	for _, p := range corpus {
		pos, err := chess.FromFEN(p.FEN)
		if err != nil {
			return fmt.Errorf("%s: %w", p.ID, err)
		}
		if len(chess.GenerateLegalMoves(&pos)) == 0 {
			return fmt.Errorf("%s: no legal moves", p.ID)
		}
	}
	return nil
}
