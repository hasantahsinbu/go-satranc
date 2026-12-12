package server

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"go-satranc/internal/storage"
)

// Optional external sign-in (Google, GitHub, Lichess, Chess.com). Each
// provider is enabled only when its client id environment variable is set:
//
//	GO_SATRANC_GOOGLE_CLIENT_ID / GO_SATRANC_GOOGLE_CLIENT_SECRET
//	GO_SATRANC_GITHUB_CLIENT_ID / GO_SATRANC_GITHUB_CLIENT_SECRET
//	GO_SATRANC_LICHESS_CLIENT_ID / GO_SATRANC_LICHESS_CLIENT_SECRET
//	GO_SATRANC_CHESSCOM_CLIENT_ID / GO_SATRANC_CHESS.COM_CLIENT_SECRET (GO_SATRANC_CHESSCOM_CLIENT_SECRET)
//
// When a client id is unset the provider is reported as unconfigured, its
// button stays disabled in the UI, and the start/callback endpoints answer
// with a clean Turkish JSON error instead of a broken redirect.
type oauthProvider struct {
	Key         string
	Label       string
	ClientIDEnv string
	SecretEnv   string
	AuthURL     string
	TokenURL    string
	UserInfoURL string
	Scope       string
}

var oauthProviders = map[string]oauthProvider{
	"google": { // #nosec G101 -- env var NAMES only; secrets are read from the environment at runtime
		Key: "google", Label: "Google",
		ClientIDEnv: "GO_SATRANC_GOOGLE_CLIENT_ID", SecretEnv: "GO_SATRANC_GOOGLE_CLIENT_SECRET",
		AuthURL:     "https://accounts.google.com/o/oauth2/v2/auth",
		TokenURL:    "https://oauth2.googleapis.com/token",
		UserInfoURL: "https://openidconnect.googleapis.com/v1/userinfo",
		Scope:       "openid email profile",
	},
	"github": { // #nosec G101 -- env var NAMES only; secrets are read from the environment at runtime
		Key: "github", Label: "GitHub",
		ClientIDEnv: "GO_SATRANC_GITHUB_CLIENT_ID", SecretEnv: "GO_SATRANC_GITHUB_CLIENT_SECRET",
		AuthURL:     "https://github.com/login/oauth/authorize",
		TokenURL:    "https://github.com/login/oauth/access_token",
		UserInfoURL: "https://api.github.com/user",
		Scope:       "read:user user:email",
	},
	"lichess": { // #nosec G101 -- env var NAMES only; secrets are read from the environment at runtime
		Key: "lichess", Label: "Lichess",
		ClientIDEnv: "GO_SATRANC_LICHESS_CLIENT_ID", SecretEnv: "GO_SATRANC_LICHESS_CLIENT_SECRET",
		AuthURL:     "https://lichess.org/oauth",
		TokenURL:    "https://lichess.org/api/token",
		UserInfoURL: "https://lichess.org/api/account",
		Scope:       "email:read",
	},
	"chesscom": { // #nosec G101 -- env var NAMES only; secrets are read from the environment at runtime
		Key: "chesscom", Label: "Chess.com",
		ClientIDEnv: "GO_SATRANC_CHESSCOM_CLIENT_ID", SecretEnv: "GO_SATRANC_CHESSCOM_CLIENT_SECRET",
		AuthURL:     "https://www.chess.com/oauth/authorize",
		TokenURL:    "https://www.chess.com/oauth/token",
		UserInfoURL: "https://api.chess.com/pub/player/me",
		Scope:       "profile",
	},
}

func (p oauthProvider) clientID() string { return strings.TrimSpace(os.Getenv(p.ClientIDEnv)) }
func (p oauthProvider) clientSecret() string {
	return strings.TrimSpace(os.Getenv(p.SecretEnv))
}
func (p oauthProvider) configured() bool { return p.clientID() != "" }

type oauthProviderDTO struct {
	Key        string `json:"key"`
	Label      string `json:"label"`
	Configured bool   `json:"configured"`
}

type oauthProvidersResponse struct {
	OK        bool                        `json:"ok"`
	Providers map[string]oauthProviderDTO `json:"providers"`
	Order     []string                    `json:"order"`
}

type oauthErrorResponse struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
}

func handleOAuthProviders(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	providers := map[string]oauthProviderDTO{}
	order := []string{"google", "github", "lichess", "chesscom"}
	for _, key := range order {
		p := oauthProviders[key]
		providers[key] = oauthProviderDTO{Key: key, Label: p.Label, Configured: p.configured()}
	}
	writeJSON(w, http.StatusOK, oauthProvidersResponse{OK: true, Providers: providers, Order: order})
}

func oauthRedirectURI(r *http.Request, provider string) string {
	scheme := "http"
	if requestIsHTTPS(r) {
		scheme = "https"
	}
	return scheme + "://" + r.Host + "/api/auth/oauth/" + provider + "/callback"
}

func oauthRandomTokenValue() string { return randomToken(24) }

func handleOAuthFlow(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/auth/oauth/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeJSON(w, http.StatusNotFound, oauthErrorResponse{Error: "bilinmeyen giriş sağlayıcısı"})
		return
	}
	provider, ok := oauthProviders[parts[0]]
	if !ok {
		writeJSON(w, http.StatusNotFound, oauthErrorResponse{Error: "bilinmeyen giriş sağlayıcısı"})
		return
	}
	if len(parts) >= 2 && parts[1] == "callback" {
		handleOAuthCallback(w, r, mgr, provider)
		return
	}
	if !provider.configured() {
		writeJSON(w, http.StatusServiceUnavailable, oauthErrorResponse{Error: "bu giriş yöntemi sunucuda yapılandırılmadı"})
		return
	}
	state := oauthRandomTokenValue()
	verifierBytes := make([]byte, 32)
	if _, err := rand.Read(verifierBytes); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, oauthErrorResponse{Error: "giriş başlatılamadı"})
		return
	}
	verifier := base64.RawURLEncoding.EncodeToString(verifierBytes)
	challengeSum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(challengeSum[:])
	secure := requestIsHTTPS(r)
	http.SetCookie(w, &http.Cookie{Name: "gs_oauth_state", Value: state, Path: "/api/auth/oauth", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: secure, MaxAge: 600})   // #nosec G124 -- Secure is requestIsHTTPS(r), dynamic by design
	http.SetCookie(w, &http.Cookie{Name: "gs_oauth_pkce", Value: verifier, Path: "/api/auth/oauth", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: secure, MaxAge: 600}) // #nosec G124 -- Secure is requestIsHTTPS(r), dynamic by design
	q := url.Values{}
	q.Set("client_id", provider.clientID())
	q.Set("redirect_uri", oauthRedirectURI(r, provider.Key))
	q.Set("response_type", "code")
	q.Set("scope", provider.Scope)
	q.Set("state", state)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	http.Redirect(w, r, provider.AuthURL+"?"+q.Encode(), http.StatusFound)
}

func handleOAuthCallback(w http.ResponseWriter, r *http.Request, mgr *Manager, provider oauthProvider) {
	if !provider.configured() {
		writeJSON(w, http.StatusServiceUnavailable, oauthErrorResponse{Error: "bu giriş yöntemi sunucuda yapılandırılmadı"})
		return
	}
	if mgr.Accounts() == nil || mgr.Accounts().store == nil || mgr.Accounts().sessions == nil {
		writeJSON(w, http.StatusServiceUnavailable, oauthErrorResponse{Error: "hesaplar kullanılamıyor"})
		return
	}
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if code == "" {
		writeJSON(w, http.StatusBadRequest, oauthErrorResponse{Error: "geri dönüş kodu eksik"})
		return
	}
	if cookie, err := r.Cookie("gs_oauth_state"); err == nil && cookie.Value != "" {
		if state := r.URL.Query().Get("state"); state != "" && state != cookie.Value {
			writeJSON(w, http.StatusBadRequest, oauthErrorResponse{Error: "geçersiz giriş durumu"})
			return
		}
	}
	accessToken, err := oauthExchangeCode(r, provider, code)
	if err != nil || accessToken == "" {
		writeJSON(w, http.StatusBadGateway, oauthErrorResponse{Error: "dış giriş doğrulanamadı"})
		return
	}
	externalID, username, err := oauthFetchProfile(provider, accessToken)
	if err != nil || externalID == "" {
		writeJSON(w, http.StatusBadGateway, oauthErrorResponse{Error: "dış hesap bilgisi alınamadı"})
		return
	}
	user, sess, err := findOrCreateOAuthUser(mgr, provider.Key, externalID, username)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, oauthErrorResponse{Error: "hesap oluşturulamadı"})
		return
	}
	setSessionCookie(w, r, sess.Token)
	Audit(user.Username, "auth.oauth", map[string]any{"provider": provider.Key})
	http.Redirect(w, r, "/account", http.StatusFound)
}

func oauthExchangeCode(r *http.Request, provider oauthProvider, code string) (string, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("client_id", provider.clientID())
	if secret := provider.clientSecret(); secret != "" {
		form.Set("client_secret", secret)
	}
	form.Set("redirect_uri", oauthRedirectURI(r, provider.Key))
	if cookie, err := r.Cookie("gs_oauth_pkce"); err == nil && cookie.Value != "" {
		form.Set("code_verifier", cookie.Value)
	}
	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, provider.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	var token struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &token); err != nil {
		return "", err
	}
	if token.AccessToken == "" {
		return "", fmt.Errorf("empty access token")
	}
	return token.AccessToken, nil
}

func oauthFetchProfile(provider oauthProvider, accessToken string) (externalID, username string, err error) {
	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequest(http.MethodGet, provider.UserInfoURL, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", "", err
	}
	var profile struct {
		ID       json.RawMessage `json:"id"`
		Sub      string          `json:"sub"`
		Username string          `json:"username"`
		Login    string          `json:"login"`
		Email    string          `json:"email"`
	}
	if err := json.Unmarshal(body, &profile); err != nil {
		return "", "", err
	}
	externalID = strings.Trim(strings.TrimSpace(string(profile.ID)), `"`)
	if externalID == "" {
		externalID = profile.Sub
	}
	username = profile.Username
	if username == "" {
		username = profile.Login
	}
	if username == "" && profile.Email != "" {
		username = strings.Split(profile.Email, "@")[0]
	}
	if username == "" {
		username = externalID
	}
	return externalID, username, nil
}

var oauthUsernameSanitizer = regexp.MustCompile(`[^a-z0-9_.-]+`)

func sanitizeOAuthUsername(username, provider, externalID string) string {
	name := oauthUsernameSanitizer.ReplaceAllString(strings.ToLower(strings.TrimSpace(username)), "_")
	name = strings.Trim(name, "._-")
	if isReservedUsername(name) {
		// A provider profile literally named e.g. "admin" must not mint a
		// local staff-looking account (MINIPRO-8).
		name += "_" + provider
	}
	if !usernamePattern.MatchString(name) {
		sum := sha256.Sum256([]byte(provider + ":" + externalID))
		name = provider + "_" + hex.EncodeToString(sum[:])[:8]
	}
	if len(name) > 32 {
		name = name[:32]
	}
	return name
}

// findOrCreateOAuthUser returns the local account for an external identity,
// creating it (with an unusable, marker-tagged password hash) on first
// sign-in. A later sign-in with the same external identity lands on the
// same local account.
func findOrCreateOAuthUser(mgr *Manager, provider, externalID, suggestedUsername string) (PublicUser, storage.Session, error) {
	accounts := mgr.Accounts()
	marker := "oauth$" + provider + "$" + externalID + "$"
	base := sanitizeOAuthUsername(suggestedUsername, provider, externalID)
	for attempt := 0; attempt < 8; attempt++ {
		name := base
		if attempt > 0 {
			suffix := fmt.Sprintf("_%d", attempt)
			if len(name)+len(suffix) > 32 {
				name = name[:32-len(suffix)]
			}
			name += suffix
		}
		existing, found, err := accounts.store.GetUserByUsername(name)
		if err != nil {
			return PublicUser{}, storage.Session{}, err
		}
		if found {
			if strings.HasPrefix(existing.PasswordHash, marker) {
				sess, err := accounts.sessions.Issue(existing.ID, "")
				return publicUser(existing), sess, err
			}
			continue
		}
		id, err := newUserID()
		if err != nil {
			return PublicUser{}, storage.Session{}, err
		}
		randomSecret := oauthRandomTokenValue()
		encoded, err := hashPassword(randomSecret)
		if err != nil {
			return PublicUser{}, storage.Session{}, err
		}
		user := storage.User{
			ID: id, Username: name,
			PasswordHash: marker + encoded,
			CreatedAt:    time.Now().UTC(),
		}
		if err := accounts.store.PutUser(user); err != nil {
			if errors.Is(err, storage.ErrDuplicateUsername) {
				// A concurrent first sign-in for this same external
				// identity won the store constraint (MINIPRO-7): resolve
				// that account instead of failing or minting a suffix.
				if existing, found, lookupErr := accounts.store.GetUserByUsername(name); lookupErr == nil && found &&
					strings.HasPrefix(existing.PasswordHash, marker) {
					sess, issueErr := accounts.sessions.Issue(existing.ID, "")
					return publicUser(existing), sess, issueErr
				}
				continue
			}
			return PublicUser{}, storage.Session{}, err
		}
		sess, err := accounts.sessions.Issue(id, "")
		return publicUser(user), sess, err
	}
	return PublicUser{}, storage.Session{}, fmt.Errorf("oauth username unavailable")
}
