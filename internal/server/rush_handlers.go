package server

import (
	"net/http"
	"strings"
	"time"

	"go-satranc/internal/storage"
)

func rushRequestIdentity(r *http.Request, mgr *Manager, explicit string) string {
	return IdentityFromToken(mgr.Sessions(), requestToken(r, explicit))
}

func authorizeRushSession(w http.ResponseWriter, r *http.Request, mgr *Manager, sessionID, explicit string) (*storage.RushSession, bool) {
	session, found := mgr.Rush().Get(strings.TrimSpace(sessionID))
	if !found {
		writeJSON(w, http.StatusNotFound, RushResponse{Error: "unknown session"})
		return nil, false
	}
	if mgr.Sessions() == nil {
		return session, true // trusted in-process manager
	}
	identity := rushRequestIdentity(r, mgr, explicit)
	if identity == "" || identity != session.OwnerID {
		writeJSON(w, http.StatusForbidden, RushResponse{Error: "rush owner credential required"})
		return nil, false
	}
	return session, true
}

// handleRushStart binds a run to a server-issued identity. The request's
// score/strikes/timestamp are deliberately absent from the DTO.
func handleRushStart(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req RushStartRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, RushResponse{Error: "invalid JSON"})
		return
	}
	owner := ""
	if mgr.Sessions() == nil {
		owner = strings.TrimSpace(req.ClientID)
		if owner == "" {
			owner = strings.TrimSpace(r.Header.Get("X-Client-Id"))
		}
	} else {
		credential := requestToken(r, req.SessionToken)
		owner = rushRequestIdentity(r, mgr, req.SessionToken)
		if credential != "" && owner == "" {
			writeJSON(w, http.StatusUnauthorized, RushResponse{Error: "invalid credential"})
			return
		}
		if owner == "" {
			guestID, err := newSessionToken()
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, RushResponse{Error: "could not issue guest identity"})
				return
			}
			guest, err := mgr.Sessions().Issue("", "guest-"+guestID)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, RushResponse{Error: "could not issue guest identity"})
				return
			}
			setSessionCookie(w, r, guest.Token)
			owner = guest.GuestID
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
	if _, ok := authorizeRushSession(w, r, mgr, req.SessionID, req.SessionToken); !ok {
		return
	}
	outcome, err := verifyPuzzleEvent(req.PuzzleID, req.FEN, req.From, req.To, req.Promo)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, RushResponse{Error: err.Error()})
		return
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
	if _, ok := authorizeRushSession(w, r, mgr, req.SessionID, req.SessionToken); !ok {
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
	session, ok := authorizeRushSession(w, r, mgr, r.URL.Query().Get("sessionId"), r.URL.Query().Get("sessionToken"))
	if !ok {
		return
	}
	remaining := 0
	if session.DurationSec > 0 && session.Status == "active" {
		deadline := session.StartedAt.Add(time.Duration(session.DurationSec) * time.Second)
		remaining = int(deadline.Sub(mgr.Rush().clock()) / time.Second)
		if remaining < 0 {
			remaining = 0
		}
	}
	writeJSON(w, http.StatusOK, RushResponse{
		OK: true, SessionID: session.ID, Status: session.Status, Score: session.Score,
		Strikes: session.Strikes, RemainingSec: remaining, Session: session,
	})
}
