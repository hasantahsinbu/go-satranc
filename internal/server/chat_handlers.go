package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/realtime"
)

const (
	chatRateLimit   = 5
	chatRateWindow  = 10 * time.Second
	giftTimeSeconds = 15
)

func extractRoomID(path, suffix string) string {
	return strings.TrimSuffix(strings.TrimPrefix(path, "/api/rooms/"), suffix)
}

type chatLimiter struct {
	mu    sync.Mutex
	times map[string][]time.Time
}

var globalChatLimiter = &chatLimiter{times: make(map[string][]time.Time)}

func (l *chatLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-chatRateWindow)
	times := l.times[key][:0]
	for _, t := range l.times[key] {
		if t.After(cutoff) {
			times = append(times, t)
		}
	}
	if len(times) >= chatRateLimit {
		l.times[key] = times
		return false
	}
	l.times[key] = append(times, now)
	return true
}

// sweep removes empty and expired limiter buckets so long-running servers do
// not retain a key for every player who ever chatted.
func (l *chatLimiter) sweep(now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := now.Add(-chatRateWindow)
	for key, times := range l.times {
		live := 0
		for _, t := range times {
			if t.After(cutoff) {
				live++
			}
		}
		if live == 0 {
			delete(l.times, key)
		}
	}
}

// Chat broadcasts a rate-limited message from a seated player or spectator.
func (m *RoomManager) Chat(roomID, clientID, text, emoji string) (ChatBroadcast, error) {
	room, ok := m.Get(roomID)
	if !ok {
		return ChatBroadcast{}, errors.New("room not found")
	}
	text = strings.TrimSpace(text)
	emoji = strings.TrimSpace(emoji)
	// V40-29: every chat message passes through the deterministic profanity
	// policy before it is broadcast or stored.
	verdict := ApplyChatPolicy(text, DefaultProfanityPolicy())
	if verdict.Action == "block" && emoji == "" {
		return ChatBroadcast{}, errors.New("message rejected by chat policy")
	}
	if verdict.Action == "mask" {
		text = verdict.Text
	}
	if text == "" && emoji == "" {
		return ChatBroadcast{}, errors.New("empty message")
	}
	if len(text) > 240 {
		text = text[:240]
	}
	if len(emoji) > 16 {
		emoji = emoji[:16]
	}

	room.mu.Lock()
	identity := clientID
	role := "spectator"
	if seat := seatOfLocked(room, clientID); seat != nil {
		role = "host"
		if seat != room.Host {
			role = "guest"
		}
		identity = role + ":" + seat.ID
	} else if _, watching := room.Spectators[clientID]; !watching {
		room.mu.Unlock()
		return ChatBroadcast{}, errors.New("you are not in this room")
	} else {
		identity = "spectator:" + clientID
	}
	touchLocked(room)
	room.mu.Unlock()

	if !globalChatLimiter.allow(roomID + "|" + identity) {
		return ChatBroadcast{}, errors.New("message rate limit exceeded")
	}
	// One authoritative identity is shared by the HTTP acknowledgement and
	// every realtime transport, allowing clients to deduplicate delivery.
	idBytes := make([]byte, 12)
	if _, err := rand.Read(idBytes); err != nil {
		return ChatBroadcast{}, errors.New("could not allocate chat message id")
	}
	msg := ChatBroadcast{
		OK: true, ID: hex.EncodeToString(idBytes), From: identity, Role: role,
		Text: text, Emoji: emoji, At: time.Now().UnixMilli(),
	}
	raw, _ := json.Marshal(msg)
	m.publishMu.Lock()
	m.transport.Publish(roomID, realtime.NewEvent("chat", roomID, json.RawMessage(raw)))
	m.publishMu.Unlock()
	return msg, nil
}

// GiftTime adds 15 seconds to the opponent's clock. It only applies to active
// timed human-vs-human rooms and follows the strict Room.mu -> Game.mu order.
func (m *RoomManager) GiftTime(roomID, clientID string) error {
	room, ok := m.Get(roomID)
	if !ok {
		return errors.New("room not found")
	}
	m.mu.Lock()
	now := time.Now()
	if last, ok := m.giftAt[clientID]; ok && now.Sub(last) < giftCooldown {
		m.mu.Unlock()
		return errors.New("gift cooldown active")
	}
	m.giftAt[clientID] = now
	m.mu.Unlock()
	room.mu.Lock()
	seat := seatOfLocked(room, clientID)
	if seat == nil {
		room.mu.Unlock()
		return errors.New("you are not seated at this table")
	}
	if !room.Started || room.Guest == nil {
		room.mu.Unlock()
		return errors.New("match is not active")
	}
	g := room.Game
	g.mu.Lock()
	if room.Settings.BaseSeconds <= 0 || g.clock.Base <= 0 {
		g.mu.Unlock()
		room.mu.Unlock()
		return errors.New("time gift requires a timed game")
	}
	if g.result.Over {
		g.mu.Unlock()
		room.mu.Unlock()
		return errors.New("game is over")
	}
	opponent := seat.Color.Opponent()
	g.clock.Remaining[colorIndex(opponent)] += giftTimeSeconds * time.Second
	g.mu.Unlock()
	room.Version++
	touchLocked(room)
	room.mu.Unlock()
	m.Broadcast(room, "gift_time")
	return nil
}

// requireChatViewer authorises seated players by seat credential and
// spectators by their registered spectator capability plus an authenticated
// registered account. A spectator id alone is never enough to post.
func requireChatViewer(mgr *Manager, r *http.Request, roomID, clientID, token string) error {
	room, ok := mgr.Rooms().Get(roomID)
	if !ok {
		return errors.New("room not found")
	}
	room.mu.Lock()
	_, watching := room.Spectators[clientID]
	room.mu.Unlock()
	if !watching {
		return requireRoomCredential(mgr, roomID, clientID, token)
	}
	if AuthenticatedUserID(mgr, r, token) == "" {
		return ErrSeatAuth
	}
	return nil
}

func handleChat(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	roomID := extractRoomID(r.URL.Path, "/chat")
	var req ChatRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, ChatBroadcast{Error: "invalid JSON"})
		return
	}
	if err := requireChatViewer(mgr, r, roomID, req.ClientID, req.SessionToken); err != nil {
		writeJSON(w, http.StatusForbidden, ChatBroadcast{Error: err.Error()})
		return
	}
	msg, err := mgr.Rooms().Chat(roomID, req.ClientID, req.Text, req.Emoji)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, ChatBroadcast{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, msg)
}

func handleGiftTime(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	roomID := extractRoomID(r.URL.Path, "/gift-time")
	var req GiftTimeRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid JSON"})
		return
	}
	if err := requireRoomCredential(mgr, roomID, req.ClientID, req.SessionToken); err != nil {
		writeJSON(w, http.StatusForbidden, APIError{Error: err.Error()})
		return
	}
	if err := mgr.Rooms().GiftTime(roomID, req.ClientID); err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, SuccessResponse{OK: true})
}
