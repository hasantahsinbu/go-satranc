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
	// 600k iterations follows the OWASP 2023 recommendation for
	// PBKDF2-HMAC-SHA256. Stored hashes carry their own iteration count, so
	// raising this only affects newly written hashes (MINIPRO-8).
	pbkdf2Iterations  = 600000
	pbkdf2KeyLength   = 32
	sessionCookieName = "gs_session"
)

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	// Secure follows requestIsHTTPS (TLS or a trusted proxy), never a bare
	// client-supplied X-Forwarded-Proto (MINIPRO-8).
	secure := requestIsHTTPS(r)
	http.SetCookie(w, &http.Cookie{ // #nosec G124 -- Secure is requestIsHTTPS(r), dynamic by design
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

func expireSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{ // #nosec G124 -- deletion cookie mirrors the Secure flag of the cookie it deletes
		Name: sessionCookieName, Value: "", Path: "/",
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: requestIsHTTPS(r), MaxAge: -1,
	})
}

var (
	errInvalidAccount  = errors.New("geçersiz kullanıcı adı veya şifre")
	errAccountConflict = errors.New("bu kullanıcı adı zaten kayıtlı")
	errBadCredentials  = errors.New("geçersiz kimlik bilgileri")
	errAccountsOff     = errors.New("hesaplar kullanılamıyor")
	usernamePattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{2,31}$`)
)

// reservedUsernames cannot be registered: staff/system-looking names would
// let a squatter impersonate the platform (MINIPRO-8). The pattern above
// already restricts names to ASCII, so Unicode look-alikes never reach this.
var reservedUsernames = map[string]bool{
	"admin": true, "administrator": true, "system": true, "root": true,
	"support": true, "staff": true, "moderator": true, "mod": true,
	"official": true, "helpdesk": true, "owner": true, "null": true,
	"undefined": true, "anonymous": true, "guest": true,
}

func isReservedUsername(name string) bool { return reservedUsernames[name] }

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
			// Reset reuses the padded key state; equivalent to a fresh
			// hmac.New(password) per iteration at a fraction of the cost
			// (verified against the RFC 7677 vectors, MINIPRO-8).
			mac.Reset()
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

// dummyPasswordHash is a syntactically valid PBKDF2 hash of a random
// throwaway password, generated once at startup. Login verifies against it
// when the account does not exist (or its stored hash is unusable), so a
// failed login always costs one full PBKDF2 evaluation and unknown-user
// probes cannot be distinguished from wrong passwords by timing (MINIPRO-8).
var dummyPasswordHash = func() string {
	encoded, err := hashPassword("timing-equalization-dummy-do-not-login")
	if err != nil {
		// crypto/rand failing at startup is unrecoverable; refuse to run
		// with a predictable credential instead.
		panic("server: crypto/rand unavailable for dummy password hash: " + err.Error())
	}
	return encoded
}()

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
	if !usernamePattern.MatchString(name) || isReservedUsername(name) || len(password) < 8 || len(password) > 200 {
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
	if _, exists, err := a.store.GetUserByUsername(name); err != nil {
		return PublicUser{}, storage.Session{}, err
	} else if exists {
		return PublicUser{}, storage.Session{}, errAccountConflict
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
		if errors.Is(err, storage.ErrDuplicateUsername) {
			// Lost a registration race at the store constraint: report the
			// same conflict as the pre-check (MINIPRO-7).
			return PublicUser{}, storage.Session{}, errAccountConflict
		}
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
	u, found, err := a.store.GetUserByUsername(name)
	if err != nil {
		return PublicUser{}, storage.Session{}, err
	}
	if !found || !strings.HasPrefix(u.PasswordHash, "pbkdf2-sha256$") {
		// Unknown user or unusable stored hash (e.g. OAuth-only account):
		// burn one full verification against the dummy hash so the response
		// time matches the wrong-password path.
		_ = verifyPassword(dummyPasswordHash, password)
		return PublicUser{}, storage.Session{}, errBadCredentials
	}
	if !verifyPassword(u.PasswordHash, password) {
		return PublicUser{}, storage.Session{}, errBadCredentials
	}
	sess, err := a.sessions.Issue(u.ID, "")
	if err != nil {
		return PublicUser{}, storage.Session{}, err
	}
	return publicUser(u), sess, nil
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
	u, found, err := a.store.GetUserByUsername(username)
	if err != nil {
		return storage.User{}, false, err
	}
	return u, found, nil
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
		// Revoke by the raw presented token: a validated session loaded from
		// the store carries the hashed at-rest key in its Token field
		// (MINIPRO-8), which is not the credential.
		a.sessions.Revoke(token)
	}
	return nil
}

func handleAuthRegister(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	if requestCanceled(w, r) {
		return
	}
	var req AuthRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, AuthResponse{Error: "geçersiz JSON"})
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
		writeJSON(w, http.StatusBadRequest, AuthResponse{Error: "geçersiz JSON"})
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
		writeJSON(w, http.StatusBadRequest, AuthResponse{Error: "geçersiz JSON"})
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
	expireSessionCookie(w, r)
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
