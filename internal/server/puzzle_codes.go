package server

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

// V30-08: versioned, checksummed, shareable puzzle code.
//
// Layout: <version>.<base64url(canonical JSON)>.<sha256 checksum prefix>.
// The decoder never returns raw FEN to the DOM or engine before the checksum
// and chess.ValidateFEN have accepted it, so no executable payload can pass.
const puzzleCodeVersion = 1
const puzzleCodeMaxBytes = 4096

var (
	ErrPuzzleCodeVersion  = errors.New("unsupported puzzle code version")
	ErrPuzzleCodeChecksum = errors.New("puzzle code checksum mismatch")
	ErrPuzzleCodePayload  = errors.New("invalid puzzle code payload")
)

type puzzleCodePayload struct {
	Version  int      `json:"v"`
	FEN      string   `json:"fen"`
	Solution []string `json:"solution"`
}

func PuzzleCodeEncode(fen string, solution []string) (string, error) {
	if err := chess.ValidateFEN(fen); err != nil {
		return "", err
	}
	if len(solution) == 0 || len(solution) > 32 {
		return "", fmt.Errorf("solution length out of range")
	}
	for _, move := range solution {
		if len(move) < 4 || len(move) > 5 {
			return "", fmt.Errorf("invalid solution move %q", move)
		}
	}
	data, err := json.Marshal(puzzleCodePayload{Version: puzzleCodeVersion, FEN: fen, Solution: solution})
	if err != nil {
		return "", err
	}
	if len(data) > puzzleCodeMaxBytes {
		return "", ErrPuzzleCodePayload
	}
	sum := sha256.Sum256(data)
	body := base64.RawURLEncoding.EncodeToString(data)
	return fmt.Sprintf("%d.%s.%s", puzzleCodeVersion, body, hex.EncodeToString(sum[:])[:16]), nil
}

func PuzzleCodeDecode(code string) (string, []string, error) {
	if len(code) > puzzleCodeMaxBytes*2 {
		return "", nil, ErrPuzzleCodePayload
	}
	parts := strings.Split(code, ".")
	if len(parts) != 3 {
		return "", nil, ErrPuzzleCodePayload
	}
	if parts[0] != fmt.Sprint(puzzleCodeVersion) {
		return "", nil, ErrPuzzleCodeVersion
	}
	data, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || len(data) == 0 || len(data) > puzzleCodeMaxBytes {
		return "", nil, ErrPuzzleCodePayload
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:])[:16] != strings.ToLower(parts[2]) {
		return "", nil, ErrPuzzleCodeChecksum
	}
	var payload puzzleCodePayload
	if err := json.Unmarshal(data, &payload); err != nil || payload.Version != puzzleCodeVersion {
		return "", nil, ErrPuzzleCodePayload
	}
	if err := chess.ValidateFEN(payload.FEN); err != nil {
		return "", nil, err
	}
	if len(payload.Solution) == 0 || len(payload.Solution) > 32 {
		return "", nil, ErrPuzzleCodePayload
	}
	return payload.FEN, payload.Solution, nil
}

type puzzleCodeRequest struct {
	FEN      string   `json:"fen"`
	Solution []string `json:"solution"`
	Code     string   `json:"code"`
}

func handlePuzzleCodeEncode(w http.ResponseWriter, r *http.Request) {
	var req puzzleCodeRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, customPuzzleResponse{Error: "invalid JSON"})
		return
	}
	code, err := PuzzleCodeEncode(req.FEN, req.Solution)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, customPuzzleResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, customPuzzleResponse{OK: true, Code: code})
}

func handlePuzzleCodeDecode(w http.ResponseWriter, r *http.Request) {
	var req puzzleCodeRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, customPuzzleResponse{Error: "invalid JSON"})
		return
	}
	fen, solution, err := PuzzleCodeDecode(req.Code)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, customPuzzleResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, customPuzzleResponse{OK: true, Puzzle: &storage.CustomPuzzle{FEN: fen, Solution: strings.Join(solution, ",")}})
}
