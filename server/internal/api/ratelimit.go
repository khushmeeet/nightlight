package api

import (
	"net"
	"net/http"
	"strconv"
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

// full reports whether key has used up its limit, without recording an
// event.
func (l *limiter) full(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	c := l.counts[key]
	return now.Sub(c.start) < l.window && c.n >= l.limit
}

// passwordAttempt records an attempt at a member's own password, such as
// to change it, and reports whether it's within the limits: per address,
// and per account together with every sign-in attempt at it.
func (s *Server) passwordAttempt(r *http.Request, userID int64) bool {
	now := s.now()
	return s.limits.login.ip.allow(s.clientIP(r), now) && s.limits.passwords.allow(accountKey(userID), now)
}

func accountKey(id int64) string { return strconv.FormatInt(id, 10) }

// ipAccountLimit limits an endpoint both per client address and per
// account, named by handle or email, so neither one address nor one
// target account can be hammered.
type ipAccountLimit struct {
	ip, account *limiter
}

func (l ipAccountLimit) allow(ip, account string, now time.Time) bool {
	return l.ip.allow(ip, now) && (account == "" || l.account.allow(account, now))
}

type limits struct {
	signup *limiter
	// login is per address and per handle or email typed; forgot is per
	// address and per email, which is where the mail goes.
	login  ipAccountLimit
	forgot ipAccountLimit
	// Per member: guesses at their password, however they're made.
	passwords *limiter
	reset     *limiter
	tables    *limiter
	// Per member: friend requests and table invites reach other people.
	friendRequests *limiter
	invites        *limiter
	// Per address: looking up tables that don't exist.
	tableMisses *limiter
}

func newLimits() limits {
	return limits{
		signup: newLimiter(10, time.Hour),
		login: ipAccountLimit{
			ip:      newLimiter(50, 15*time.Minute),
			account: newLimiter(10, 15*time.Minute),
		},
		forgot: ipAccountLimit{
			ip:      newLimiter(20, time.Hour),
			account: newLimiter(3, time.Hour),
		},
		passwords:      newLimiter(10, 15*time.Minute),
		reset:          newLimiter(20, time.Hour),
		tables:         newLimiter(60, time.Hour),
		friendRequests: newLimiter(50, time.Hour),
		invites:        newLimiter(200, time.Hour),
		tableMisses:    newLimiter(30, 10*time.Minute),
	}
}

// clientIP returns the address the request came from. Behind a trusted
// reverse proxy it is the last entry of the last X-Forwarded-For header,
// which the proxy added, whether it appended to a header the client sent
// or added its own; everything before it is client-supplied.
//
// With TrustCloudflare, a request whose address so found is one of
// Cloudflare's proxies is put down to the visitor Cloudflare names in
// CF-Connecting-IP. Requests from anywhere else keep their own address,
// so a visitor who skips Cloudflare can't pick an address by sending the
// header themselves.
func (s *Server) clientIP(r *http.Request) string {
	ip := s.peerIP(r)
	if s.cfg.TrustCloudflare && fromCloudflare(ip) {
		if visitor := cloudflareClient(r.Header); visitor != "" {
			return visitor
		}
	}
	return ip
}

// peerIP returns the address that connected to the server, or to the
// trusted reverse proxy in front of it.
func (s *Server) peerIP(r *http.Request) string {
	if s.cfg.TrustProxy {
		if xff := r.Header.Values("X-Forwarded-For"); len(xff) > 0 {
			last := xff[len(xff)-1]
			return strings.TrimSpace(last[strings.LastIndexByte(last, ',')+1:])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
