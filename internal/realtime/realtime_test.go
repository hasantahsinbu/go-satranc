package realtime

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"testing"
	"time"
)

func TestHubPublishSubscribe(t *testing.T) {
	h := NewHub()
	ch, cancel := h.Subscribe("room1")
	defer cancel()
	h.Publish("room1", NewEvent("state", "room1", map[string]string{"x": "1"}))
	select {
	case ev := <-ch:
		if ev.Type != "state" || ev.Room != "room1" || ev.Seq != 1 || string(ev.Data) != `{"x":"1"}` {
			t.Fatalf("unexpected event %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("event not delivered")
	}
	h.Publish("room1", NewEvent("move", "room1", nil))
	select {
	case ev := <-ch:
		if ev.Seq != 2 {
			t.Fatalf("expected seq 2, got %d", ev.Seq)
		}
	case <-time.After(time.Second):
		t.Fatal("second event not delivered")
	}
}

func TestHubRoomIsolation(t *testing.T) {
	h := NewHub()
	a, ca := h.Subscribe("a")
	b, cb := h.Subscribe("b")
	defer ca()
	defer cb()
	h.Publish("a", NewEvent("state", "a", nil))
	select {
	case <-a:
	case <-time.After(time.Second):
		t.Fatal("room a missed event")
	}
	select {
	case <-b:
		t.Fatal("room b received room a event")
	case <-time.After(50 * time.Millisecond):
	}
}

func TestCreateTokenRequest(t *testing.T) {
	if _, err := CreateTokenRequest("bad-key", "c1"); err == nil {
		t.Fatal("malformed key accepted")
	}
	key := "app1.key2:secret3"
	tr, err := CreateTokenRequest(key, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if tr.KeyName != "app1.key2" || tr.ClientID != "alice" || tr.Nonce == "" || tr.MAC == "" {
		t.Fatalf("incomplete token request %+v", tr)
	}
	signText := fmt.Sprintf("%s\n%s\n%d\n%s\n%s\n%d\n",
		tr.KeyName, tr.Nonce, tr.Timestamp, tr.Capability, tr.ClientID, tr.TTL)
	mac := hmac.New(sha256.New, []byte("secret3"))
	_, _ = mac.Write([]byte(signText))
	if tr.MAC != base64.StdEncoding.EncodeToString(mac.Sum(nil)) {
		t.Fatal("MAC does not verify against canonical signing string")
	}
}

func TestRoomID(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		id := RoomID()
		if len(id) != 6 {
			t.Fatalf("bad room id %q", id)
		}
		if seen[id] {
			t.Fatalf("duplicate room id %q", id)
		}
		seen[id] = true
	}
}

func TestModeFromEnv(t *testing.T) {
	if ModeFromEnv("") != ModeInternal || ModeFromEnv("INTERNAL") != ModeInternal || ModeFromEnv("unknown") != ModeInternal {
		t.Fatal("unexpected mode resolution")
	}
}

func TestAblyTransportMirrorsToHub(t *testing.T) {
	a := NewAbly("")
	ch, cancel := a.Subscribe("x")
	defer cancel()
	a.Publish("x", NewEvent("state", "x", nil))
	select {
	case ev := <-ch:
		if ev.Type != "state" {
			t.Fatalf("unexpected event %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("Ably transport did not mirror to hub")
	}
	if a.Mode() != ModeAbly {
		t.Fatal("wrong mode")
	}
}

func TestHubReplayAfterLastEventID(t *testing.T) {
	h := NewHub()
	for i := 0; i < 5; i++ {
		h.Publish("replay-room", NewEvent("state", "replay-room", map[string]any{"n": i}))
	}
	got := h.Replay("replay-room", 3)
	if len(got) != 2 {
		t.Fatalf("replay count = %d, want 2", len(got))
	}
	if got[0].Seq != 4 || got[1].Seq != 5 {
		t.Fatalf("unexpected replay sequence: %d,%d", got[0].Seq, got[1].Seq)
	}
	h.CloseRoom("replay-room")
	if replay := h.Replay("replay-room", 0); len(replay) != 0 {
		t.Fatalf("buffer not cleared on CloseRoom: %d", len(replay))
	}
}
