package server

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
)

// V40-46: spectator live-evaluation toggle. Only a seated player may enable
// evaluation for spectators; spectators can read the toggle but never receive
// private seat credentials or hidden state. The evaluation itself is the same
// bounded, variant-aware engine path used by the coach endpoints.
type spectatorEvalState struct {
	mu      sync.Mutex
	enabled map[string]bool
}

var spectatorEvals = &spectatorEvalState{enabled: map[string]bool{}}

func (s *spectatorEvalState) Set(roomID string, enabled bool) {
	s.mu.Lock()
	s.enabled[roomID] = enabled
	s.mu.Unlock()
}

func (s *spectatorEvalState) Enabled(roomID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.enabled[roomID]
}

type spectatorEvalRequest struct {
	RoomID       string `json:"roomId"`
	ClientID     string `json:"clientId"`
	SessionToken string `json:"sessionToken"`
	Enabled      bool   `json:"enabled"`
}

type spectatorEvalResponse struct {
	OK       bool   `json:"ok"`
	Error    string `json:"error,omitempty"`
	Enabled  bool   `json:"enabled"`
	EvalCp   int    `json:"evalCp,omitempty"`
	NoteTR   string `json:"noteTr,omitempty"`
}

func handleSpectatorEvalToggle(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req spectatorEvalRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, spectatorEvalResponse{Error: "invalid JSON"})
		return
	}
	// Only a player with a server-issued seat credential may change the
	// setting; a spectator or an anonymous caller is rejected.
	if err := requireRoomCredential(mgr, req.RoomID, req.ClientID, req.SessionToken); err != nil {
		writeJSON(w, http.StatusForbidden, spectatorEvalResponse{Error: err.Error()})
		return
	}
	spectatorEvals.Set(req.RoomID, req.Enabled)
	Audit(req.ClientID, "room.spectator_eval", map[string]any{"roomId": req.RoomID, "enabled": req.Enabled})
	writeJSON(w, http.StatusOK, spectatorEvalResponse{OK: true, Enabled: req.Enabled})
}

func handleSpectatorEvalRead(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	roomID := strings.TrimSpace(r.URL.Query().Get("roomId"))
	enabled := spectatorEvals.Enabled(roomID)
	resp := spectatorEvalResponse{OK: true, Enabled: enabled, NoteTR: "Seyirci değerlendirmesi tahminidir."}
	if !enabled {
		writeJSON(w, http.StatusOK, resp)
		return
	}
	room, found := mgr.Rooms().Get(roomID)
	if !found {
		writeJSON(w, http.StatusOK, resp)
		return
	}
	room.mu.Lock()
	if room.Game == nil {
		room.mu.Unlock()
		writeJSON(w, http.StatusOK, resp)
		return
	}
	g := room.Game
	g.mu.Lock()
	fen := g.pos.FEN()
	variant := g.Settings.Variant
	g.mu.Unlock()
	room.mu.Unlock()
	pos, err := chess.FromFEN(fen)
	if err != nil {
		writeJSON(w, http.StatusOK, resp)
		return
	}
	// Bounded CPU: cancel when the caller disconnects. No seat token or
	// private identity is included in the evaluation payload.
	result := ai.AnalyzePositionWithCancel(&pos, variant, 1, 60*time.Millisecond, r.Context().Done())
	resp.EvalCp = result.EvalCp
	writeJSON(w, http.StatusOK, resp)
}
