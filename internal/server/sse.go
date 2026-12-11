package server

import (
	"errors"
	"fmt"
	"net/http"
	"time"
)

// ssePrepare validates streaming support, writes the standard headers and the
// initial comment, and applies a write deadline. A caller that ignores this
// bool must not use the response as a stream.
func ssePrepare(w http.ResponseWriter) (http.Flusher, bool) {
	f, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return nil, false
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(30 * time.Second))
	if _, err := w.Write([]byte(": connected\n\n")); err != nil {
		return nil, false
	}
	f.Flush()
	return f, true
}

// sseWrite applies a bounded write deadline and propagates both the write and
// flush error. A stalled reader therefore returns the handler instead of
// pinning a goroutine forever with WriteTimeout=0.
func sseWrite(w http.ResponseWriter, f http.Flusher, parts ...string) error {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(30 * time.Second))
	for _, part := range parts {
		if _, err := fmt.Fprint(w, part); err != nil { // #nosec G705 -- event-stream frames are server-generated JSON, Content-Type is text/event-stream, not HTML
			return err
		}
	}
	if err := http.NewResponseController(w).Flush(); err != nil {
		if errors.Is(err, http.ErrNotSupported) {
			f.Flush()
			return nil
		}
		return err
	}
	return nil
}
