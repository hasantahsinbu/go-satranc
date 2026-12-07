package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type SimulCreateRequest struct {
	HostName         string `json:"hostName"`
	Boards           int    `json:"boards"`
	Variant          string `json:"variant"`
	BaseSeconds      int    `json:"baseSeconds"`
	IncrementSeconds int    `json:"incrementSeconds"`
}

type SimulCreateResponse struct {
	OK        bool        `json:"ok"`
	Error     string      `json:"error,omitempty"`
	SimulID   string      `json:"simulId,omitempty"`
	HostToken string      `json:"hostToken,omitempty"`
	BoardID   string      `json:"boardId,omitempty"`
	SeatToken string      `json:"seatToken,omitempty"`
	State     *SimulState `json:"state,omitempty"`
}

type SimulJoinRequest struct {
	SimulID string `json:"simulId"`
	Name    string `json:"name"`
}

type SimulMoveRequest struct {
	SimulID   string `json:"simulId"`
	BoardID   string `json:"boardId"`
	SeatToken string `json:"seatToken"`
	From      string `json:"from"`
	To        string `json:"to"`
	Promo     string `json:"promo,omitempty"`
	Drop      string `json:"drop,omitempty"`
}

func handleSimulCreate(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req SimulCreateRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, SimulCreateResponse{Error: "invalid JSON"})
		return
	}
	s := mgr.Simuls().Create(req.HostName, req.Boards, req.Variant, req.BaseSeconds, req.IncrementSeconds)
	st, _ := mgr.Simuls().Snapshot(s.ID, s.HostToken)
	writeJSON(w, http.StatusOK, SimulCreateResponse{OK: true, SimulID: s.ID, HostToken: s.HostToken, State: st})
}

func handleSimulJoin(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req SimulJoinRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, SimulCreateResponse{Error: "invalid JSON"})
		return
	}
	board, err := mgr.Simuls().Join(req.SimulID, req.Name)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, SimulCreateResponse{Error: err.Error()})
		return
	}
	mgr.Simuls().PublishByID(req.SimulID, "joined")
	st, _ := mgr.Simuls().Snapshot(req.SimulID, board.SeatToken)
	writeJSON(w, http.StatusOK, SimulCreateResponse{OK: true, SimulID: req.SimulID,
		BoardID: board.ID, SeatToken: board.SeatToken, State: st})
}

func handleSimulStart(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req BattleSeatRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, SimulCreateResponse{Error: "invalid JSON"})
		return
	}
	if err := mgr.Simuls().Start(req.BattleID, req.SeatToken); err != nil {
		writeJSON(w, http.StatusBadRequest, SimulCreateResponse{Error: err.Error()})
		return
	}
	mgr.Simuls().PublishByID(req.BattleID, "started")
	st, _ := mgr.Simuls().Snapshot(req.BattleID, req.SeatToken)
	writeJSON(w, http.StatusOK, SimulCreateResponse{OK: true, SimulID: req.BattleID, State: st})
}

func handleSimulMove(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req SimulMoveRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, SimulCreateResponse{Error: "invalid JSON"})
		return
	}
	if err := mgr.Simuls().Move(req.SimulID, req.BoardID, req.SeatToken, req.From, req.To, req.Promo, req.Drop); err != nil {
		writeJSON(w, http.StatusBadRequest, SimulCreateResponse{Error: err.Error()})
		return
	}
	st, _ := mgr.Simuls().Snapshot(req.SimulID, req.SeatToken)
	writeJSON(w, http.StatusOK, SimulCreateResponse{OK: true, SimulID: req.SimulID, State: st})
}

func handleSimulState(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	st, err := mgr.Simuls().Snapshot(r.URL.Query().Get("simulId"), r.URL.Query().Get("seatToken"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, SimulState{})
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func handleSimulEvents(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	id := r.URL.Query().Get("simulId")
	token := r.URL.Query().Get("seatToken")
	if _, ok := mgr.Simuls().Get(id); !ok {
		http.Error(w, "simul not found", http.StatusNotFound)
		return
	}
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
		raw, err := json.Marshal(payload)
		if err != nil {
			return
		}
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, raw)
		flusher.Flush()
	}
	for _, ev := range mgr.transport.Replay(id, lastEventID(r)) {
		send(ev.Type, ev)
	}
	st, _ := mgr.Simuls().Snapshot(id, token)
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
			view, err := mgr.Simuls().Snapshot(id, token)
			if err != nil {
				return
			}
			send("tick", map[string]any{"simulId": id, "state": view, "serverNow": time.Now().UnixMilli()})
		case <-r.Context().Done():
			return
		}
	}
}

func (m *SimulManager) PublishByID(id, note string) {
	if s, ok := m.Get(id); ok {
		m.Publish(s, note)
	}
}
