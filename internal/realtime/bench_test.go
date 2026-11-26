package realtime

import "testing"

func BenchmarkHubPublishFanout(b *testing.B) {
	h := NewHub()
	const subscribers = 32
	cancels := make([]func(), 0, subscribers)
	for i := 0; i < subscribers; i++ {
		_, cancel := h.Subscribe("bench")
		cancels = append(cancels, cancel)
	}
	defer func() {
		for _, cancel := range cancels {
			cancel()
		}
	}()
	ev := NewEvent("state", "bench", map[string]any{"n": 1})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h.Publish("bench", ev)
	}
}
