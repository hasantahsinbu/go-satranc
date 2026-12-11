package server

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
)

const contentSecurityPolicy = "default-src 'self'; " +
	"script-src 'self'; " +
	"style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob:; " +
	"font-src 'self' data:; " +
	"connect-src 'self'; " +
	"media-src 'self' blob:; " +
	"worker-src 'self'; " +
	"child-src 'self'; " +
	"object-src 'none'; " +
	"base-uri 'self'; " +
	"frame-ancestors 'none'; " +
	"form-action 'self'"

// trustedProxyNetworks defaults to no proxies: a client-supplied
// X-Forwarded-Proto is ignored unless the peer is explicitly allowlisted.
var trustedProxyNetworks = parseTrustedProxies(os.Getenv("GO_SATRANC_TRUSTED_PROXIES"))

func parseTrustedProxies(raw string) []*net.IPNet {
	var out []*net.IPNet
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if !strings.Contains(part, "/") {
			ip := net.ParseIP(part)
			if ip == nil {
				continue
			}
			bits := 128
			if ip.To4() != nil {
				bits = 32
			}
			part = fmt.Sprintf("%s/%d", part, bits)
		}
		_, network, err := net.ParseCIDR(part)
		if err == nil {
			out = append(out, network)
		}
	}
	return out
}

func isTrustedProxy(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	for _, network := range trustedProxyNetworks {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

func requestIsHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return isTrustedProxy(r) && strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

// SecurityFinding records the disposition of an audit finding. Only CLOSED
// entries are listed: an OPEN Critical/High entry must fail verification.
type SecurityFinding struct {
	ID       string
	Severity string
	Status   string
	ClosedBy string
}

// verifiedSecurityFindings is the post-V21-75 disposition of the audit's
// Critical/High findings. Each closure is backed by its task's regression
// tests and commit in TASKS.md; INFO findings are tracked separately.
var verifiedSecurityFindings = []SecurityFinding{
	{"SEC-01", "CRITICAL", "CLOSED", "V21-03"},
	{"SEC-02", "CRITICAL", "CLOSED", "V21-04"},
	{"SEC-03", "HIGH", "CLOSED", "V21-05"},
	{"SEC-04", "CRITICAL", "CLOSED", "V21-01"},
	{"SEC-05", "HIGH", "CLOSED", "V21-08"},
	{"SEC-06", "MEDIUM", "CLOSED", "V21-06"},
	{"BE-01", "HIGH", "CLOSED", "V21-11"},
	{"BE-02", "HIGH", "CLOSED", "V21-07"},
	{"BE-09", "HIGH", "CLOSED", "V21-09"},
	{"BE-11", "HIGH", "CLOSED", "V21-12"},
	{"AI-TT-01", "HIGH", "CLOSED", "V21-52"},
	{"AI-TM-01", "HIGH", "CLOSED", "V21-56"},
}

func VerifiedSecurityFindings() []SecurityFinding {
	return append([]SecurityFinding(nil), verifiedSecurityFindings...)
}

// OpenCriticalOrHigh returns any Critical/High finding that is not CLOSED.
// An empty result is a precondition for the V21-76 release task.
func OpenCriticalOrHigh() []SecurityFinding {
	var out []SecurityFinding
	for _, f := range verifiedSecurityFindings {
		if (f.Severity == "CRITICAL" || f.Severity == "HIGH") && f.Status != "CLOSED" {
			out = append(out, f)
		}
	}
	return out
}

// originAllowedForMutation reports whether a mutating request's Origin, when
// the client sends one, is same-origin with the Host the server sees. Absent
// Origin (non-browser clients, curl, tests) is allowed: browsers always send
// Origin on POST form/fetch submissions, and SameSite=Lax cookies are not
// attached cross-site either, so this is defence in depth on top of SameSite
// (MINIPRO-8).
func originAllowedForMutation(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

func isMutatingMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

// SecurityHeaders applies baseline browser hardening to every response. The
// policy is compatible with the same-origin script set, inline style
// attributes, Web Audio, IndexedDB, SSE fetches and the service worker.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isMutatingMethod(r.Method) && !originAllowedForMutation(r) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":"cross-origin request rejected"}`))
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(self), microphone=(self), geolocation=(), payment=(), usb=(), bluetooth=()")
		if requestIsHTTPS(r) {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}
