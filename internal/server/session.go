package server

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"go-satranc/internal/storage"
)

// SessionManager issues and validates opaque credentials. During transition,
// legacy clientId-only requests remain accepted when no token is supplied.
type SessionManager struct {
	store storage.SessionRepository
	mu    sync.RWMutex
	local map[string]storage.Session
}

func NewSessionManager(store storage.SessionRepository) *SessionManager {
	return &SessionManager{store: store, local: make(map[string]storage.Session)}
}

func newSessionToken() (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func (sm *SessionManager) Issue(userID, guestID string) (storage.Session, error) {
	token, err := newSessionToken()
	if err != nil {
		return storage.Session{}, err
	}
	sess := storage.Session{
		Token: token, UserID: userID, GuestID: guestID,
		CreatedAt: time.Now().UTC(), ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
	}
	sm.mu.Lock()
	sm.local[token] = sess
	sm.mu.Unlock()
	if sm.store != nil {
		if err := sm.store.PutSession(sess); err != nil {
			return storage.Session{}, err
		}
	}
	return sess, nil
}

// Revoke removes a session from both the local cache and durable store.
func (sm *SessionManager) Revoke(token string) {
	if token == "" {
		return
	}
	sm.mu.Lock()
	delete(sm.local, token)
	sm.mu.Unlock()
	if sm.store != nil {
		_ = sm.store.DeleteSession(token)
	}
}

func (sm *SessionManager) Validate(token string) (storage.Session, bool) {
	if token == "" {
		return storage.Session{}, false
	}
	sm.mu.RLock()
	sess, ok := sm.local[token]
	sm.mu.RUnlock()
	if !ok && sm.store != nil {
		if stored, found, err := sm.store.GetSession(token); err == nil && found {
			sess = stored
			sm.mu.Lock()
			sm.local[token] = stored
			sm.mu.Unlock()
			ok = true
		}
	}
	if !ok || time.Now().After(sess.ExpiresAt) {
		return storage.Session{}, false
	}
	return sess, true
}

// AuthorizeSeat checks a seat identity. Caller must hold room.mu.
// Empty token uses the legacy clientId path; a supplied token must be valid
// and bound to the claimed seat.
func (sm *SessionManager) AuthorizeSeat(room *Room, clientID, token string) bool {
	if room == nil {
		return false
	}
	seat := seatByTokenLocked(room, clientID)
	if seat == nil {
		seat = seatOfLocked(room, clientID)
	}
	if seat == nil {
		return false
	}
	if token == "" {
		return true
	}
	sess, ok := sm.Validate(token)
	if !ok {
		return false
	}
	if sess.GuestID != "" {
		return seat.ID == sess.GuestID
	}
	if sess.UserID != "" {
		return seat.ID == sess.UserID || room.HostIDForSession() == sess.UserID
	}
	return false
}

// HostIDForSession is a stable identifier for the host seat.
func (room *Room) HostIDForSession() string {
	if room.Host == nil {
		return ""
	}
	return room.Host.ID
}
