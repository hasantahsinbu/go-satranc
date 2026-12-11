package realtime

import (
	"sync"
	"testing"
	"time"
)

// MINIPRO-5: a subscriber that never reads must be disconnected once its
// bounded queue fills, instead of silently losing events while the stream
// stays open. Other subscribers and the publisher are unaffected.
func TestMinipro5HubSlowSubscriberClosed(t *testing.T) {
	h := NewHub()
	slowCh, _ := h.Subscribe("room1") // deliberately never read during publish

	fastCh, cancelFast := h.Subscribe("room1")
	defer cancelFast()
	got := make(chan struct{}, 256)
	go func() {
		for range fastCh {
			got <- struct{}{}
		}
		close(got)
	}()

	// Publish in batches, waiting for the reading subscriber to drain
	// each batch before sending the next: a consumer that keeps up is
	// never disconnected, while the never-reading one fills its buffer
	// and is closed. Publishing itself never blocks on either.
	consumed := 0
	for batch := 0; batch < 4; batch++ {
		for i := 0; i < 50; i++ {
			h.Publish("room1", NewEvent("state", "room1", map[string]int{"n": batch*50 + i}))
		}
		for consumed < (batch+1)*50 {
			select {
			case _, ok := <-got:
				if !ok {
					t.Fatalf("fast subscriber disconnected at %d events, want all 200", consumed)
				}
				consumed++
			case <-time.After(5 * time.Second):
				t.Fatalf("fast subscriber stuck at %d events, want %d", consumed, (batch+1)*50)
			}
		}
	}

	// The slow channel holds exactly its 128-event buffer and is then
	// closed: the SSE handler observes the close and ends the stream, so
	// the client reconnects and resyncs via Replay + hello snapshot.
	buffered := 0
	for {
		select {
		case _, ok := <-slowCh:
			if !ok {
				if buffered != 128 {
					t.Fatalf("slow subscriber drained %d buffered events before close, want 128", buffered)
				}
				return
			}
			buffered++
			if buffered > 128 {
				t.Fatalf("slow subscriber received more than its buffer (%d)", buffered)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("slow subscriber stream still open after %d buffered events (silent drop), want closed", buffered)
		}
	}
}

// SubscribeWithReplay must deliver each event exactly once across the
// replay slice and the live channel: replay covers seq > after at
// subscribe time, the channel covers everything published afterwards.
func TestMinipro5SubscribeWithReplayExactOnceSeam(t *testing.T) {
	h := NewHub()
	for i := 1; i <= 5; i++ {
		h.Publish("r", NewEvent("state", "r", map[string]int{"n": i}))
	}
	ch, replay, cancel := h.SubscribeWithReplay("r", 2)
	defer cancel()
	if len(replay) != 3 {
		t.Fatalf("replay len = %d, want 3 (seq 3..5): %+v", len(replay), replay)
	}
	for i, ev := range replay {
		if ev.Seq != uint64(i+3) {
			t.Fatalf("replay[%d].Seq = %d, want %d", i, ev.Seq, i+3)
		}
	}
	h.Publish("r", NewEvent("state", "r", map[string]int{"n": 6}))
	h.Publish("r", NewEvent("state", "r", map[string]int{"n": 7}))
	for want := uint64(6); want <= 7; want++ {
		select {
		case ev := <-ch:
			if ev.Seq != want {
				t.Fatalf("live seq = %d, want %d (duplicate or gap at seam)", ev.Seq, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("live channel missing seq %d", want)
		}
	}
	// Cancel is idempotent and closes the channel exactly once.
	cancel()
	cancel()
	if _, ok := <-ch; ok {
		t.Fatal("channel not closed after cancel drained")
	}
	// A closed room yields a closed channel and no replay.
	h.CloseRoom("r")
	ch2, replay2, cancel2 := h.SubscribeWithReplay("r", 0)
	defer cancel2()
	if len(replay2) != 0 {
		t.Fatalf("closed room replay = %v, want empty", replay2)
	}
	if _, ok := <-ch2; ok {
		t.Fatal("closed room channel not closed")
	}
}

// Concurrent publishers plus a subscribe-with-replay in the middle: the
// combined replay+live stream must be strictly increasing with no
// duplicates and no gaps (total stays under the 256-event replay cap).
func TestMinipro5HubConcurrentSubscribeReplayInvariant(t *testing.T) {
	h := NewHub()
	const publishers = 4
	const perPublisher = 25
	const total = publishers * perPublisher

	var wg sync.WaitGroup
	for p := 0; p < publishers; p++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < perPublisher; i++ {
				h.Publish("r", NewEvent("state", "r", map[string]int{"n": i}))
			}
		}()
	}
	ch, replay, cancel := h.SubscribeWithReplay("r", 0)
	defer cancel()
	wg.Wait()

	seqs := make([]uint64, 0, total)
	for _, ev := range replay {
		seqs = append(seqs, ev.Seq)
	}
	timeout := time.NewTimer(10 * time.Second)
	defer timeout.Stop()
	for len(seqs) < total {
		select {
		case ev, ok := <-ch:
			if !ok {
				t.Fatalf("channel closed at %d/%d events", len(seqs), total)
			}
			seqs = append(seqs, ev.Seq)
		case <-timeout.C:
			t.Fatalf("only %d/%d events delivered across replay+live seam", len(seqs), total)
		}
	}
	for i, s := range seqs {
		if s != uint64(i+1) {
			t.Fatalf("combined stream[%d] = seq %d, want %d (gap/dup/reorder)", i, s, i+1)
		}
	}
}

// The replay buffer is capped: a client reconnecting after more than the
// cap of missed events sees a detectable seq gap (first retained seq > 1),
// which is exactly why the hello snapshot resync exists.
func TestMinipro5ReplayBufferTruncationGap(t *testing.T) {
	h := NewHub()
	for i := 0; i < 300; i++ {
		h.Publish("r", NewEvent("state", "r", map[string]int{"n": i}))
	}
	replay := h.Replay("r", 0)
	if len(replay) != replayBufferLimit {
		t.Fatalf("replay len = %d, want cap %d", len(replay), replayBufferLimit)
	}
	if replay[0].Seq <= 1 {
		t.Fatalf("first retained seq = %d, want >1 so the gap is detectable", replay[0].Seq)
	}
	if replay[len(replay)-1].Seq != 300 {
		t.Fatalf("last retained seq = %d, want 300", replay[len(replay)-1].Seq)
	}
	// Replay from the last seen seq still works at the tail.
	tail := h.Replay("r", 299)
	if len(tail) != 1 || tail[0].Seq != 300 {
		t.Fatalf("tail replay = %+v, want [seq 300]", tail)
	}
}
