package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

// AuditEvent is one hash-chained security event. Fields are redacted before
// hashing, so neither the chain nor the log line can carry a credential.
type AuditEvent struct {
	Seq    uint64         `json:"seq"`
	Time   string         `json:"time"`
	Actor  string         `json:"actor"`
	Event  string         `json:"event"`
	Prev   string         `json:"prev"`
	Hash   string         `json:"hash"`
	Fields map[string]any `json:"fields,omitempty"`
}

// AuditLog is an append-only, in-memory tamper-evident log. Snapshots are
// durable elsewhere; each append is also emitted through the redacted
// structured logger.
type AuditLog struct {
	mu       sync.Mutex
	events   []AuditEvent
	lastHash string
	seq      uint64
}

func NewAuditLog() *AuditLog { return &AuditLog{events: []AuditEvent{}} }

// securityAuditLog is the process-wide tamper-evident record for security
// decisions. V21-75 ships the chain; wiring it to real callers closes the
// partial gap where Append had no production caller.
var securityAuditLog = NewAuditLog()

// Audit appends a redacted, hash-chained security event.
func Audit(actor, event string, fields map[string]any) {
	securityAuditLog.Append(actor, event, fields)
}

// VerifyAuditChain reports whether every recorded event is still intact.
func VerifyAuditChain() error { return securityAuditLog.Verify() }

func auditHash(prev string, event AuditEvent) string {
	fields, _ := json.Marshal(event.Fields)
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%d\x00%s\x00%s\x00%s\x00%s\x00%s",
		prev, event.Seq, event.Time, event.Actor, event.Event, event.Prev, fields)
	return hex.EncodeToString(h.Sum(nil))
}

// Append records an audited action with redacted fields and links it to the
// previous event hash. The genesis previous hash is 64 zero characters.
func (l *AuditLog) Append(actor, event string, fields map[string]any) AuditEvent {
	l.mu.Lock()
	defer l.mu.Unlock()
	prev := l.lastHash
	if prev == "" {
		prev = "0000000000000000000000000000000000000000000000000000000000000000"
	}
	clean := map[string]any{}
	for key, value := range fields {
		if sensitiveKey.MatchString(key) {
			clean[key] = redacted
			continue
		}
		clean[key] = redactValue(value)
	}
	e := AuditEvent{
		Seq: l.seq + 1, Time: time.Now().UTC().Format(time.RFC3339Nano),
		Actor: actor, Event: event, Prev: prev, Fields: clean,
	}
	e.Hash = auditHash(prev, e)
	l.events = append(l.events, e)
	l.lastHash = e.Hash
	l.seq++
	LogEvent("audit", event, map[string]any{"seq": e.Seq, "actor": actor, "hash": e.Hash})
	return e
}

// Verify recomputes every hash and confirms the chain is unbroken.
func (l *AuditLog) Verify() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	prev := "0000000000000000000000000000000000000000000000000000000000000000"
	for i, e := range l.events {
		if e.Seq != uint64(i+1) {
			return fmt.Errorf("audit event %d has seq %d", i, e.Seq)
		}
		if e.Prev != prev {
			return fmt.Errorf("audit event %d breaks the chain", e.Seq)
		}
		if got := auditHash(prev, e); got != e.Hash {
			return fmt.Errorf("audit event %d hash mismatch", e.Seq)
		}
		prev = e.Hash
	}
	return nil
}

func (l *AuditLog) Snapshot() []AuditEvent {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]AuditEvent(nil), l.events...)
}

func (l *AuditLog) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.events)
}
