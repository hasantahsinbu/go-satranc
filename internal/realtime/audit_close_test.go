package realtime

import (
	"testing"
	"time"
)

func TestAuditClosedRoomCannotBeResurrectedByLateSubscriber(t *testing.T) {
	h := NewHub()
	first, cancel := h.Subscribe("room")
	h.CloseRoom("room")
	cancel()
	if _, open := <-first; open {
		t.Fatal("original subscriber remained open")
	}
	late, lateCancel := h.Subscribe("room")
	defer lateCancel()
	if _, open := <-late; open {
		t.Fatal("late subscriber resurrected a closed room")
	}
	if ev := h.publishSequenced("room", NewEvent("state", "room", nil)); ev.Seq != 0 {
		t.Fatalf("closed room accepted publication: %+v", ev)
	}
	if replay := h.Replay("room", 0); len(replay) != 0 {
		t.Fatalf("closed room rebuilt replay state: %+v", replay)
	}

	h.mu.Lock()
	h.closed["room"] = time.Now().Add(-roomClosedTombstoneTTL)
	h.mu.Unlock()
	reopened, reopenCancel := h.Subscribe("room")
	defer reopenCancel()
	h.Publish("room", NewEvent("state", "room", nil))
	select {
	case ev, open := <-reopened:
		if !open || ev.Seq != 1 {
			t.Fatalf("expired tombstone did not permit clean reuse: %+v, open=%v", ev, open)
		}
	case <-time.After(time.Second):
		t.Fatal("expired tombstone did not reopen subscription")
	}
}
