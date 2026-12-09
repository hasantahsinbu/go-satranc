package server

import (
	"context"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	apiRateWindow      = time.Minute
	apiNormalIPLimit   = 600
	apiStrictIPLimit   = 30
	apiNormalCredLimit = 120
	apiStrictCredLimit = 30
	maxRateBuckets     = 4096
	maxRateKeyLen      = 128
)

type rateWindow struct {
	start    time.Time
	lastSeen time.Time
	count    int
}

type apiRateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*rateWindow
	// order/next form a fixed-size FIFO ring for O(1) eviction. The hot
	// request path never scans the map.
	order       [maxRateBuckets]string
	next        int
	janitorDone chan struct{}
}

func newAPIRateLimiter(ctxs ...context.Context) *apiRateLimiter {
	l := &apiRateLimiter{buckets: make(map[string]*rateWindow)}
	// A janitor is only started for server-owned contexts; tests that build
	// handlers without one stay leak-free.
	if len(ctxs) > 0 && ctxs[0] != nil {
		l.startJanitor(ctxs[0])
	}
	return l
}

// startJanitor runs one bounded goroutine that evicts expired buckets. It
// exits when the server context is cancelled.
func (l *apiRateLimiter) startJanitor(ctx context.Context) {
	l.janitorDone = make(chan struct{})
	go func() {
		defer close(l.janitorDone)
		ticker := time.NewTicker(apiRateWindow)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				l.sweepExpired(time.Now())
			case <-ctx.Done():
				return
			}
		}
	}()
}

func (l *apiRateLimiter) sweepExpired(now time.Time) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	removed := 0
	for key, bucket := range l.buckets {
		if now.Sub(bucket.start) >= apiRateWindow {
			delete(l.buckets, key)
			removed++
		}
	}
	return removed
}

// trustedProxy reports whether forwarding headers from this peer may be used.
// TRUST_PROXY=false disables them entirely; TRUST_PROXY_CIDRS optionally
// restricts trust to a comma-separated list of proxy CIDRs.
func trustedProxy(remote string) bool {
	explicit := strings.TrimSpace(os.Getenv("TRUST_PROXY"))
	cidrs := strings.TrimSpace(os.Getenv("TRUST_PROXY_CIDRS"))
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	peer := net.ParseIP(strings.TrimSpace(host))
	switch strings.ToLower(explicit) {
	case "0", "false", "no", "off":
		return false
	case "1", "true", "yes", "on":
		if cidrs == "" || peer == nil {
			return true
		}
	}
	// Default: trust only peers that look like an internal reverse proxy.
	// A directly connected public client must not mint its own bucket by
	// spoofing X-Forwarded-For.
	if cidrs == "" {
		return peer != nil && (peer.IsPrivate() || peer.IsLoopback())
	}
	if peer == nil {
		return false
	}
	for _, entry := range strings.Split(cidrs, ",") {
		_, network, err := net.ParseCIDR(strings.TrimSpace(entry))
		if err == nil && network.Contains(peer) {
			return true
		}
	}
	return false
}

func headerIP(value string, publicOnly bool) string {
	for _, part := range strings.Split(value, ",") {
		ip := net.ParseIP(strings.TrimSpace(part))
		if ip == nil {
			continue
		}
		if publicOnly && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() ||
			ip.IsLinkLocalMulticast() || ip.IsUnspecified()) {
			// Proxy hops in XFF are private; skip to the leftmost public IP.
			continue
		}
		return ip.String()
	}
	return ""
}

// extractClientIP resolves a client IP safely across reverse proxies.
// Malformed or spoofed header values are parsed with net.ParseIP and simply
// ignored; they cannot panic or bypass the active bucket.
func extractClientIP(r *http.Request) string {
	remote := r.RemoteAddr
	if trustedProxy(remote) {
		if ip := headerIP(strings.TrimSpace(r.Header.Get("CF-Connecting-IP")), false); ip != "" {
			return ip
		}
		if ip := headerIP(strings.TrimSpace(r.Header.Get("X-Forwarded-For")), true); ip != "" {
			return ip
		}
		if ip := headerIP(strings.TrimSpace(r.Header.Get("X-Real-IP")), false); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		return remote
	}
	return host
}

// apiClientIP is retained for callers and tests using the older name.
func apiClientIP(r *http.Request) string { return extractClientIP(r) }

func apiCredential(r *http.Request) string {
	if v := strings.TrimSpace(r.Header.Get("X-Client-Id")); v != "" {
		return "client:" + v
	}
	for _, key := range []string{"clientId", "playerId", "hostId", "roomId"} {
		if v := strings.TrimSpace(r.URL.Query().Get(key)); v != "" {
			return key + ":" + v
		}
	}
	return ""
}

func apiRateStrict(path string) bool {
	switch {
	case strings.HasPrefix(path, "/api/backup/"),
		strings.HasPrefix(path, "/api/variant/"),
		strings.HasPrefix(path, "/api/variant-game/"),
		strings.HasPrefix(path, "/api/scanner/"),
		strings.HasPrefix(path, "/api/tablebase/"),
		strings.HasPrefix(path, "/api/leagues/"),
		strings.HasPrefix(path, "/api/quests/"),
		strings.HasPrefix(path, "/api/puzzle-studio/"),
		strings.HasPrefix(path, "/api/cluster/"),
		strings.HasPrefix(path, "/api/coach/"),
		strings.HasPrefix(path, "/api/analyze"),
		strings.HasPrefix(path, "/api/auth/"),
		path == "/api/eval",
		path == "/api/new",
		path == "/api/newgame",
		path == "/api/arena/create",
		strings.HasPrefix(path, "/api/tournaments"),
		path == "/api/ably-token":
		return true
	default:
		return false
	}
}

func (l *apiRateLimiter) allow(ip, credential string, strict bool) bool {
	ipLimit, credLimit := apiNormalIPLimit, apiNormalCredLimit
	tier := "normal"
	if strict {
		ipLimit, credLimit = apiStrictIPLimit, apiStrictCredLimit
		tier = "strict"
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	ok := l.allowKey("ip:"+tier+":"+ip, ipLimit, now)
	if credential != "" && !l.allowKey("cred:"+tier+":"+credential, credLimit, now) {
		ok = false
	}
	return ok
}

// allowKey touches only the active bucket: O(1) on the request path.
func (l *apiRateLimiter) allowKey(key string, limit int, now time.Time) bool {
	if len(key) > maxRateKeyLen {
		key = key[:maxRateKeyLen]
	}
	b := l.buckets[key]
	if b != nil && now.Sub(b.start) >= apiRateWindow {
		b.start, b.count = now, 0
	}
	if b == nil {
		b = &rateWindow{start: now}
		if len(l.buckets) >= maxRateBuckets {
			if evicted := l.order[l.next]; evicted != "" {
				delete(l.buckets, evicted)
			}
		}
		l.order[l.next] = key
		l.next = (l.next + 1) % maxRateBuckets
		l.buckets[key] = b
	}
	b.lastSeen = now
	if b.count >= limit {
		return false
	}
	b.count++
	return true
}
