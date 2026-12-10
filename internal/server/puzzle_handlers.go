package server

import (
	"errors"
	"math/rand"
	"net/http"
	"sort"
	"strings"

	"go-satranc/internal/ai"
)

func handleRandomPuzzle(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	if id := strings.TrimSpace(r.URL.Query().Get("id")); id != "" {
		problem, _, err := resolvePuzzleRecord(mgr, r, id)
		if err != nil {
			status := http.StatusNotFound
			if errors.Is(err, errPuzzleForbidden) {
				status = http.StatusForbidden
			}
			writeJSON(w, status, PuzzleRandomResponse{Error: err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, PuzzleRandomResponse{OK: true, Puzzle: &problem})
		return
	}
	if source := strings.TrimSpace(r.URL.Query().Get("source")); source == "generated" {
		_, records := generatedPuzzleRecords(r, mgr)
		playable := make([]ai.Puzzle, 0, len(records))
		for _, rec := range records {
			if p, ok := puzzleRecordToAI(rec); ok {
				playable = append(playable, p)
			}
		}
		if len(playable) > 0 {
			p := playable[rand.Intn(len(playable))]
			writeJSON(w, http.StatusOK, PuzzleRandomResponse{OK: true, Puzzle: &p})
			return
		}
	}
	verified := make([]ai.Puzzle, 0, len(ai.Puzzles))
	for _, p := range ai.Puzzles {
		if _, ok := ai.PuzzleByID(p.ID); ok {
			verified = append(verified, p)
		}
	}
	if len(verified) == 0 {
		writeJSON(w, http.StatusServiceUnavailable, PuzzleRandomResponse{Error: "no verified puzzles available"})
		return
	}
	// Pick a motif first, then a puzzle inside it, so the many back-rank
	// entries cannot drown out forks, pins, skewers and mate nets.
	groups := map[string][]ai.Puzzle{}
	var keys []string
	for _, candidate := range verified {
		key := candidate.Motif
		if key == "" {
			key = candidate.Theme
		}
		if _, ok := groups[key]; !ok {
			keys = append(keys, key)
		}
		groups[key] = append(groups[key], candidate)
	}
	sort.Strings(keys)
	group := groups[keys[rand.Intn(len(keys))]]
	p := group[rand.Intn(len(group))]
	writeJSON(w, http.StatusOK, PuzzleRandomResponse{OK: true, Puzzle: &p})
}

func handlePuzzleMove(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req PuzzleMoveRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, PuzzleMoveResponse{Error: "invalid JSON"})
		return
	}
	problem, _, resolveErr := resolvePuzzleRecord(mgr, r, req.ID)
	if resolveErr != nil {
		status := http.StatusBadRequest
		if errors.Is(resolveErr, errPuzzleForbidden) {
			status = http.StatusForbidden
		}
		writeJSON(w, status, PuzzleMoveResponse{Error: resolveErr.Error()})
		return
	}
	ply, err := ai.PuzzlePly(problem, strings.TrimSpace(req.FEN))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, PuzzleMoveResponse{Error: err.Error()})
		return
	}
	if ply >= len(problem.Solution) {
		writeJSON(w, http.StatusBadRequest, PuzzleMoveResponse{Error: "puzzle already solved"})
		return
	}
	expected := problem.Solution[ply]
	if len(expected) < 4 || !strings.EqualFold(req.From, expected[:2]) || !strings.EqualFold(req.To, expected[2:4]) {
		writeJSON(w, http.StatusOK, PuzzleMoveResponse{OK: true, Correct: false})
		return
	}
	if len(expected) == 5 && !strings.EqualFold(req.Promo, expected[4:5]) {
		writeJSON(w, http.StatusOK, PuzzleMoveResponse{OK: true, Correct: false})
		return
	}
	resp := PuzzleMoveResponse{OK: true, Correct: true, NextFEN: problem.States[ply+1]}
	if ply+1 >= len(problem.Solution) {
		resp.Solved = true
	} else {
		reply := problem.Solution[ply+1]
		if len(reply) >= 4 {
			resp.AutoMove = &MoveJSON{
				From: reply[:2], To: reply[2:4],
			}
			if ply+2 < len(problem.States) {
				resp.AutoFEN = problem.States[ply+2]
			}
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func handlePuzzleHint(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req PuzzleMoveRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, PuzzleMoveResponse{Error: "invalid JSON"})
		return
	}
	problem, _, resolveErr := resolvePuzzleRecord(mgr, r, req.ID)
	if resolveErr != nil {
		status := http.StatusBadRequest
		if errors.Is(resolveErr, errPuzzleForbidden) {
			status = http.StatusForbidden
		}
		writeJSON(w, status, PuzzleMoveResponse{Error: resolveErr.Error()})
		return
	}
	ply, err := ai.PuzzlePly(problem, strings.TrimSpace(req.FEN))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, PuzzleMoveResponse{Error: err.Error()})
		return
	}
	from := ""
	if ply < len(problem.Solution) && len(problem.Solution[ply]) >= 2 {
		from = problem.Solution[ply][:2]
	}
	writeJSON(w, http.StatusOK, PuzzleMoveResponse{OK: true, HintFrom: from})
}
