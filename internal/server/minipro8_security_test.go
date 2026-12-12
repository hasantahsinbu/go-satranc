package server

// MINIPRO-8 security regression suite: password hashing vectors and login
// timing equalisation, cookie Secure derivation, the cross-origin mutation
// guard, IDOR negatives (single-player games, rooms, fair-play telemetry,
// arena reports), auth/room rate limits, crypto/rand fail-closed behaviour,
// and hashed-at-rest session tokens. No t.Parallel: tests that swap
// package-level state (trusted proxies, the room cap, crypto/rand.Reader)
// must not run concurrently with the rest of the package.

import (
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/realtime"
	"go-satranc/internal/storage"
)

func TestMinipro8PBKDF2Vectors(t *testing.T) {
	// RFC 7677 PBKDF2-HMAC-SHA256 vectors for password="password", salt="salt".
	vectors := []struct {
		iter int
		want string
	}{
		{1, "120fb6cffcf8b32c43e7225256c4f837a86548c92ccc35480805987cb70be17b"},
		{2, "ae4d0c95af6b46d32d0adff928f06dd02a303f8ef3c251dfd6e2d85a95474c43"},
		{4096, "c5e478d59288c841aa530db6845c4c8d962893a001ce4e11a4963873aa98134a"},
	}
	for _, tc := range vectors {
		got := hex.EncodeToString(pbkdf2Key([]byte("password"), []byte("salt"), tc.iter, 32))
		if got != tc.want {
			t.Fatalf("iter=%d: got %s want %s", tc.iter, got, tc.want)
		}
	}
	encoded, err := hashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" || parts[1] != "600000" {
		t.Fatalf("unexpected hash format: %q", encoded)
	}
	if len(parts[2]) != 32 || len(parts[3]) != 64 {
		t.Fatalf("salt/key lengths: salt=%d key=%d hex chars", len(parts[2]), len(parts[3]))
	}
	if !verifyPassword(encoded, "correct horse battery staple") {
		t.Fatal("round-trip verify failed")
	}
	if verifyPassword(encoded, "correct horse battery staple!") {
		t.Fatal("wrong password verified")
	}
	// A stored hash demanding an absurd iteration count is rejected, not run.
	evil := "pbkdf2-sha256$99999999$" + parts[2] + "$" + parts[3]
	if verifyPassword(evil, "correct horse battery staple") {
		t.Fatal("over-iterated hash verified")
	}
	if verifyPassword("oauth$google$1$"+encoded, "correct horse battery staple") {
		t.Fatal("OAuth-marker hash verified as a password")
	}
}

func minipro8MedianDuration(samples []time.Duration) time.Duration {
	for i := 0; i < len(samples); i++ {
		for j := i + 1; j < len(samples); j++ {
			if samples[j] < samples[i] {
				samples[i], samples[j] = samples[j], samples[i]
			}
		}
	}
	return samples[len(samples)/2]
}

func TestMinipro8LoginTimingEqualized(t *testing.T) {
	srv, mgr, store := authServer(t, t.TempDir())
	defer srv.Close()
	defer store.Close()
	accounts := mgr.Accounts()
	if _, _, err := accounts.Register("timingalice", "password123", ""); err != nil {
		t.Fatal(err)
	}
	// An OAuth-only account (marker-tagged hash) must fail just as slowly.
	id, err := newUserID()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.PutUser(storage.User{ID: id, Username: "oauthonly8", PasswordHash: "oauth$google$42$pbkdf2-sha256$1$00$00", CreatedAt: time.Now().UTC()}); err != nil { // #nosec G101 -- dummy OAuth marker hash fixture, not a credential
		t.Fatal(err)
	}
	measure := func(username string) (time.Duration, error) {
		start := time.Now()
		_, _, err := accounts.Login(username, "wrong-password")
		return time.Since(start), err
	}
	// Warm up (first call per path pays any lazily-built state).
	_, _ = measure("timingalice")
	_, _ = measure("timingghost")
	wrongTimes := make([]time.Duration, 0, 3)
	for range 3 {
		d, err := measure("timingalice")
		if !errors.Is(err, errBadCredentials) {
			t.Fatalf("wrong-password login err=%v", err)
		}
		wrongTimes = append(wrongTimes, d)
	}
	wrong := minipro8MedianDuration(wrongTimes)
	for _, name := range []string{"timingghost", "oauthonly8"} {
		ghostTimes := make([]time.Duration, 0, 3)
		for range 3 {
			d, err := measure(name)
			if !errors.Is(err, errBadCredentials) {
				t.Fatalf("%s login err=%v, want the generic credential error", name, err)
			}
			ghostTimes = append(ghostTimes, d)
		}
		ghost := minipro8MedianDuration(ghostTimes)
		// Post-fix both paths burn one 600k-iteration PBKDF2 (measured
		// 130-560ms on the target phone, thermals permitting). Pre-fix the
		// not-found path returned after a map lookup (~microseconds). The
		// absolute floor is the sharp discriminator; the loose ratio guards
		// against a path that only sometimes burns the dummy verify.
		if ghost < 50*time.Millisecond || ghost < wrong/4 {
			t.Fatalf("%s login too fast (%v vs wrong-password %v): username enumeration via timing", name, ghost, wrong)
		}
		t.Logf("%s median=%v wrong-password median=%v", name, ghost, wrong)
	}
}

func TestMinipro8ReservedUsernamesRejected(t *testing.T) {
	srv, mgr, store := authServer(t, t.TempDir())
	defer srv.Close()
	defer store.Close()
	accounts := mgr.Accounts()
	reserved := []string{"admin", "ADMIN", "administrator", "system", "root", "support", "staff", "moderator", "mod", "official", "helpdesk", "owner", "guest"}
	for _, name := range reserved {
		if _, _, err := accounts.Register(name, "password123", ""); err == nil {
			t.Errorf("reserved username %q registered", name)
		}
	}
	// Near-misses that merely contain a reserved word stay available.
	for _, name := range []string{"admin123", "systemuser", "moderator1"} {
		if _, _, err := accounts.Register(name, "password123", ""); err != nil {
			t.Errorf("ordinary username %q rejected: %v", name, err)
		}
	}
}

func TestMinipro8UsernameRules(t *testing.T) {
	srv, mgr, store := authServer(t, t.TempDir())
	defer srv.Close()
	defer store.Close()
	accounts := mgr.Accounts()
	bad := map[string]string{
		"ab":                    "too short",
		strings.Repeat("a", 33): "too long",
		"_leading":              "leading underscore",
		"-leading":              "leading dash",
		"has space":             "space",
		"аdmin":                 "cyrillic look-alike",
		"user@host":             "at sign",
		"validname\x00byte":     "NUL byte",
		"validname":             "password too short (see below)",
	}
	for name, why := range bad {
		pw := "password123"
		if why == "password too short (see below)" {
			pw = "short"
			why = "short password"
		}
		if _, _, err := accounts.Register(name, pw, ""); err == nil {
			t.Errorf("%s (%q) registered, want rejection", why, name)
		}
	}
	// Case is normalised: Alice9 is stored (and findable) as alice9.
	user, _, err := accounts.Register("Alice9", "password123", "")
	if err != nil {
		t.Fatalf("Alice9: %v", err)
	}
	if user.Username != "alice9" {
		t.Fatalf("stored username = %q, want alice9", user.Username)
	}
}

func TestMinipro8CookieSecureTrustedProxyOnly(t *testing.T) {
	setCookie := func(req *http.Request) string {
		rec := httptest.NewRecorder()
		setSessionCookie(rec, req, "token-value")
		return rec.Header().Get("Set-Cookie")
	}
	mkReq := func(tlsOn bool, remote, proto string) *http.Request {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
		req.RemoteAddr = remote
		if proto != "" {
			req.Header.Set("X-Forwarded-Proto", proto)
		}
		if tlsOn {
			req.TLS = &tls.ConnectionState{}
		}
		return req
	}
	// A forged X-Forwarded-Proto from a public client must not set Secure.
	cookie := setCookie(mkReq(false, "198.51.100.9:443", "https"))
	if strings.Contains(cookie, "Secure") {
		t.Fatalf("forged X-Forwarded-Proto produced Secure cookie: %s", cookie)
	}
	for _, want := range []string{"HttpOnly", "SameSite=Lax", "Path=/"} {
		if !strings.Contains(cookie, want) {
			t.Errorf("session cookie missing %q: %s", want, cookie)
		}
	}
	// Real TLS sets Secure.
	if cookie = setCookie(mkReq(true, "198.51.100.9:443", "")); !strings.Contains(cookie, "Secure") {
		t.Fatalf("TLS request did not set Secure: %s", cookie)
	}
	// A trusted proxy reporting https sets Secure.
	previous := trustedProxyNetworks
	trustedProxyNetworks = parseTrustedProxies("127.0.0.1/32")
	defer func() { trustedProxyNetworks = previous }()
	if cookie = setCookie(mkReq(false, "127.0.0.1:8080", "https")); !strings.Contains(cookie, "Secure") {
		t.Fatalf("trusted-proxy https did not set Secure: %s", cookie)
	}
	// The deletion cookie mirrors Secure on TLS so browsers drop the right one.
	rec := httptest.NewRecorder()
	expireSessionCookie(rec, mkReq(true, "198.51.100.9:443", ""))
	if got := rec.Header().Get("Set-Cookie"); !strings.Contains(got, "Secure") || !strings.Contains(got, "gs_session=") {
		t.Fatalf("expire cookie = %q, want Secure deletion of gs_session", got)
	}
}

func TestMinipro8OriginGuard(t *testing.T) {
	called := false
	handler := SecurityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	do := func(method, origin string) *httptest.ResponseRecorder {
		called = false
		req := httptest.NewRequest(method, "/api/room/move", strings.NewReader(`{}`))
		req.Host = "example.com"
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	cases := []struct {
		name       string
		method     string
		origin     string
		wantCode   int
		wantCalled bool
	}{
		{"cross-origin POST", http.MethodPost, "https://evil.example", 403, false},
		{"opaque Origin", http.MethodPost, "null", 403, false},
		{"same-origin POST", http.MethodPost, "http://example.com", 200, true},
		{"same-origin POST with port", http.MethodPost, "http://example.com:8080", 403, false},
		{"no Origin (non-browser)", http.MethodPost, "", 200, true},
		{"cross-origin GET", http.MethodGet, "https://evil.example", 200, true},
		{"cross-origin DELETE", http.MethodDelete, "https://evil.example", 403, false},
	}
	for _, tc := range cases {
		rec := do(tc.method, tc.origin)
		if rec.Code != tc.wantCode || called != tc.wantCalled {
			t.Errorf("%s: code=%d called=%v, want %d/%v", tc.name, rec.Code, called, tc.wantCode, tc.wantCalled)
		}
		if rec.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("%s: unexpected CORS header %q", tc.name, rec.Header().Get("Access-Control-Allow-Origin"))
		}
	}
}

func minipro8Request(t *testing.T, h http.Handler, method, path, body string, cookies map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for name, value := range cookies {
		req.AddCookie(&http.Cookie{Name: name, Value: value, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestMinipro8SinglePlayerGameIDOR(t *testing.T) {
	mgr := newTestManager()
	h := APIHandler(mgr)
	tokA := issueHostSession(t, mgr, "owner-a")
	tokB := issueHostSession(t, mgr, "intruder-b")
	asA := map[string]string{sessionCookieName: tokA}
	asB := map[string]string{sessionCookieName: tokB}

	created := minipro8Request(t, h, http.MethodPost, "/api/newgame", `{"timeControl":"unlimited"}`, asA)
	if created.Code != http.StatusOK {
		t.Fatalf("create as owner = %d %s", created.Code, created.Body.String())
	}
	var game GameResponse
	if err := json.Unmarshal(created.Body.Bytes(), &game); err != nil || game.ID == "" || game.State == nil {
		t.Fatalf("create response: err=%v %+v", err, game)
	}
	gameID := game.ID
	initialFEN := game.State.FEN

	denied := []struct {
		name   string
		method string
		path   string
		body   string
		cookie map[string]string
	}{
		{"move", http.MethodPost, "/api/move", `{"gameId":"` + gameID + `","from":"e2","to":"e4","sessionToken":"` + tokB + `"}`, nil},
		{"state", http.MethodGet, "/api/state?gameId=" + gameID + "&sessionToken=" + tokB, "", nil},
		{"state no credential", http.MethodGet, "/api/state?gameId=" + gameID, "", nil},
		{"pgn", http.MethodGet, "/api/pgn?gameId=" + gameID + "&sessionToken=" + tokB, "", nil},
		{"resign", http.MethodPost, "/api/game/" + gameID + "/resign", `{"sessionToken":"` + tokB + `"}`, nil},
		{"offer draw", http.MethodPost, "/api/game/" + gameID + "/draw", `{"sessionToken":"` + tokB + `"}`, nil},
		{"abort", http.MethodPost, "/api/abort", `{"gameId":"` + gameID + `","sessionToken":"` + tokB + `"}`, nil},
		{"rematch", http.MethodPost, "/api/rematch", `{"gameId":"` + gameID + `","sessionToken":"` + tokB + `"}`, nil},
		{"claim draw", http.MethodPost, "/api/claim", `{"gameId":"` + gameID + `","sessionToken":"` + tokB + `"}`, nil},
		{"fairplay report", http.MethodGet, "/api/game/" + gameID + "/fairplay", "", asB},
		{"fairplay telemetry", http.MethodPost, "/api/game/" + gameID + "/telemetry?clientId=x", `{"blurs":5}`, asB},
	}
	for _, tc := range denied {
		rec := minipro8Request(t, h, tc.method, tc.path, tc.body, tc.cookie)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s by non-owner = %d %s, want 403", tc.name, rec.Code, rec.Body.String())
		}
	}
	// The game is untouched: owner still sees the initial position, online.
	st := minipro8Request(t, h, http.MethodGet, "/api/state?gameId="+gameID, "", asA)
	if st.Code != http.StatusOK {
		t.Fatalf("owner state = %d %s", st.Code, st.Body.String())
	}
	var stateResp GameResponse
	if err := json.Unmarshal(st.Body.Bytes(), &stateResp); err != nil || stateResp.State == nil {
		t.Fatalf("owner state decode: %v", err)
	}
	if stateResp.State.FEN != initialFEN {
		t.Fatalf("position changed by intruder actions: %s -> %s", initialFEN, stateResp.State.FEN)
	}
	if stateResp.State.Status == "finished" {
		t.Fatal("intruder resign/abort finished the owner's game")
	}
	// Positive control: the owner can still resign.
	rec := minipro8Request(t, h, http.MethodPost, "/api/game/"+gameID+"/resign", `{}`, asA)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner resign = %d %s, want 200", rec.Code, rec.Body.String())
	}
}

func TestMinipro8RoomIDORNegatives(t *testing.T) {
	mgr := newTestManager()
	h := APIHandler(mgr)
	tokB := issueHostSession(t, mgr, "outsider-b") // installs a session manager

	created := minipro8Request(t, h, http.MethodPost, "/api/room/create", `{"timeControl":"unlimited"}`, nil)
	if created.Code != http.StatusOK {
		t.Fatalf("room create = %d %s", created.Code, created.Body.String())
	}
	var room RoomResponse
	if err := json.Unmarshal(created.Body.Bytes(), &room); err != nil || room.RoomID == "" || room.SeatToken == "" {
		t.Fatalf("room create response: %v %+v", err, room)
	}
	joined := minipro8Request(t, h, http.MethodPost, "/api/room/join", `{"roomId":"`+room.RoomID+`"}`, nil)
	var guest RoomResponse
	if err := json.Unmarshal(joined.Body.Bytes(), &guest); err != nil || guest.SeatToken == "" {
		t.Fatalf("room join: %v %s", err, joined.Body.String())
	}
	started := minipro8Request(t, h, http.MethodPost, "/api/room/start", `{"roomId":"`+room.RoomID+`","clientId":"`+room.SeatToken+`"}`, nil)
	if started.Code != http.StatusOK {
		t.Fatalf("room start = %d %s", started.Code, started.Body.String())
	}

	// Resigning with only the host's PUBLIC seat id (no seat token, no session):
	// the public id is visible in lobby/state payloads and must not authorise.
	rec := minipro8Request(t, h, http.MethodPost, "/api/room/action",
		`{"roomId":"`+room.RoomID+`","clientId":"`+room.ClientID+`","action":"resign"}`, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("resign by public seat id = %d %s, want 403", rec.Code, rec.Body.String())
	}
	// Accepting a draw with another seat's public id likewise.
	rec = minipro8Request(t, h, http.MethodPost, "/api/room/action",
		`{"roomId":"`+room.RoomID+`","clientId":"`+guest.ClientID+`","action":"acceptDraw"}`, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("acceptDraw by public seat id = %d %s, want 403", rec.Code, rec.Body.String())
	}
	// A registered outsider cannot read a private room's state via sessionToken.
	rec = minipro8Request(t, h, http.MethodGet, "/api/room/state?roomId="+room.RoomID+"&sessionToken="+tokB, "", nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("private room state by outsider = %d %s, want 403", rec.Code, rec.Body.String())
	}
	// The match is still alive and playable by its host.
	rec = minipro8Request(t, h, http.MethodPost, "/api/room/move",
		`{"roomId":"`+room.RoomID+`","clientId":"`+room.SeatToken+`","from":"e2","to":"e4"}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("host move after IDOR attempts = %d %s, want 200", rec.Code, rec.Body.String())
	}
}

func TestMinipro8FairPlayTelemetryRequiresSeat(t *testing.T) {
	mgr := newTestManager()
	_ = issueHostSession(t, mgr, "seat-user") // install the session manager
	room, hostID := mgr.Rooms().CreateWithVisibility(Settings{TimeControl: "unlimited"}, chess.White, true)
	_ = hostID
	h := APIHandler(mgr)

	// Anonymous telemetry against a PUBLIC room game was accepted via the
	// public-read bypass; a write must require the seat.
	req := httptest.NewRequest(http.MethodPost, "/api/game/"+room.Game.ID+"/telemetry", strings.NewReader(`{"blurs":9}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("anonymous telemetry on public room game = %d %s, want 403", rec.Code, rec.Body.String())
	}
	// The seat holder can still report.
	req = httptest.NewRequest(http.MethodPost, "/api/game/"+room.Game.ID+"/telemetry?clientId="+room.Host.Token, strings.NewReader(`{"blurs":2}`))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("seat telemetry = %d %s, want 200", rec.Code, rec.Body.String())
	}
	room.Game.mu.Lock()
	blurs := room.Game.tabBlurs
	room.Game.mu.Unlock()
	if blurs != 2 {
		t.Fatalf("tabBlurs after seat report = %d, want 2 (only the legitimate report counted)", blurs)
	}
	// Public report read stays available (spectator-grade data).
	req = httptest.NewRequest(http.MethodGet, "/api/game/"+room.Game.ID+"/fairplay", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("public fairplay report = %d %s, want 200", rec.Code, rec.Body.String())
	}
	// Private room report without a seat is refused.
	priv, _ := mgr.Rooms().CreateWithVisibility(Settings{TimeControl: "unlimited"}, chess.White, false)
	req = httptest.NewRequest(http.MethodGet, "/api/game/"+priv.Game.ID+"/fairplay", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("private fairplay report anonymous = %d %s, want 403", rec.Code, rec.Body.String())
	}
}

func TestMinipro8ArenaFairPlayHostOnly(t *testing.T) {
	mgr := newTestManager()
	h := APIHandler(mgr)
	hostToken := issueHostSession(t, mgr, "arena-host-8")
	otherToken := issueHostSession(t, mgr, "arena-other-8")
	created := postJSON(t, h, "/api/tournaments", `{"name":"FP","durationMinutes":15,"baseSeconds":180,"maxPlayers":4,"isPublic":true,"playerId":"arena-host-8","sessionToken":"`+hostToken+`"}`)
	var arena ArenaResponse
	if err := json.Unmarshal(created.Body.Bytes(), &arena); err != nil || !arena.OK || arena.ID == "" {
		t.Fatalf("arena create: %v %s", err, created.Body.String())
	}
	get := func(query string) int {
		req := httptest.NewRequest(http.MethodGet, "/api/arena/"+arena.ID+"/fairplay?"+query, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := get(""); code != http.StatusForbidden {
		t.Fatalf("arena fairplay anonymous = %d, want 403", code)
	}
	if code := get("sessionToken=" + otherToken); code != http.StatusForbidden {
		t.Fatalf("arena fairplay by non-host user = %d, want 403", code)
	}
	if code := get("sessionToken=" + hostToken); code != http.StatusOK {
		t.Fatalf("arena fairplay by host = %d, want 200", code)
	}
	if arena.HostKey != "" {
		if code := get("hostKey=" + arena.HostKey); code != http.StatusOK {
			t.Fatalf("arena fairplay by host key = %d, want 200", code)
		}
	}
}

func TestMinipro8AuthRateLimit(t *testing.T) {
	mgr := newTestManager()
	h := APIHandler(mgr)
	post := func(path string) int {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{`))
		req.RemoteAddr = "192.0.2.77:9000"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	for i := 0; i < 30; i++ {
		if code := post("/api/auth/login"); code == http.StatusTooManyRequests {
			t.Fatalf("login request %d rate-limited early", i)
		}
	}
	if code := post("/api/auth/login"); code != http.StatusTooManyRequests {
		t.Fatalf("31st login from one IP = %d, want 429", code)
	}
	// The strict tier is one bucket per IP across auth endpoints: register
	// from the same IP is throttled too.
	if code := post("/api/auth/register"); code != http.StatusTooManyRequests {
		t.Fatalf("register after login flood from same IP = %d, want 429", code)
	}
	// A different IP keeps its own budget.
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{`))
	req.RemoteAddr = "192.0.2.78:9000"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code == http.StatusTooManyRequests {
		t.Fatal("different IP throttled by another client's flood")
	}
}

func TestMinipro8RoomCreateCap(t *testing.T) {
	previous := maxActiveRooms
	maxActiveRooms = 3
	defer func() { maxActiveRooms = previous }()

	mgr := newTestManager()
	h := APIHandler(mgr)
	for i := 0; i < 3; i++ {
		rec := minipro8Request(t, h, http.MethodPost, "/api/room/create", `{"timeControl":"unlimited"}`, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("room create %d = %d %s", i, rec.Code, rec.Body.String())
		}
	}
	rec := minipro8Request(t, h, http.MethodPost, "/api/room/create", `{"timeControl":"unlimited"}`, nil)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("room create beyond cap = %d %s, want 429", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("429 response missing Retry-After")
	}
	if got := mgr.RoomCount(); got != 3 {
		t.Fatalf("RoomCount=%d, want 3", got)
	}
}

type minipro8FailingReader struct{}

func (minipro8FailingReader) Read([]byte) (int, error) { return 0, errors.New("forced rand failure") }

func TestMinipro8RandFailureFailsClosed(t *testing.T) {
	// This test swaps the process-wide crypto/rand Reader; it must stay
	// sequential (no t.Parallel anywhere in this file).
	previous := rand.Reader
	rand.Reader = minipro8FailingReader{}
	defer func() { rand.Reader = previous }()

	expectPanic := func(name string, fn func()) {
		t.Helper()
		defer func() {
			r := recover()
			if r == nil {
				t.Errorf("%s with failing crypto/rand did not panic (fail-open fallback?)", name)
				return
			}
			if !strings.Contains(fmt.Sprint(r), "crypto/rand") {
				t.Errorf("%s panic = %v, want a crypto/rand failure message", name, r)
			}
		}()
		fn()
	}
	expectPanic("randomToken", func() { _ = randomToken(12) })
	expectPanic("realtime.Secret", func() { _ = realtime.Secret() })
	expectPanic("realtime.RoomID", func() { _ = realtime.RoomID() })
}

func TestMinipro8SessionTokenHashedAtRest(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	sm := NewSessionManager(store)
	sess, err := sm.Issue("user-hashed-8", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, found, _ := store.GetSession(sess.Token); found {
		t.Fatal("raw session token is the store key")
	}
	stored, found, err := store.GetSession(sessionStoreKey(sess.Token))
	if err != nil || !found {
		t.Fatalf("hashed lookup: found=%v err=%v", found, err)
	}
	if stored.Token == sess.Token || stored.UserID != "user-hashed-8" {
		t.Fatalf("stored record = %+v", stored)
	}
	// The raw credential must not appear anywhere in the durable files.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err == nil && strings.Contains(string(data), sess.Token) {
			t.Fatalf("raw session token persisted in %s", e.Name())
		}
	}
	// A "restarted" manager validates via the hashed key, and revocation works.
	sm2 := NewSessionManager(store)
	if _, ok := sm2.Validate(sess.Token); !ok {
		t.Fatal("restarted manager rejected a valid token")
	}
	sm2.Revoke(sess.Token)
	if _, ok := sm2.Validate(sess.Token); ok {
		t.Fatal("revoked token still validates")
	}
	if _, found, _ := store.GetSession(sessionStoreKey(sess.Token)); found {
		t.Fatal("revoked session still in store")
	}
}
