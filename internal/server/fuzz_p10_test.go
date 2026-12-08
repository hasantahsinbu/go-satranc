package server

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/coach"
)

func FuzzScannerImage(f *testing.F) {
	f.Add([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a})
	f.Add([]byte("not an image"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1<<20 {
			return
		}
		_, _ = decodeScannerImage(data)
	})
}

func FuzzPuzzleStudio(f *testing.F) {
	f.Add("ps1.eyJmZW4iOiI0azMvOC84LzgvOC84LzgvNEsyUiB3IC0gLSAwIDEifQ.000000000000")
	f.Add("")
	f.Add("ps1..")
	f.Fuzz(func(t *testing.T, code string) {
		if len(code) > 20000 {
			return
		}
		_, _ = decodeStudioCode(code)
	})
}

func FuzzCoachPGN(f *testing.F) {
	f.Add(`[Result "1-0"] 1. f3 e5 2. g4 Qh4# 1-0`)
	f.Add(`[FEN "8/8/8/8/8/8/8/K6k w - - 0 1"]`)
	f.Fuzz(func(t *testing.T, pgn string) {
		if len(pgn) > 4096 {
			return
		}
		parsed, err := chess.ParsePGN(pgn)
		if err != nil {
			return
		}
		if len(parsed.Moves) > coach.MaxPlies {
			parsed.Moves = parsed.Moves[:coach.MaxPlies]
			parsed.SANs = parsed.SANs[:coach.MaxPlies]
		}
		_ = coach.Build(coach.Request{StartFEN: parsed.StartFEN, Moves: parsed.Moves, SANs: parsed.SANs})
	})
}

func FuzzLeagueQuest(f *testing.F) {
	f.Add("alice", "2026-12-07")
	f.Add("", "")
	f.Fuzz(func(t *testing.T, user, day string) {
		if len(user) > 128 || len(day) > 64 {
			return
		}
		defs := DailyQuest(user, day)
		if len(defs) != 3 {
			t.Fatalf("got %d quests", len(defs))
		}
		seen := map[string]bool{}
		for _, d := range defs {
			if seen[d.ID] {
				t.Fatalf("duplicate quest %s", d.ID)
			}
			seen[d.ID] = true
		}
		_ = WeekKey(time.Now())
	})
}
