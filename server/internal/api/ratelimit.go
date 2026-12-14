package api

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// limiter allows up to limit events per key in each fixed window. It is
// in memory, which suits a single server.
type limiter struct {
	limit  int
	window time.Duration

	mu     sync.Mutex
	counts map[string]windowCount
	swept  time.Time
}

type windowCount struct {
	start time.Time
	n     int
}

func newLimiter(limit int, window time.Duration) *limiter {
	return &limiter{limit: limit, window: window, counts: make(map[string]windowCount)}
}

// allow records an event for key and reports whether it is within the limit.
func (l *limiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.swept) > l.window {
		for k, c := range l.counts {
			if now.Sub(c.start) >= l.window {
				delete(l.counts, k)
			}
		}
		l.swept = now
	}

	c := l.counts[key]
	if now.Sub(c.start) >= l.window {
		c = windowCount{start: now}
	}
	if c.n >= l.limit {
		return false
	}
	c.n++
	l.counts[key] = c
	return true
}

// ipEmailLimit limits an endpoint both per client address and per email,
// so neither one address nor one target account can be hammered.
type ipEmailLimit struct {
	ip, email *limiter
}

func (l ipEmailLimit) allow(ip, email string, now time.Time) bool {
	return l.ip.allow(ip, now) && (email == "" || l.email.allow(email, now))
}

type limits struct {
	signup *limiter
	login  ipEmailLimit
	forgot ipEmailLimit
	reset  *limiter
	tables *limiter
	// Per member: friend requests and table invites reach other people.
	friendRequests *limiter
	invites        *limiter
}

func newLimits() limits {
	return limits{
		signup: newLimiter(10, time.Hour),
		login: ipEmailLimit{
			ip:    newLimiter(50, 15*time.Minute),
			email: newLimiter(10, 15*time.Minute),
		},
		forgot: ipEmailLimit{
			ip:    newLimiter(20, time.Hour),
			email: newLimiter(3, time.Hour),
		},
		reset:          newLimiter(20, time.Hour),
		tables:         newLimiter(60, time.Hour),
		friendRequests: newLimiter(50, time.Hour),
		invites:        newLimiter(200, time.Hour),
	}
}

// clientIP returns the address the request came from. Behind a trusted
// reverse proxy it is the last entry of X-Forwarded-For, which the proxy
// appended; earlier entries are client-supplied and not trusted.
func (s *Server) clientIP(r *http.Request) string {
	if s.cfg.TrustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			return strings.TrimSpace(xff[strings.LastIndexByte(xff, ',')+1:])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
