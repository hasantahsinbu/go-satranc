package server

import (
	"net/http"
	"strings"
	"time"
)

// handleRushStart binds a run to a server-issued identity. The request's
// score/strikes/timestamp are deliberately absent from the DTO.
func handleRushStart(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req RushStartRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, RushResponse{Error: "invalid JSON"})
		return
	}
	owner := ""
	if strings.TrimSpace(req.SessionToken) != "" {
		owner = IdentityFromToken(mgr.Sessions(), req.SessionToken)
	}
	if owner == "" {
		if id := strings.TrimSpace(r.Header.Get("X-Client-Id")); id != "" {
			owner = "guest:" + id
		} else if id := strings.TrimSpace(req.ClientID); id != "" {
			owner = "guest:" + id
		} else if cookie, err := r.Cookie(sessionCookieName); err == nil {
			owner = IdentityFromToken(mgr.Sessions(), cookie.Value)
		}
	}
	session, err := mgr.Rush().Start(owner, req.Mode, req.DurationSec)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, RushResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, RushResponse{
		OK: true, SessionID: session.ID, Mode: session.Mode,
		DurationSec: session.DurationSec, StartedAt: session.StartedAt.UTC().Format(time.RFC3339Nano),
		Score: session.Score, Strikes: session.Strikes, Status: session.Status,
	})
}

func handleRushEvent(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req RushEventRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, RushResponse{Error: "invalid JSON"})
		return
	}
	outcome := strings.TrimSpace(req.Outcome)
	if outcome == "solved" {
		verified, reason := verifyPuzzleEvent(req.PuzzleID, req.FEN, req.From, req.To, req.Promo)
		if !verified {
			writeJSON(w, http.StatusBadRequest, RushResponse{Error: reason})
			return
		}
		if reason == "puzzle solved" {
			outcome = "failed"
		}
	}
	session, err := mgr.Rush().Record(req.SessionID, req.EventID, req.PuzzleID, outcome, time.UnixMilli(req.ClientTime))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, RushResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, RushResponse{
		OK: true, SessionID: session.ID, Score: session.Score, Strikes: session.Strikes,
		Status: session.Status,
	})
}

func handleRushFinish(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req RushFinishRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, RushResponse{Error: "invalid JSON"})
		return
	}
	session, err := mgr.Rush().Finish(req.SessionID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, RushResponse{Error: err.Error()})
		return
	}
	best := 0
	if mgr.Store() != nil {
		if record, found, _ := mgr.Store().GetRushBest(session.OwnerID, session.Mode); found {
			best = record.Score
		}
	}
	writeJSON(w, http.StatusOK, RushResponse{
		OK: true, SessionID: session.ID, Status: session.Status,
		Score: session.Score, Strikes: session.Strikes, Best: best,
		EndedAt: session.EndedAt.UTC().Format(time.RFC3339Nano),
	})
}

func handleRushState(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	session, ok := mgr.Rush().Get(strings.TrimSpace(r.URL.Query().Get("sessionId")))
	if !ok {
		writeJSON(w, http.StatusNotFound, RushResponse{Error: "unknown session"})
		return
	}
	remaining := 0
	if session.DurationSec > 0 && session.Status == "active" {
		deadline := session.StartedAt.Add(time.Duration(session.DurationSec) * time.Second)
		remaining = int(time.Until(deadline) / time.Second)
		if remaining < 0 {
			remaining = 0
		}
	}
	writeJSON(w, http.StatusOK, RushResponse{
		OK: true, SessionID: session.ID, Status: session.Status, Score: session.Score,
		Strikes: session.Strikes, RemainingSec: remaining, Session: session,
	})
}
