// Package realtime provides a small, dependency-free transport abstraction for
// pushing multiplayer events to browsers. Two implementations are available:
// the built-in in-process hub (used by SSE / long-polling) and an Ably-backed
// transport that mirrors events to Ably's REST API using only net/http.
package realtime

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Event is one realtime message delivered to every client in a room.
type Event struct {
	Type string          `json:"type"`
	Room string          `json:"room"`
	Seq  uint64          `json:"seq"`
	At   int64           `json:"at"`
	Data json.RawMessage `json:"data"`
}

// NewEvent builds an event from an arbitrary JSON-serialisable payload.
func NewEvent(typ, room string, data any) Event {
	raw, _ := json.Marshal(data)
	return Event{Type: typ, Room: room, At: time.Now().UnixMilli(), Data: raw}
}

// Transport is the modular realtime interface shared by the HTTP layer and
// the multiplayer room manager. Subscribe returns a channel of room events and
// a cancel function that detaches the subscriber.
type Transport interface {
	Mode() string
	Publish(room string, ev Event)
	Subscribe(room string) (<-chan Event, func())
	// SubscribeWithReplay atomically snapshots the replay buffer and
	// registers the subscription under the same lock acquisition, so an
	// event is delivered exactly once across the replay slice and the
	// live channel (MINIPRO-5). A plain Subscribe-then-Replay sequence
	// could deliver an event published in between twice.
	SubscribeWithReplay(room string, after uint64) (<-chan Event, []Event, func())
	Replay(room string, after uint64) []Event
	CloseRoom(room string)
}

const (
	replayBufferLimit = 256
	ModeInternal      = "internal"
	ModeAbly          = "ably"
)

// ModeFromEnv resolves TRANSPORT_MODE. The safe default is the in-process
// transport; only an explicit "ably" selects external mirroring (fail closed).
func ModeFromEnv(value string) string {
	if strings.EqualFold(value, ModeAbly) {
		return ModeAbly
	}
	return ModeInternal
}

// ---------------------------------------------------------------------------
// Built-in transport: an in-process publish/subscribe hub. It also acts as the
// reliable fallback stream for the Ably transport.
// ---------------------------------------------------------------------------

type hub struct {
	mu     sync.RWMutex
	seq    map[string]uint64
	subs   map[string]map[chan Event]struct{}
	buffer map[string]*replayRing
	closed map[string]time.Time
}

// NewHub creates the built-in in-process realtime transport.
func NewHub() *hub {
	return &hub{
		seq:    make(map[string]uint64),
		subs:   make(map[string]map[chan Event]struct{}),
		buffer: make(map[string]*replayRing),
		closed: make(map[string]time.Time),
	}
}

// replayRing is a fixed-capacity ring of the most recent room events
// (MINIPRO-9). The previous []Event buffer resliced from the front once it
// passed replayBufferLimit, so every subsequent publish reallocated and
// copied 256 events; the ring overwrites the oldest slot in O(1) with no
// allocation after warm-up.
type replayRing struct {
	buf   []Event // len == replayBufferLimit once created
	head  int     // index of the oldest retained event
	count int     // number of valid entries (<= len(buf))
}

func (r *replayRing) push(ev Event) {
	if r.count < len(r.buf) {
		r.buf[(r.head+r.count)%len(r.buf)] = ev
		r.count++
		return
	}
	r.buf[r.head] = ev
	r.head = (r.head + 1) % len(r.buf)
}

// collect returns retained events with Seq > after, oldest first.
func (r *replayRing) collect(after uint64) []Event {
	if r == nil || r.count == 0 {
		return nil
	}
	var out []Event
	for i := 0; i < r.count; i++ {
		ev := r.buf[(r.head+i)%len(r.buf)]
		if ev.Seq > after {
			out = append(out, ev)
		}
	}
	return out
}

const roomClosedTombstoneTTL = time.Hour

// roomClosedLocked reports whether a room is closed and lazily expires old
// tombstones. No ticker or background goroutine is required.
func (h *hub) roomClosedLocked(room string, now time.Time) bool {
	closedAt, exists := h.closed[room]
	if !exists {
		return false
	}
	if now.Sub(closedAt) >= roomClosedTombstoneTTL {
		delete(h.closed, room)
		return false
	}
	return true
}

func (h *hub) Mode() string { return ModeInternal }

func (h *hub) Publish(room string, ev Event) {
	h.publishSequenced(room, ev)
}

// publishSequenced assigns the room sequence before fanout and returns the
// sequenced event so transports mirroring it keep the same id.
func (h *hub) publishSequenced(room string, ev Event) Event {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.roomClosedLocked(room, time.Now()) {
		ev.Seq = 0
		return ev
	}
	h.seq[room]++
	ev.Seq = h.seq[room]
	buf := h.buffer[room]
	if buf == nil {
		buf = &replayRing{buf: make([]Event, replayBufferLimit)}
		h.buffer[room] = buf
	}
	buf.push(ev)
	var stalled []chan Event
	for ch := range h.subs[room] {
		select {
		case ch <- ev:
		default:
			// Bounded queue full: disconnect the stalled consumer
			// instead of silently dropping events while its stream
			// stays open (MINIPRO-5). The SSE handler observes the
			// closed channel and returns; EventSource reconnects
			// and resyncs via Replay + the hello snapshot. Other
			// subscribers and the publisher are never blocked.
			stalled = append(stalled, ch)
		}
	}
	for _, ch := range stalled {
		if _, ok := h.subs[room][ch]; ok {
			delete(h.subs[room], ch)
			close(ch)
		}
	}
	return ev
}

// Replay returns buffered events with sequence greater than after.
func (h *hub) Replay(room string, after uint64) []Event {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.buffer[room].collect(after)
}

func (h *hub) Subscribe(room string) (<-chan Event, func()) {
	ch := make(chan Event, 128)
	h.mu.Lock()
	if h.roomClosedLocked(room, time.Now()) {
		close(ch)
		h.mu.Unlock()
		return ch, func() {}
	}
	if h.subs[room] == nil {
		h.subs[room] = make(map[chan Event]struct{})
	}
	h.subs[room][ch] = struct{}{}
	h.mu.Unlock()
	var once sync.Once
	return ch, func() {
		once.Do(func() { h.unsubscribe(room, ch) })
	}
}

// unsubscribe detaches one subscriber and closes its channel exactly once:
// membership in the subs map (checked under mu) is the single-close guard,
// shared with the stalled-consumer close in publishSequenced.
func (h *hub) unsubscribe(room string, ch chan Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if subscribers, ok := h.subs[room]; ok {
		if _, found := subscribers[ch]; found {
			delete(subscribers, ch)
			close(ch)
		}
	}
}

// SubscribeWithReplay atomically registers a subscriber and snapshots the
// replay buffer (events with Seq > after) under one hub lock acquisition.
// Events published afterwards are delivered only on the live channel, so
// replay+live delivery has no duplicates and no gap at the seam.
func (h *hub) SubscribeWithReplay(room string, after uint64) (<-chan Event, []Event, func()) {
	ch := make(chan Event, 128)
	h.mu.Lock()
	if h.roomClosedLocked(room, time.Now()) {
		close(ch)
		h.mu.Unlock()
		return ch, nil, func() {}
	}
	if h.subs[room] == nil {
		h.subs[room] = make(map[chan Event]struct{})
	}
	h.subs[room][ch] = struct{}{}
	replay := h.buffer[room].collect(after)
	h.mu.Unlock()
	var once sync.Once
	return ch, replay, func() {
		once.Do(func() { h.unsubscribe(room, ch) })
	}
}

// CloseRoom detaches every subscriber of a room. SSE handlers treat a closed
// channel as a signal to return, so no goroutine is left behind.
func (h *hub) CloseRoom(room string) {
	h.mu.Lock()
	h.closed[room] = time.Now()
	subscribers := h.subs[room]
	delete(h.subs, room)
	delete(h.seq, room)
	delete(h.buffer, room)
	h.mu.Unlock()
	for ch := range subscribers {
		close(ch)
	}
}

// ---------------------------------------------------------------------------
// Ably transport: publishes the same events to an Ably channel over plain
// HTTPS using the Go standard library. Token authentication is generated here
// as well so the JS SDK can obtain credentials from /api/ably-token.
// ---------------------------------------------------------------------------

// ablyHTTPClient is shared by every Ably publish. Keeping one persistent,
// tuned transport lets Go reuse TLS connections instead of paying for a new
// handshake on every move.
var ablyHTTPClient = &http.Client{
	Timeout: 2 * time.Second,
	Transport: &http.Transport{
		MaxIdleConns:        32,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     90 * time.Second,
	},
}

type ablyTransport struct {
	*hub
	apiKey string
	client *http.Client
	restQ  chan Event
	once   sync.Once
	// mu serialises Publish's enqueue against Close so the mirror
	// goroutine is always joined before Close returns (MINIPRO-4).
	// Previously the goroutine ranged over restQ forever — one leaked
	// goroutine per Ably transport.
	mu      sync.Mutex
	stopped bool
	stop    chan struct{}
	wg      sync.WaitGroup
}

// NewAbly wraps the internal hub and additionally mirrors events to Ably when
// an API key is configured. An empty key is allowed: the transport still works
// as a local hub until a key is pasted into the UI.
func NewAbly(apiKey string) *ablyTransport {
	return &ablyTransport{
		hub:    NewHub(),
		apiKey: apiKey,
		client: ablyHTTPClient,
		restQ:  make(chan Event, 512),
		stop:   make(chan struct{}),
	}
}

func (t *ablyTransport) Mode() string { return ModeAbly }

func (t *ablyTransport) Replay(room string, after uint64) []Event {
	return t.hub.Replay(room, after)
}

func (t *ablyTransport) Publish(room string, ev Event) {
	ev = t.hub.publishSequenced(room, ev) // keep the assigned seq for the mirror
	if ev.Seq == 0 || t.apiKey == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.stopped {
		return // local hub already delivered; only the mirror is off
	}
	t.once.Do(func() {
		t.wg.Add(1)
		go func() {
			defer t.wg.Done()
			for {
				// Check stop first so Close cannot be delayed by a
				// full queue of slow REST publishes.
				select {
				case <-t.stop:
					return
				default:
				}
				select {
				case queued := <-t.restQ:
					t.publishREST(queued)
				case <-t.stop:
					return
				}
			}
		}()
	})
	ev.Room = room
	select {
	case t.restQ <- ev:
	default: // never block the game on an external mirror; SSE remains authoritative
	}
}

// Close stops the REST mirror goroutine and joins it. Idempotent.
// The embedded hub keeps working after Close (subscribers are not
// detached), because shutdown drains HTTP handlers separately.
func (t *ablyTransport) Close() {
	t.mu.Lock()
	if t.stopped {
		t.mu.Unlock()
		return
	}
	t.stopped = true
	close(t.stop)
	t.mu.Unlock()
	t.wg.Wait()
}

func (t *ablyTransport) publishREST(ev Event) {
	room := ev.Room
	endpoint := "https://rest.ably.io/channels/" + url.PathEscape("room:"+room) + "/publish"
	body, err := json.Marshal(map[string]any{
		"name": ev.Type,
		"seq":  ev.Seq,
		"data": json.RawMessage(ev.Data),
	})
	if err != nil {
		return
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(string(body)))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(t.apiKey)))
	resp, err := t.client.Do(req)
	if err != nil {
		return
	}
	// Draining before closing returns the connection to the idle pool.
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
}

// TokenRequest is the Ably token-request document consumed by the JS SDK when
// it is pointed at an authUrl.
type TokenRequest struct {
	KeyName    string `json:"keyName"`
	ClientID   string `json:"clientId"`
	Capability string `json:"capability"`
	Timestamp  int64  `json:"timestamp"`
	TTL        int64  `json:"ttl"`
	Nonce      string `json:"nonce"`
	MAC        string `json:"mac"`
}

// CreateTokenRequest signs an Ably token request with HMAC-SHA256 using the
// secret portion of an "appId.keyId:secret" API key.
func CreateTokenRequest(apiKey, clientID string) (TokenRequest, error) {
	return createTokenRequest(apiKey, clientID, `{"room:*":["subscribe","presence"]}`, 3600_000)
}

// CreateScopedTokenRequest grants a single room channel and role. Clients may
// maintain presence, but only the server can publish room messages. Spectators
// receive subscribe-only permissions and every token uses a short TTL.
func CreateScopedTokenRequest(apiKey, clientID, roomID, role string) (TokenRequest, error) {
	if roomID == "" || !validChannelID(roomID) {
		return TokenRequest{}, errors.New("invalid room channel")
	}
	permissions := `["subscribe","presence"]`
	if role == "spectator" {
		permissions = `["subscribe"]`
	}
	capability := fmt.Sprintf(`{"room:%s":%s}`, roomID, permissions)
	return createTokenRequest(apiKey, clientID, capability, 300_000)
}

func validChannelID(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

func createTokenRequest(apiKey, clientID, capability string, ttl int64) (TokenRequest, error) {
	if clientID == "" {
		clientID = "guest-" + randomHex(6)
	}
	parts := strings.SplitN(apiKey, ":", 2)
	if len(parts) != 2 || !strings.Contains(parts[0], ".") || parts[1] == "" {
		return TokenRequest{}, errors.New("API key must have the form appId.keyId:secret")
	}
	nonceBytes := make([]byte, 16)
	if _, err := rand.Read(nonceBytes); err != nil {
		return TokenRequest{}, err
	}
	tr := TokenRequest{
		KeyName:    parts[0],
		ClientID:   clientID,
		Capability: capability,
		Timestamp:  time.Now().UnixMilli(),
		TTL:        ttl,
		Nonce:      hex.EncodeToString(nonceBytes),
	}
	signText := fmt.Sprintf("%s\n%s\n%d\n%s\n%s\n%d\n",
		tr.KeyName, tr.Nonce, tr.Timestamp, tr.Capability, tr.ClientID, tr.TTL)
	mac := hmac.New(sha256.New, []byte(parts[1]))
	_, _ = mac.Write([]byte(signText))
	tr.MAC = base64.StdEncoding.EncodeToString(mac.Sum(nil))
	return tr, nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		// Never degrade credentials to predictable time values: fail closed
		// (MINIPRO-8). This covers seat secrets via Secret below.
		panic("realtime: crypto/rand failure in randomHex: " + err.Error())
	}
	return hex.EncodeToString(b)
}

// Secret generates a long, URL-safe token used to reclaim a multiplayer seat.
func Secret() string {
	b := make([]byte, 18)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		panic("realtime: crypto/rand failure in Secret: " + err.Error())
	}
	return hex.EncodeToString(b)
}

// RoomID generates a short, URL-safe room identifier.
func RoomID() string {
	const alphabet = "abcdefghjkmnpqrstuvwxyz23456789"
	b := make([]byte, 6)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		panic("realtime: crypto/rand failure in RoomID: " + err.Error())
	}
	out := make([]byte, len(b))
	for i, v := range b {
		out[i] = alphabet[int(v)%len(alphabet)]
	}
	return string(out)
}
