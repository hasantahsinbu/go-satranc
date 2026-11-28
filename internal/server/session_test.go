package server

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

func TestSessionIssueValidateAndSeatAuthorization(t *testing.T) {
	sessions := NewSessionManager(nil)
	sess, err := sessions.Issue("", "guest-1")
	if err != nil {
		t.Fatal(err)
	}
	got, ok := sessions.Validate(sess.Token)
	if !ok || got.GuestID != "guest-1" {
		t.Fatalf("session validation failed: %+v %v", got, ok)
	}
	mgr := NewManagerWithConfig("internal", "")
	room, _ := mgr.Rooms().CreateWithVisibility(Settings{Variant: "standard", BaseSeconds: 180, TimeControl: "3+0"}, chess.White, false)
	if _, err := mgr.Rooms().Join(room.ID, "guest-1"); err != nil {
		t.Fatal(err)
	}
	room.mu.Lock()
	valid := sessions.AuthorizeSeat(room, "guest-1", sess.Token)
	legacy := sessions.AuthorizeSeat(room, "guest-1", "")
	foreign := sessions.AuthorizeSeat(room, "guest-2", "")
	badToken := sessions.AuthorizeSeat(room, "guest-1", "not-a-token")
	room.mu.Unlock()
	room.mu.Lock()
	hostTokenCredential := sessions.AuthorizeSeat(room, room.Host.Token, "")
	guestTokenCredential := sessions.AuthorizeSeat(room, room.Guest.Token, "")
	room.mu.Unlock()
	// A client id alone is no longer an authority; possession of the seat token
	// or a session bound to the seat is required.
	if !valid || legacy || foreign || badToken || !hostTokenCredential || !guestTokenCredential {
		t.Fatalf("authz matrix: valid=%v legacy=%v foreign=%v badToken=%v hostToken=%v guestToken=%v",
			valid, legacy, foreign, badToken, hostTokenCredential, guestTokenCredential)
	}
}

func TestSessionSweepExpired(t *testing.T) {
	sm := NewSessionManager(nil)
	sess, err := sm.Issue("user", "")
	if err != nil {
		t.Fatal(err)
	}
	if removed := sm.SweepExpired(time.Now()); removed != 0 {
		t.Fatalf("fresh session swept: %d", removed)
	}
	if removed := sm.SweepExpired(time.Now().Add(25 * time.Hour)); removed != 1 {
		t.Fatalf("stale sessions swept = %d, want 1", removed)
	}
	if _, ok := sm.Validate(sess.Token); ok {
		t.Fatal("swept session still valid")
	}
}

func TestSessionManagerPersistsWhenStoreAvailable(t *testing.T) {
	st, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sessions := NewSessionManager(st)
	sess, err := sessions.Issue("user-1", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := sessions.Validate(sess.Token); !ok {
		t.Fatal("issued session not immediately valid")
	}
	reopened := NewSessionManager(st)
	if _, ok := reopened.Validate(sess.Token); !ok {
		t.Fatal("issued session not valid after store reopen")
	}
}
