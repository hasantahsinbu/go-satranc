package server

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/storage"
)

const (
	pbkdf2Iterations  = 120000
	pbkdf2KeyLength   = 32
	sessionCookieName = "gs_session"
)

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	secure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookieName, Value: token, Path: "/",
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: secure,
		MaxAge: int((24 * time.Hour) / time.Second),
	})
}

// requestToken returns the explicit body token when present, otherwise the
// session cookie. Cookie-only clients (V21-22) authenticate without ever
// exposing the credential in a JSON response body or localStorage.
func requestToken(r *http.Request, explicit string) string {
	if token := strings.TrimSpace(explicit); token != "" {
		return token
	}
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		return strings.TrimSpace(cookie.Value)
	}
	return ""
}

func expireSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookieName, Value: "", Path: "/",
		HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: -1,
	})
}

var (
	errInvalidAccount  = errors.New("invalid username or password")
	errAccountConflict = errors.New("username already registered")
	errBadCredentials  = errors.New("invalid credentials")
	errAccountsOff     = errors.New("accounts unavailable")
	usernamePattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{2,31}$`)
)

func pbkdf2Key(password, salt []byte, iterations, keyLength int) []byte {
	h := func() hash.Hash { return sha256.New() }
	hLen := sha256.Size
	blocks := (keyLength + hLen - 1) / hLen
	out := make([]byte, 0, blocks*hLen)
	var counter [4]byte
	for block := 1; block <= blocks; block++ {
		mac := hmac.New(h, password)
		_, _ = mac.Write(salt)
		binary.BigEndian.PutUint32(counter[:], uint32(block))
		_, _ = mac.Write(counter[:])
		u := mac.Sum(nil)
		t := append([]byte(nil), u...)
		for i := 1; i < iterations; i++ {
			mac = hmac.New(h, password)
			_, _ = mac.Write(u)
			u = mac.Sum(nil)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		out = append(out, t...)
	}
	return out[:keyLength]
}

// hashPassword returns a self-contained PBKDF2-HMAC-SHA256 hash with a fresh
// random salt. Passwords and salts are never written to logs.
func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	derived := pbkdf2Key([]byte(password), salt, pbkdf2Iterations, pbkdf2KeyLength)
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", pbkdf2Iterations,
		hex.EncodeToString(salt), hex.EncodeToString(derived)), nil
}

func verifyPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	var iterations int
	if _, err := fmt.Sscanf(parts[1], "%d", &iterations); err != nil || iterations < 1 || iterations > 10000000 {
		return false
	}
	salt, err := hex.DecodeString(parts[2])
	if err != nil || len(salt) < 8 {
		return false
	}
	want, err := hex.DecodeString(parts[3])
	if err != nil || len(want) == 0 {
		return false
	}
	got := pbkdf2Key([]byte(password), salt, iterations, len(want))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// AccountService owns account creation and authentication. Guest sessions are
// left untouched: accounts are an additive sign-in option.
type AccountService struct {
	store    storage.UserRepository
	sessions *SessionManager
	mu       sync.Mutex
}

func NewAccountService(store storage.UserRepository, sessions *SessionManager) *AccountService {
	return &AccountService{store: store, sessions: sessions}
}

func publicUser(u storage.User) PublicUser {
	return PublicUser{ID: u.ID, Username: u.Username, CreatedAt: u.CreatedAt.UTC().Format("2006-01-02T15:04:05Z")}
}

func newUserID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func (a *AccountService) Register(username, password, email string) (PublicUser, storage.Session, error) {
	if a == nil || a.store == nil || a.sessions == nil {
		return PublicUser{}, storage.Session{}, errAccountsOff
	}
	name := strings.ToLower(strings.TrimSpace(username))
	if !usernamePattern.MatchString(name) || len(password) < 8 || len(password) > 200 {
		return PublicUser{}, storage.Session{}, errInvalidAccount
	}
	encoded, err := hashPassword(password)
	if err != nil {
		return PublicUser{}, storage.Session{}, err
	}
	id, err := newUserID()
	if err != nil {
		return PublicUser{}, storage.Session{}, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	users, err := a.store.ListUsers()
	if err != nil {
		return PublicUser{}, storage.Session{}, err
	}
	for _, u := range users {
		if strings.EqualFold(u.Username, name) {
			return PublicUser{}, storage.Session{}, errAccountConflict
		}
	}
	emailHash := ""
	if trimmed := strings.ToLower(strings.TrimSpace(email)); trimmed != "" {
		sum := sha256.Sum256([]byte(trimmed))
		emailHash = hex.EncodeToString(sum[:])
	}
	user := storage.User{
		ID: id, Username: name, EmailHash: emailHash,
		PasswordHash: encoded, CreatedAt: time.Now().UTC(),
	}
	if err := a.store.PutUser(user); err != nil {
		return PublicUser{}, storage.Session{}, err
	}
	sess, err := a.sessions.Issue(id, "")
	if err != nil {
		return PublicUser{}, storage.Session{}, err
	}
	return publicUser(user), sess, nil
}

func (a *AccountService) Login(username, password string) (PublicUser, storage.Session, error) {
	if a == nil || a.store == nil || a.sessions == nil {
		return PublicUser{}, storage.Session{}, errAccountsOff
	}
	name := strings.ToLower(strings.TrimSpace(username))
	if name == "" || password == "" {
		return PublicUser{}, storage.Session{}, errBadCredentials
	}
	users, err := a.store.ListUsers()
	if err != nil {
		return PublicUser{}, storage.Session{}, err
	}
	for _, u := range users {
		if strings.EqualFold(u.Username, name) {
			if !verifyPassword(u.PasswordHash, password) {
				return PublicUser{}, storage.Session{}, errBadCredentials
			}
			sess, err := a.sessions.Issue(u.ID, "")
			if err != nil {
				return PublicUser{}, storage.Session{}, err
			}
			return publicUser(u), sess, nil
		}
	}
	return PublicUser{}, storage.Session{}, errBadCredentials
}

// Find resolves a public account by ID or case-insensitive username.
func (a *AccountService) Find(userID, username string) (storage.User, bool, error) {
	if a == nil || a.store == nil {
		return storage.User{}, false, errAccountsOff
	}
	if userID != "" {
		return a.store.GetUser(userID)
	}
	username = strings.ToLower(strings.TrimSpace(username))
	if username == "" {
		return storage.User{}, false, errInvalidAccount
	}
	users, err := a.store.ListUsers()
	if err != nil {
		return storage.User{}, false, err
	}
	for _, u := range users {
		if strings.EqualFold(u.Username, username) {
			return u, true, nil
		}
	}
	return storage.User{}, false, nil
}

func (a *AccountService) Current(token string) (PublicUser, error) {
	if a == nil || a.store == nil || a.sessions == nil {
		return PublicUser{}, errAccountsOff
	}
	sess, ok := a.sessions.Validate(token)
	if !ok || sess.UserID == "" {
		return PublicUser{}, errBadCredentials
	}
	u, found, err := a.store.GetUser(sess.UserID)
	if err != nil || !found {
		return PublicUser{}, errBadCredentials
	}
	return publicUser(u), nil
}

func (a *AccountService) Logout(token string) error {
	if a == nil || a.sessions == nil {
		return errAccountsOff
	}
	sess, ok := a.sessions.Validate(token)
	if !ok {
		return errBadCredentials
	}
	if sess.UserID != "" {
		// One logout invalidates every tab and device for this user.
		a.sessions.RevokeAll(sess.UserID)
	} else {
		a.sessions.Revoke(sess.Token)
	}
	return nil
}

func handleAuthRegister(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	if requestCanceled(w, r) {
		return
	}
	var req AuthRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, AuthResponse{Error: "invalid JSON"})
		return
	}
	user, sess, err := mgr.Accounts().Register(req.Username, req.Password, req.Email)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	LogEvent("info", "auth.register", map[string]any{"username": user.Username})
	Audit(user.Username, "auth.register", map[string]any{"result": "ok", "userId": user.ID})
	setSessionCookie(w, r, sess.Token)
	// V21-22: the credential is delivered only through the HttpOnly cookie.
	// Echoing it in a JSON body exposes it to logs, intermediaries and scripts.
	writeJSON(w, http.StatusOK, AuthResponse{OK: true, User: &user})
}

func handleAuthLogin(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	if requestCanceled(w, r) {
		return
	}
	var req AuthRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, AuthResponse{Error: "invalid JSON"})
		return
	}
	user, sess, err := mgr.Accounts().Login(req.Username, req.Password)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	LogEvent("info", "auth.login", map[string]any{"username": user.Username})
	Audit(user.Username, "auth.login", map[string]any{"result": "ok", "userId": user.ID})
	setSessionCookie(w, r, sess.Token)
	writeJSON(w, http.StatusOK, AuthResponse{OK: true, User: &user})
}

func handleAuthMe(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	if requestCanceled(w, r) {
		return
	}
	var req AuthRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, AuthResponse{Error: "invalid JSON"})
		return
	}
	user, err := mgr.Accounts().Current(requestToken(r, req.Token))
	if err != nil {
		writeAuthError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, AuthResponse{OK: true, User: &user})
}

func handleAuthLogout(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	if requestCanceled(w, r) {
		return
	}
	// Always clear the browser credential, even when the body is malformed or
	// the session is already gone. Logout is idempotent for the client.
	expireSessionCookie(w)
	var req AuthRequest
	token := req.Token
	if err := decode(r, &req); err == nil {
		token = req.Token
	}
	if token == "" {
		if cookie, err := r.Cookie(sessionCookieName); err == nil {
			token = cookie.Value
		}
	}
	if token != "" {
		_ = mgr.Accounts().Logout(token)
	}
	LogEvent("info", "auth.logout", map[string]any{"result": "ok"})
	Audit("client", "auth.logout", map[string]any{"result": "ok"})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, AuthResponse{OK: true})
}

func handleMe(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	if requestCanceled(w, r) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	token := ""
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		token = cookie.Value
	}
	if token == "" {
		writeJSON(w, http.StatusOK, MeResponse{OK: true})
		return
	}
	user, err := mgr.Accounts().Current(token)
	if err != nil {
		writeJSON(w, http.StatusOK, MeResponse{OK: true})
		return
	}
	writeJSON(w, http.StatusOK, MeResponse{OK: true, Authenticated: true, User: &user})
}

func writeAuthError(w http.ResponseWriter, err error) {
	if errors.Is(err, errBadCredentials) {
		LogEvent("warn", "auth.denied", map[string]any{"result": "invalid_credentials"})
	}
	switch {
	case errors.Is(err, errInvalidAccount):
		writeJSON(w, http.StatusBadRequest, AuthResponse{Error: err.Error()})
	case errors.Is(err, errAccountConflict):
		writeJSON(w, http.StatusConflict, AuthResponse{Error: err.Error()})
	case errors.Is(err, errAccountsOff):
		writeJSON(w, http.StatusServiceUnavailable, AuthResponse{Error: err.Error()})
	default:
		writeJSON(w, http.StatusUnauthorized, AuthResponse{Error: errBadCredentials.Error()})
	}
}
