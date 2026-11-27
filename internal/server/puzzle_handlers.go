package server

import (
	"math/rand"
	"net/http"
	"strings"

	"go-satranc/internal/ai"
)

func handleRandomPuzzle(w http.ResponseWriter, r *http.Request) {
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
	p := verified[rand.Intn(len(verified))]
	writeJSON(w, http.StatusOK, PuzzleRandomResponse{OK: true, Puzzle: &p})
}

func handlePuzzleMove(w http.ResponseWriter, r *http.Request) {
	var req PuzzleMoveRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, PuzzleMoveResponse{Error: "invalid JSON"})
		return
	}
	problem, ok := ai.PuzzleByID(req.ID)
	if !ok {
		writeJSON(w, http.StatusBadRequest, PuzzleMoveResponse{Error: "unknown puzzle"})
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

func handlePuzzleHint(w http.ResponseWriter, r *http.Request) {
	var req PuzzleMoveRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, PuzzleMoveResponse{Error: "invalid JSON"})
		return
	}
	problem, ok := ai.PuzzleByID(req.ID)
	if !ok {
		writeJSON(w, http.StatusBadRequest, PuzzleMoveResponse{Error: "unknown puzzle"})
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
