package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type BattleCreateRequest struct {
	Variant     string `json:"variant"`
	DurationSec int    `json:"durationSec"`
}

type BattleCreateResponse struct {
	OK        bool         `json:"ok"`
	Error     string       `json:"error,omitempty"`
	BattleID  string       `json:"battleId,omitempty"`
	SeatToken string       `json:"seatToken,omitempty"`
	State     *BattleState `json:"state,omitempty"`
}

type BattleJoinRequest struct {
	BattleID string `json:"battleId"`
	Name     string `json:"name"`
}

type BattleJoinResponse struct {
	OK        bool         `json:"ok"`
	Error     string       `json:"error,omitempty"`
	BattleID  string       `json:"battleId,omitempty"`
	SeatToken string       `json:"seatToken,omitempty"`
	State     *BattleState `json:"state,omitempty"`
}

type BattleSeatRequest struct {
	BattleID  string `json:"battleId"`
	SeatToken string `json:"seatToken"`
}

func handleBattleCreate(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req BattleCreateRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, BattleCreateResponse{Error: "invalid JSON"})
		return
	}
	id, token, battle := mgr.Battles().Create(req.Variant, req.DurationSec)
	st, _ := mgr.Battles().Snapshot(id, token)
	writeJSON(w, http.StatusOK, BattleCreateResponse{OK: true, BattleID: id, SeatToken: token, State: st})
	_ = battle
}

func handleBattleJoin(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req BattleJoinRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, BattleJoinResponse{Error: "invalid JSON"})
		return
	}
	_, seat, err := mgr.Battles().Join(req.BattleID, req.Name)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, BattleJoinResponse{Error: err.Error()})
		return
	}
	st, _ := mgr.Battles().Snapshot(req.BattleID, seat.Token)
	mgr.Battles().PublishByID(req.BattleID, "guest_joined")
	writeJSON(w, http.StatusOK, BattleJoinResponse{OK: true, BattleID: req.BattleID, SeatToken: seat.Token, State: st})
}

func handleBattleStart(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req BattleSeatRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, BattleCreateResponse{Error: "invalid JSON"})
		return
	}
	if err := mgr.Battles().Start(req.BattleID, req.SeatToken); err != nil {
		writeJSON(w, http.StatusBadRequest, BattleCreateResponse{Error: err.Error()})
		return
	}
	mgr.Battles().PublishByID(req.BattleID, "started")
	st, _ := mgr.Battles().Snapshot(req.BattleID, req.SeatToken)
	writeJSON(w, http.StatusOK, BattleCreateResponse{OK: true, BattleID: req.BattleID, State: st})
}

func handleBattleAnswer(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req BattleAnswerRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, BattleAnswerResult{})
		return
	}
	res, err := mgr.Battles().Answer(req.BattleID, req.Token, req.PuzzleID, req.FEN, req.From, req.To, req.Promo)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, BattleAnswerResult{})
		return
	}
	mgr.Battles().PublishByID(req.BattleID, "answer")
	writeJSON(w, http.StatusOK, res)
}

func handleBattleState(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	id := r.URL.Query().Get("battleId")
	token := r.URL.Query().Get("seatToken")
	st, err := mgr.Battles().Snapshot(id, token)
	if err != nil {
		writeJSON(w, http.StatusNotFound, BattleState{})
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func handleBattleEvents(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	id := r.URL.Query().Get("battleId")
	token := r.URL.Query().Get("seatToken")
	battle, ok := mgr.Battles().Get(id)
	if !ok {
		http.Error(w, "battle not found", http.StatusNotFound)
		return
	}
	_ = battle
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	_, _ = w.Write([]byte(": connected\n\n"))
	flusher.Flush()

	events, cancel := mgr.transport.Subscribe(id)
	defer cancel()
	send := func(name string, payload any) {
		raw, err := jsonMarshalBattle(payload)
		if err != nil {
			return
		}
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, raw)
		flusher.Flush()
	}
	for _, ev := range mgr.transport.Replay(id, lastEventID(r)) {
		send(ev.Type, ev)
	}
	st, _ := mgr.Battles().Snapshot(id, token)
	send("hello", st)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case ev, open := <-events:
			if !open {
				return
			}
			send(ev.Type, ev)
		case <-ticker.C:
			view, err := mgr.Battles().Snapshot(id, token)
			if err != nil {
				return
			}
			send("tick", map[string]any{"battleId": id, "state": view, "serverNow": time.Now().UnixMilli()})
		case <-r.Context().Done():
			return
		}
	}
}

// PublishByID resolves a battle and publishes its public projection.
func (m *BattleManager) PublishByID(id, note string) {
	if b, ok := m.Get(id); ok {
		m.Publish(b, note)
	}
}

func jsonMarshalBattle(v any) ([]byte, error) {
	return json.Marshal(v)
}
