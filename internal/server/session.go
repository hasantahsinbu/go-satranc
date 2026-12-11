package server

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/storage"
)

// sessionStoreKey is the at-rest lookup key for a session token: the SHA-256
// of the raw credential. Raw tokens only ever live in process memory and the
// HttpOnly cookie; the durable log/snapshot store the hash, so a leaked data
// directory does not hand out usable sessions (MINIPRO-8). Tokens are
// 192-bit random values, so an unsalted fast hash is not brute-forceable.
func sessionStoreKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// SessionManager issues and validates opaque credentials. During transition,
// legacy clientId-only requests remain accepted when no token is supplied.
type SessionManager struct {
	store storage.SessionRepository
	mu    sync.RWMutex // protects local
	local map[string]storage.Session

	// epochMu protects every access to epochs; epochWriteMu serialises
	// mutation + persistence so concurrent revocations cannot lose an
	// increment by overwriting each other's snapshots.
	epochMu      sync.RWMutex
	epochWriteMu sync.Mutex
	epochs       map[string]uint64
}

func NewSessionManager(store storage.SessionRepository) *SessionManager {
	sm := &SessionManager{store: store, local: make(map[string]storage.Session), epochs: make(map[string]uint64)}
	sm.loadEpochs()
	return sm
}

// loadEpochs restores durable revocation counters. A failed or unavailable
// store is not fatal: sessions then start from epoch zero as before.
func (sm *SessionManager) loadEpochs() {
	if sm.store == nil {
		return
	}
	stored, err := sm.store.GetEpochs()
	if err != nil || len(stored) == 0 {
		return
	}
	sm.epochMu.Lock()
	for user, epoch := range stored {
		sm.epochs[user] = epoch
	}
	sm.epochMu.Unlock()
}

// epochOf reads a per-user epoch under the dedicated read lock.
func (sm *SessionManager) epochOf(userID string) uint64 {
	sm.epochMu.RLock()
	epoch := sm.epochs[userID]
	sm.epochMu.RUnlock()
	return epoch
}

// persistEpochs writes a consistent snapshot taken under the read lock; disk
// I/O never happens while any session mutex is held.
func (sm *SessionManager) persistEpochs() error {
	if sm.store == nil {
		return nil
	}
	sm.epochMu.RLock()
	snapshot := make(map[string]uint64, len(sm.epochs))
	for user, epoch := range sm.epochs {
		snapshot[user] = epoch
	}
	sm.epochMu.RUnlock()
	return sm.store.PutEpochs(snapshot)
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
		Epoch: sm.epochOf(userID),
	}
	sm.mu.Lock()
	sm.local[token] = sess
	sm.mu.Unlock()
	if sm.store != nil {
		stored := sess
		stored.Token = sessionStoreKey(sess.Token)
		if err := sm.store.PutSession(stored); err != nil {
			// A credential that was not durably accepted must never remain usable
			// from the in-memory cache.
			sm.mu.Lock()
			delete(sm.local, token)
			sm.mu.Unlock()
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
		_ = sm.store.DeleteSession(sessionStoreKey(token))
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
		if stored, found, err := sm.store.GetSession(sessionStoreKey(token)); err == nil && found {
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
	if sess.UserID != "" && sess.Epoch != sm.epochOf(sess.UserID) {
		return storage.Session{}, false
	}
	return sess, true
}

// SweepExpired removes expired in-memory sessions. It is safe to call under
// any lock because it uses the manager's own mutex.
func (sm *SessionManager) SweepExpired(now time.Time) int {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	removed := 0
	for token, sess := range sm.local {
		if now.After(sess.ExpiresAt) {
			delete(sm.local, token)
			removed++
		}
	}
	return removed
}

// RevokeAll invalidates every session of a user by advancing the epoch.
func (sm *SessionManager) RevokeAll(userID string) {
	if userID == "" {
		return
	}
	// Serialise the whole bump-and-persist sequence so two simultaneous
	// revocations cannot publish competing epoch snapshots.
	sm.epochWriteMu.Lock()
	defer sm.epochWriteMu.Unlock()
	sm.epochMu.Lock()
	sm.epochs[userID]++
	sm.epochMu.Unlock()

	sm.mu.Lock()
	for token, sess := range sm.local {
		if sess.UserID == userID {
			delete(sm.local, token)
		}
	}
	sm.mu.Unlock()
	if sm.store != nil {
		if sessions, err := sm.store.ListSessionsForUser(userID); err == nil {
			for _, sess := range sessions {
				// Stored records carry the hashed at-rest key in Token,
				// which is exactly the store key (MINIPRO-8).
				_ = sm.store.DeleteSession(sess.Token)
			}
		}
		// Durable epoch: a restart must continue to reject tokens issued
		// before this revocation.
		_ = sm.persistEpochs()
	}
}

// AuthorizeSeat checks a seat identity. Caller must hold room.mu.
// Empty token uses the legacy clientId path; a supplied token must be valid
// and bound to the claimed seat.
func (sm *SessionManager) AuthorizeSeat(room *Room, clientID, token string) bool {
	if room == nil {
		return false
	}
	// Possession of the seat token is the primary authority: clients send it
	// as clientId. A bare seat *id* is public, so it must be backed by a
	// validated session bound to that seat.
	if seatByTokenLocked(room, clientID) != nil {
		return true
	}
	seat := seatOfLocked(room, clientID)
	if seat == nil {
		return false
	}
	if token == "" {
		return false
	}
	sess, ok := sm.Validate(token)
	if !ok {
		return false
	}
	if sess.GuestID != "" {
		return seat.ID == sess.GuestID
	}
	if sess.UserID != "" {
		return seat.ID == sess.UserID
	}
	return false
}

// SetSessionManager injects the credential validator. Test managers without a
// durable store use an in-memory manager; production replaces it in SetStore.
func (m *Manager) SetSessionManager(sm *SessionManager) { m.sessions = sm }

// IdentityFromToken resolves a validated token to the server-issued identity
// bound at login. An empty result means the caller is unauthenticated.
func IdentityFromToken(sm *SessionManager, token string) string {
	if sm == nil || token == "" {
		return ""
	}
	sess, ok := sm.Validate(token)
	if !ok {
		return ""
	}
	if sess.UserID != "" {
		return sess.UserID
	}
	return sess.GuestID
}

// AuthenticatedUserID returns the registered-user identity of an authenticated
// request. Spectating is restricted to registered accounts: guest sessions,
// expired tokens and forged credentials all return the empty string. The
// explicit token may come from a JSON body or a query parameter; the HttpOnly
// cookie is always accepted as the fallback.
func AuthenticatedUserID(mgr *Manager, r *http.Request, explicit string) string {
	if mgr == nil || r == nil {
		return ""
	}
	sm := mgr.Sessions()
	if sm == nil {
		return ""
	}
	sess, ok := sm.Validate(requestToken(r, explicit))
	if !ok || sess.UserID == "" {
		return ""
	}
	return sess.UserID
}

// spectatorToken collects a session credential passed alongside a spectator
// request from the query string or a small JSON body, without rejecting an
// empty body (cookie-only clients send none).
func spectatorToken(r *http.Request) string {
	if token := strings.TrimSpace(r.URL.Query().Get("sessionToken")); token != "" {
		return token
	}
	var body struct {
		SessionToken string `json:"sessionToken"`
		Token        string `json:"token"`
	}
	if err := decode(r, &body); err != nil {
		return ""
	}
	if body.SessionToken != "" {
		return body.SessionToken
	}
	return body.Token
}

// HostIDForSession is a stable identifier for the host seat.
func (room *Room) HostIDForSession() string {
	if room == nil {
		return ""
	}
	room.mu.Lock()
	defer room.mu.Unlock()
	if room.Host == nil {
		return ""
	}
	return room.Host.ID
}
