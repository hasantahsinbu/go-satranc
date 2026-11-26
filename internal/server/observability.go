package server

import (
	"encoding/json"
	"log"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
)

// MetricsSnapshot is the JSON shape served by /api/metrics.
type MetricsSnapshot struct {
	OK            bool    `json:"ok"`
	Status        string  `json:"status,omitempty"`
	UptimeSeconds float64 `json:"uptimeSeconds"`
	ActiveGames   int     `json:"activeGames"`
	ActiveRooms   int     `json:"activeRooms"`
	ActiveArenas  int     `json:"activeArenas"`
	RequestsTotal uint64  `json:"requestsTotal"`
	Requests2xx   uint64  `json:"requests2xx"`
	Requests4xx   uint64  `json:"requests4xx"`
	Requests5xx   uint64  `json:"requests5xx"`
	RateLimited   uint64  `json:"rateLimited"`
}

// Metrics keeps lock-free request counters for the process.
type Metrics struct {
	started     time.Time
	total       uint64
	success     uint64
	clientErr   uint64
	serverErr   uint64
	rateLimited uint64
}

func NewMetrics() *Metrics { return &Metrics{started: time.Now()} }

type countedResponse struct {
	http.ResponseWriter
	status int
}

func (c *countedResponse) WriteHeader(status int) {
	if c.status == 0 {
		c.status = status
	}
	c.ResponseWriter.WriteHeader(status)
}

func (c *countedResponse) Write(p []byte) (int, error) {
	if c.status == 0 {
		c.status = http.StatusOK
	}
	return c.ResponseWriter.Write(p)
}

// Middleware records one observation per request without changing responses.
func (m *Metrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddUint64(&m.total, 1)
		rec := &countedResponse{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		status := rec.status
		if status == 0 {
			status = http.StatusOK
		}
		switch {
		case status == http.StatusTooManyRequests:
			atomic.AddUint64(&m.rateLimited, 1)
		case status >= 500:
			atomic.AddUint64(&m.serverErr, 1)
		case status >= 400:
			atomic.AddUint64(&m.clientErr, 1)
		default:
			atomic.AddUint64(&m.success, 1)
		}
	})
}

func (m *Metrics) Snapshot() MetricsSnapshot {
	return MetricsSnapshot{
		UptimeSeconds: time.Since(m.started).Seconds(),
		RequestsTotal: atomic.LoadUint64(&m.total),
		Requests2xx:   atomic.LoadUint64(&m.success),
		Requests4xx:   atomic.LoadUint64(&m.clientErr),
		Requests5xx:   atomic.LoadUint64(&m.serverErr),
		RateLimited:   atomic.LoadUint64(&m.rateLimited),
	}
}

var sensitiveKey = regexp.MustCompile(`(?i)(password|passwd|secret|token|apikey|api_key|api-key|authorization|cookie|credential)`)

const redacted = "[REDACTED]"

func redactValue(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			if sensitiveKey.MatchString(key) {
				out[key] = redacted
				continue
			}
			out[key] = redactValue(item)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = redactValue(item)
		}
		return out
	case string:
		if strings.HasPrefix(strings.ToLower(v), "bearer ") {
			return redacted
		}
		return v
	default:
		return v
	}
}

// StructuredLogLine renders a redacted JSON log line. Every field name that
// suggests a credential is replaced, including nested fields.
func StructuredLogLine(level string, fields map[string]any) string {
	out := map[string]any{
		"time":  time.Now().UTC().Format(time.RFC3339Nano),
		"level": level,
	}
	for key, value := range fields {
		if sensitiveKey.MatchString(key) {
			out[key] = redacted
			continue
		}
		out[key] = redactValue(value)
	}
	data, err := json.Marshal(out)
	if err != nil {
		return `{"level":"error","error":"log marshal failed"}`
	}
	return string(data)
}

// LogEvent emits a structured, redacted event to the standard logger.
func LogEvent(level, event string, fields map[string]any) {
	if fields == nil {
		fields = map[string]any{}
	}
	fields["event"] = event
	log.Print(StructuredLogLine(level, fields))
}

func HealthzHandler(mgr *Manager) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		snap := mgr.Metrics().Snapshot()
		writeJSON(w, http.StatusOK, MetricsSnapshot{
			OK: true, Status: "ok", UptimeSeconds: snap.UptimeSeconds,
			ActiveGames: mgr.GameCount(), ActiveRooms: mgr.RoomCount(), ActiveArenas: mgr.ArenaCount(),
		})
	})
}

func handleMetrics(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	if requestCanceled(w, r) {
		return
	}
	snap := mgr.Metrics().Snapshot()
	snap.OK = true
	snap.Status = "ok"
	snap.ActiveGames = mgr.GameCount()
	snap.ActiveRooms = mgr.RoomCount()
	snap.ActiveArenas = mgr.ArenaCount()
	writeJSON(w, http.StatusOK, snap)
}
