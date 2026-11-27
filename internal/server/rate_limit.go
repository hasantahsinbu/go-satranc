package server

import (
	"net"
	"net/http"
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
)

type rateWindow struct {
	start time.Time
	count int
}

type apiRateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*rateWindow
}

func newAPIRateLimiter() *apiRateLimiter {
	return &apiRateLimiter{buckets: make(map[string]*rateWindow)}
}

func apiClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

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
	case strings.HasPrefix(path, "/api/analyze"),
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

func (l *apiRateLimiter) allowKey(key string, limit int, now time.Time) bool {
	b := l.buckets[key]
	if b == nil || now.Sub(b.start) >= apiRateWindow {
		b = &rateWindow{start: now}
		l.buckets[key] = b
	}
	if b.count >= limit {
		return false
	}
	b.count++
	return true
}
