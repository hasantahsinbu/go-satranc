package realtime

import "testing"

// MINIPRO-9: the replay buffer became a fixed ring (replayRing). Publishing
// well past capacity must retain exactly the newest replayBufferLimit
// events, in sequence order, across the wrap boundary.
func TestMinipro9ReplayRingWrapsInOrder(t *testing.T) {
	h := NewHub()
	const total = replayBufferLimit + 44
	for i := 1; i <= total; i++ {
		h.Publish("ring", NewEvent("state", "ring", map[string]any{"n": i}))
	}
	got := h.Replay("ring", 0)
	if len(got) != replayBufferLimit {
		t.Fatalf("replay len = %d, want %d", len(got), replayBufferLimit)
	}
	for i, ev := range got {
		wantSeq := uint64(total - replayBufferLimit + 1 + i)
		if ev.Seq != wantSeq {
			t.Fatalf("replay[%d].Seq = %d, want %d", i, ev.Seq, wantSeq)
		}
	}
	// Tail slice and the atomic subscribe+replay seam see the same order.
	tail := h.Replay("ring", total-3)
	if len(tail) != 3 {
		t.Fatalf("tail len = %d, want 3", len(tail))
	}
	events, replay, cancel := h.SubscribeWithReplay("ring", total-2)
	defer cancel()
	if len(replay) != 2 || replay[0].Seq != uint64(total-1) || replay[1].Seq != uint64(total) {
		t.Fatalf("subscribe replay = %+v, want last two seqs", replay)
	}
	_ = events
	// Publishing after the wrap keeps overwriting the oldest slot.
	h.Publish("ring", NewEvent("state", "ring", map[string]any{"n": total + 1}))
	got = h.Replay("ring", 0)
	if got[0].Seq != uint64(total-replayBufferLimit+2) || got[len(got)-1].Seq != uint64(total+1) {
		t.Fatalf("after wrap+: first=%d last=%d", got[0].Seq, got[len(got)-1].Seq)
	}
}
