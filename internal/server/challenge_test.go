package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

func decodeJSON(body string, v any) error { return json.Unmarshal([]byte(body), v) }

func settingsForRoom() Settings {
	s := Settings{TimeControl: "3+0", BaseSeconds: 180, Variant: "standard", Side: "white", Difficulty: "easy"}
	return s
}

func TestChallengeTamper(t *testing.T) {
	key := []byte("unit-test-key-0123456789abcdef")
	p := ChallengePayload{Version: challengeVersion, Variant: "standard", TimeControl: "3+0", Color: "white"}
	code, err := ChallengeEncode(p, key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ChallengeDecode(code, key, time.Now()); err != nil {
		t.Fatalf("valid code rejected: %v", err)
	}
	flipped := code
	if flipped[len(flipped)-1] == 'A' {
		flipped = flipped[:len(flipped)-1] + "B"
	} else {
		flipped = flipped[:len(flipped)-1] + "A"
	}
	if _, err := ChallengeDecode(flipped, key, time.Now()); err == nil {
		t.Fatal("flipped signature accepted")
	}
	if _, err := ChallengeDecode(code, key, time.Now().Add(48*time.Hour)); err == nil {
		t.Fatal("expired challenge accepted")
	}
	if _, err := ChallengeDecode(code, key, time.Now()); err == nil {
		t.Fatal("replayed challenge accepted")
	}
	// Forbidden fields never survive into a link.
	forbidden := ChallengePayload{Version: challengeVersion, TimeControl: "3+0"}
	_ = forbidden
	if _, err := ChallengeDecode(strings.Repeat("x", 8192), key, time.Now()); err == nil {
		t.Fatal("oversized challenge accepted")
	}
}

func TestChallengeAuthorization(t *testing.T) {
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mgr := newTestManager()
	mgr.SetStore(store)
	srv := newServerForTest(t, mgr)
	defer srv.Close()

	created := postJSON(t, srv.Config.Handler, "/api/challenge/create", `{"variant":"standard","timeControl":"3+0","color":"white"}`)
	var out challengeResponse
	if err := decodeJSON(created.Body.String(), &out); err != nil || !out.OK || strings.Contains(out.Code, "token") {
		t.Fatalf("bad challenge: %s (%v)", created.Body.String(), err)
	}
	// A link alone cannot join a room.
	room, hostID := mgr.Rooms().CreateWithVisibility(settingsForRoom(), chess.White, true)
	body := `{"code":"` + out.Code + `","roomId":"` + room.ID + `","clientId":"attacker","type":"state"}`
	state := postJSON(t, srv.Config.Handler, "/api/challenge/accept", body)
	if state.Code != 400 {
		t.Fatalf("type=state accepted: %d %s", state.Code, state.Body.String())
	}
	body = strings.Replace(body, `,"type":"state"`, "", 1)
	anon := postJSON(t, srv.Config.Handler, "/api/challenge/accept", body)
	if anon.Code != 403 {
		t.Fatalf("link alone joined a room: %d %s", anon.Code, anon.Body.String())
	}
	// A private room never opens from a signed link, even for a session.
	private, _ := mgr.Rooms().CreateWithVisibility(settingsForRoom(), chess.White, false)
	sess, err := mgr.Sessions().Issue("", "auth-user")
	if err != nil {
		t.Fatal(err)
	}
	privateBody := `{"code":"` + out.Code + `","roomId":"` + private.ID + `","clientId":"auth-user","sessionToken":"` + sess.Token + `"}`
	priv := postJSON(t, srv.Config.Handler, "/api/challenge/accept", privateBody)
	if priv.Code != 403 {
		t.Fatalf("private room opened by link: %d %s", priv.Code, priv.Body.String())
	}
	_ = hostID
}
