package server

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go-satranc/internal/storage"
)

func authRequest(t *testing.T, h http.Handler, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	return rec
}

// authToken extracts the server-issued session credential from the
// HttpOnly cookie. V21-22 forbids returning it in a JSON response body.
func authToken(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookieName && c.Value != "" {
			return c.Value
		}
	}
	t.Fatalf("no session cookie in response: %s", rec.Header().Get("Set-Cookie"))
	return ""
}

func authServer(t *testing.T, dir string) (*httptest.Server, *Manager, *storage.FileStore) {
	t.Helper()
	store, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	mgr := NewManagerWithConfig("internal", "")
	mgr.SetStore(store)
	return httptest.NewServer(APIHandler(mgr)), mgr, store
}

func TestPasswordHashUsesSaltedPBKDF2(t *testing.T) {
	first, err := hashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	second, err := hashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("password hashes are not salted")
	}
	if strings.Contains(first, "correct horse") {
		t.Fatal("plaintext password leaked into hash")
	}
	if !verifyPassword(first, "correct horse battery staple") {
		t.Fatal("correct password rejected")
	}
	if verifyPassword(first, "wrong password") {
		t.Fatal("wrong password accepted")
	}
	if verifyPassword("not-an-encoded-hash", "x") {
		t.Fatal("malformed hash accepted")
	}
}

func TestLogoutRevokesAllUserSessions(t *testing.T) {
	srv, _, store := authServer(t, t.TempDir())
	defer srv.Close()
	defer store.Close()
	h := srv.Config.Handler
	authRequest(t, h, "/api/auth/register", `{"username":"multi","password":"password123"}`)
	first := authRequest(t, h, "/api/auth/login", `{"username":"multi","password":"password123"}`)
	second := authRequest(t, h, "/api/auth/login", `{"username":"multi","password":"password123"}`)
	aToken, bToken := authToken(t, first), authToken(t, second)
	if !strings.Contains(first.Body.String(), `"ok":true`) || strings.Contains(first.Body.String(), `"token"`) {
		t.Fatalf("login body must not contain a token: %s", first.Body.String())
	}
	if aToken == bToken {
		t.Fatal("login did not rotate sessions")
	}
	logout := authRequest(t, h, "/api/auth/logout", `{"token":"`+aToken+`"}`)
	if logout.Code != http.StatusOK {
		t.Fatalf("logout: %d", logout.Code)
	}
	for _, token := range []string{aToken, bToken} {
		me := authRequest(t, h, "/api/auth/me", `{"token":"`+token+`"}`)
		if me.Code != http.StatusUnauthorized {
			t.Fatalf("revoked token still valid: %d", me.Code)
		}
	}
}

func TestSessionCookieIsSecureOnTLS(t *testing.T) {
	rec := httptest.NewRecorder()
	tlsReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{}`))
	tlsReq.TLS = &tls.ConnectionState{}
	setSessionCookie(rec, tlsReq, "token")
	cookie := rec.Header().Get("Set-Cookie")
	if !strings.Contains(cookie, "Secure") {
		t.Fatalf("cookie missing Secure flag: %s", cookie)
	}
}

func TestAuthRegisterLoginMeLogoutHTTP(t *testing.T) {
	srv, _, store := authServer(t, t.TempDir())
	defer srv.Close()
	defer store.Close()

	rec := authRequest(t, srv.Config.Handler, "/api/auth/register",
		`{"username":" Alice ","password":"supersecret","email":"Alice@Example.com"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("register status %d: %s", rec.Code, rec.Body.String())
	}
	var reg AuthResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &reg); err != nil {
		t.Fatal(err)
	}
	if !reg.OK || reg.User == nil || strings.Contains(rec.Body.String(), `"token"`) {
		t.Fatalf("bad register response: %+v / %s", reg, rec.Body.String())
	}
	regToken := authToken(t, rec)
	if reg.User.Username != "alice" || reg.User.ID == "" {
		t.Fatalf("bad public user: %+v", reg.User)
	}
	for _, secret := range []string{"supersecret", "passwordHash", "password_hash", "EmailHash"} {
		if strings.Contains(rec.Body.String(), secret) {
			t.Fatalf("register response leaked %q: %s", secret, rec.Body.String())
		}
	}
	users, err := store.ListUsers()
	if err != nil || len(users) != 1 || users[0].PasswordHash == "supersecret" {
		t.Fatalf("bad stored user: %+v %v", users, err)
	}

	duplicate := authRequest(t, srv.Config.Handler, "/api/auth/register", `{"username":"alice","password":"anotherpass"}`)
	if duplicate.Code != http.StatusConflict {
		t.Fatalf("duplicate status %d: %s", duplicate.Code, duplicate.Body.String())
	}
	short := authRequest(t, srv.Config.Handler, "/api/auth/register", `{"username":"bob","password":"short"}`)
	if short.Code != http.StatusBadRequest {
		t.Fatalf("short password status %d", short.Code)
	}

	badLogin := authRequest(t, srv.Config.Handler, "/api/auth/login", `{"username":"alice","password":"wrongpass"}`)
	if badLogin.Code != http.StatusUnauthorized {
		t.Fatalf("bad login status %d", badLogin.Code)
	}
	login := authRequest(t, srv.Config.Handler, "/api/auth/login", `{"username":"ALICE","password":"supersecret"}`)
	if login.Code != http.StatusOK {
		t.Fatalf("login status %d: %s", login.Code, login.Body.String())
	}
	var logged AuthResponse
	if err := json.Unmarshal(login.Body.Bytes(), &logged); err != nil {
		t.Fatal(err)
	}
	if !logged.OK || strings.Contains(login.Body.String(), `"token"`) {
		t.Fatalf("bad login response: %+v / %s", logged, login.Body.String())
	}
	loggedToken := authToken(t, login)
	if loggedToken == regToken {
		t.Fatalf("login did not rotate the session token")
	}

	me := authRequest(t, srv.Config.Handler, "/api/auth/me", `{"token":"`+loggedToken+`"}`)
	if me.Code != http.StatusOK {
		t.Fatalf("me status %d: %s", me.Code, me.Body.String())
	}
	var who AuthResponse
	if err := json.Unmarshal(me.Body.Bytes(), &who); err != nil {
		t.Fatal(err)
	}
	if !who.OK || who.User == nil || who.User.ID != reg.User.ID {
		t.Fatalf("bad me response: %+v", who)
	}
	anon := authRequest(t, srv.Config.Handler, "/api/auth/me", `{"token":""}`)
	if anon.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous me status %d", anon.Code)
	}

	logout := authRequest(t, srv.Config.Handler, "/api/auth/logout", `{"token":"`+loggedToken+`"}`)
	if logout.Code != http.StatusOK {
		t.Fatalf("logout status %d: %s", logout.Code, logout.Body.String())
	}
	after := authRequest(t, srv.Config.Handler, "/api/auth/me", `{"token":"`+loggedToken+`"}`)
	if after.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token still valid: %d", after.Code)
	}
}

func TestLogoutAlwaysClearsCookieAndReportsGuest(t *testing.T) {
	srv, _, store := authServer(t, t.TempDir())
	defer srv.Close()
	defer store.Close()

	reg := authRequest(t, srv.Config.Handler, "/api/auth/register",
		`{"username":"logoutuser","password":"supersecret"}`)
	if reg.Code != http.StatusOK {
		t.Fatalf("register status %d: %s", reg.Code, reg.Body.String())
	}
	var auth AuthResponse
	if err := json.Unmarshal(reg.Body.Bytes(), &auth); err != nil || !auth.OK {
		t.Fatalf("bad register response: %+v %v", auth, err)
	}
	authTokenValue := authToken(t, reg)

	logout := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/auth/logout",
		strings.NewReader(`{"token":"`+authTokenValue+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: authTokenValue, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	srv.Config.Handler.ServeHTTP(logout, req)
	if logout.Code != http.StatusOK {
		t.Fatalf("logout status %d: %s", logout.Code, logout.Body.String())
	}
	var out AuthResponse
	if err := json.Unmarshal(logout.Body.Bytes(), &out); err != nil || !out.OK {
		t.Fatalf("logout body = %s (%v), want ok:true", logout.Body.String(), err)
	}
	var cleared *http.Cookie
	for _, c := range logout.Result().Cookies() {
		if c.Name == sessionCookieName {
			cleared = c
		}
	}
	if cleared == nil {
		t.Fatalf("logout did not clear %s cookie: %v", sessionCookieName, logout.Result().Cookies())
	}
	if cleared.MaxAge >= 0 || cleared.Path != "/" || !cleared.HttpOnly || cleared.SameSite != http.SameSiteLaxMode {
		t.Fatalf("bad logout cookie: %+v", cleared)
	}

	me := httptest.NewRecorder()
	meReq := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	meReq.AddCookie(&http.Cookie{Name: sessionCookieName, Value: authTokenValue, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	srv.Config.Handler.ServeHTTP(me, meReq)
	if me.Code != http.StatusOK {
		t.Fatalf("me status %d: %s", me.Code, me.Body.String())
	}
	var state MeResponse
	if err := json.Unmarshal(me.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if !state.OK || state.Authenticated || state.User != nil {
		t.Fatalf("revoked cookie still authenticated: %+v", state)
	}

	again := authRequest(t, srv.Config.Handler, "/api/auth/logout", `{"token":"missing"}`)
	if again.Code != http.StatusOK || !strings.Contains(again.Body.String(), `"ok":true`) {
		t.Fatalf("repeat logout with missing token = %d %s, want 200 ok", again.Code, again.Body.String())
	}
}

func TestAJAXLogoutEndpointClearsCookieAndGuestState(t *testing.T) {
	srv, _, store := authServer(t, t.TempDir())
	defer srv.Close()
	defer store.Close()

	reg := authRequest(t, srv.Config.Handler, "/api/auth/register",
		`{"username":"ajaxlogout","password":"supersecret"}`)
	if reg.Code != http.StatusOK {
		t.Fatalf("register status %d: %s", reg.Code, reg.Body.String())
	}
	var auth AuthResponse
	if err := json.Unmarshal(reg.Body.Bytes(), &auth); err != nil {
		t.Fatal(err)
	}
	authTokenValue := authToken(t, reg)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/logout", strings.NewReader(""))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: authTokenValue, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	srv.Config.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("ajax logout = %d %s, want 200 ok", rec.Code, rec.Body.String())
	}
	cleared := false
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookieName && c.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Fatalf("ajax logout did not clear cookie: %v", rec.Result().Cookies())
	}

	me := httptest.NewRecorder()
	meReq := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	meReq.AddCookie(&http.Cookie{Name: sessionCookieName, Value: authTokenValue, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	srv.Config.Handler.ServeHTTP(me, meReq)
	var state MeResponse
	if err := json.Unmarshal(me.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if state.Authenticated || state.User != nil {
		t.Fatalf("ajax logout left authenticated state: %+v", state)
	}
}

func TestAccountsSurviveRestartAndGuestsRemainCompatible(t *testing.T) {
	dir := t.TempDir()
	srv, _, store := authServer(t, dir)
	reg := authRequest(t, srv.Config.Handler, "/api/auth/register", `{"username":"bob","password":"longenough"}`)
	if reg.Code != http.StatusOK {
		t.Fatalf("register status %d: %s", reg.Code, reg.Body.String())
	}
	srv.Close()
	store.Close()

	srv2, _, store2 := authServer(t, dir)
	defer srv2.Close()
	defer store2.Close()
	login := authRequest(t, srv2.Config.Handler, "/api/auth/login", `{"username":"bob","password":"longenough"}`)
	if login.Code != http.StatusOK {
		t.Fatalf("login after restart status %d: %s", login.Code, login.Body.String())
	}
	guest := authRequest(t, srv2.Config.Handler, "/api/new", `{"variant":"standard","difficulty":"easy"}`)
	if guest.Code != http.StatusOK {
		t.Fatalf("guest game creation broke: %d %s", guest.Code, guest.Body.String())
	}
}
