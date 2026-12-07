package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type tvReactionRequest struct {
	RoomID       string `json:"roomId"`
	Emoji        string `json:"emoji"`
	SessionToken string `json:"sessionToken,omitempty"`
}

type tvReactionResponse struct {
	OK         bool    `json:"ok"`
	Error      string  `json:"error,omitempty"`
	ID         string  `json:"id,omitempty"`
	RoomID     string  `json:"roomId,omitempty"`
	Emoji      string  `json:"emoji,omitempty"`
	X          float64 `json:"x,omitempty"`
	At         int64   `json:"at,omitempty"`
	RetryAfter int     `json:"retryAfter,omitempty"`
}

func handleTVFeatured(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	if mgr.TV() == nil {
		writeJSON(w, http.StatusServiceUnavailable, TVFeaturedResponse{OK: false, ServerNow: time.Now().UnixMilli()})
		return
	}
	snap := mgr.TV().Snapshot()
	writeJSON(w, http.StatusOK, TVFeaturedResponse{OK: true, Featured: snap, ServerNow: time.Now().UnixMilli()})
}

func handleTVEvents(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	if mgr.TV() == nil {
		http.Error(w, "tv unavailable", http.StatusServiceUnavailable)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	// Compute the initial snapshot before subscribing so the first frame is
	// always delivered even when the selection does not change again.
	initial := mgr.TV().Snapshot()
	events, cancel := mgr.TV().Subscribe()
	defer cancel()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	_, _ = w.Write([]byte(": connected\n\n"))
	send := func(name string, payload any) {
		raw, err := json.Marshal(payload)
		if err != nil {
			return
		}
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, raw)
		flusher.Flush()
	}
	send("tv_featured", initial)

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case ev, open := <-events:
			if !open {
				return
			}
			send(ev.Type, ev.Payload)
		case <-ticker.C:
			snap := mgr.TV().Snapshot()
			roomID := ""
			if snap != nil {
				roomID = snap.RoomID
			}
			send("tv_tick", TVTick{ServerNow: time.Now().UnixMilli(), RoomID: roomID})
		case <-r.Context().Done():
			return
		}
	}
}

func handleTVReaction(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	if mgr.TV() == nil {
		writeJSON(w, http.StatusServiceUnavailable, tvReactionResponse{Error: "tv unavailable"})
		return
	}
	var req tvReactionRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, tvReactionResponse{Error: "invalid JSON"})
		return
	}
	req.RoomID = strings.TrimSpace(req.RoomID)
	req.Emoji = strings.TrimSpace(req.Emoji)
	identity := IdentityFromToken(mgr.Sessions(), gameRequestToken(r, req.SessionToken))
	key := extractClientIP(r)
	if identity != "" {
		key += "|" + identity
	}
	reaction, retry, err := mgr.TV().React(req.RoomID, req.Emoji, key)
	if err != nil {
		switch {
		case errors.Is(err, errTVRateLimited):
			seconds := int(retry / time.Second)
			if seconds < 1 {
				seconds = 1
			}
			w.Header().Set("Retry-After", fmt.Sprintf("%d", seconds))
			writeJSON(w, http.StatusTooManyRequests, tvReactionResponse{Error: err.Error(), RetryAfter: seconds})
		case errors.Is(err, errTVStaleRoom):
			writeJSON(w, http.StatusConflict, tvReactionResponse{Error: err.Error()})
		case errors.Is(err, errTVClosed):
			writeJSON(w, http.StatusServiceUnavailable, tvReactionResponse{Error: err.Error()})
		default:
			writeJSON(w, http.StatusBadRequest, tvReactionResponse{Error: err.Error()})
		}
		return
	}
	writeJSON(w, http.StatusOK, tvReactionResponse{
		OK: true, ID: reaction.ID, RoomID: reaction.RoomID, Emoji: reaction.Emoji,
		X: reaction.X, At: reaction.At,
	})
}
