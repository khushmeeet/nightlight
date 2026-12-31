package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/khushmeeet/nightlight/server/internal/config"
)

func TestClientIP(t *testing.T) {
	direct := &Server{}
	proxied := &Server{cfg: config.Config{TrustProxy: true}}
	for _, c := range []struct {
		s          *Server
		remote, ff string
		want       string
	}{
		{direct, "10.0.0.1:5000", "", "10.0.0.1"},
		{direct, "10.0.0.1:5000", "1.1.1.1", "10.0.0.1"}, // not trusted
		{direct, "pipe", "", "pipe"},                     // no port
		{proxied, "10.0.0.1:5000", "", "10.0.0.1"},
		{proxied, "10.0.0.1:5000", "1.1.1.1", "1.1.1.1"},
		{proxied, "10.0.0.1:5000", "1.1.1.1, 2.2.2.2", "2.2.2.2"}, // the proxy's own entry
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		if c.ff != "" {
			r.Header.Set("X-Forwarded-For", c.ff)
		}
		if got := c.s.clientIP(r); got != c.want {
			t.Errorf("trust %v, %s, %q: got %s, want %s", c.s.cfg.TrustProxy, c.remote, c.ff, got, c.want)
		}
	}

	// A proxy may add its own header instead of appending to the one the
	// client sent; its header comes last.
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.1:5000"
	r.Header.Add("X-Forwarded-For", "6.6.6.6")
	r.Header.Add("X-Forwarded-For", "1.1.1.1, 2.2.2.2")
	if got := proxied.clientIP(r); got != "2.2.2.2" {
		t.Errorf("two headers: got %s, want 2.2.2.2", got)
	}
}

func TestClientIPBehindCloudflare(t *testing.T) {
	cf := &Server{cfg: config.Config{TrustProxy: true, TrustCloudflare: true}}
	off := &Server{cfg: config.Config{TrustProxy: true}}
	for _, c := range []struct {
		s        *Server
		ff, cfip string
		want     string
	}{
		// Through Cloudflare: Fly appends Cloudflare's address.
		{cf, "203.0.113.7, 162.158.1.2", "203.0.113.7", "203.0.113.7"},
		{cf, "2001:db8::7, 2a06:98c2::1", "2001:db8::7", "2001:db8::7"},
		{cf, "162.158.1.2", "::ffff:203.0.113.7", "203.0.113.7"},
		// Cloudflare without the header, or with junk in it.
		{cf, "162.158.1.2", "", "162.158.1.2"},
		{cf, "162.158.1.2", "not an address", "162.158.1.2"},
		// Straight to Fly, skipping Cloudflare: the header is the
		// visitor's own and isn't believed.
		{cf, "198.51.100.9", "203.0.113.7", "198.51.100.9"},
		{cf, "162.158.1.2, 198.51.100.9", "203.0.113.7", "198.51.100.9"},
		// Switched off, the header is never read.
		{off, "203.0.113.7, 162.158.1.2", "203.0.113.7", "162.158.1.2"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = "10.0.0.1:5000"
		r.Header.Set("X-Forwarded-For", c.ff)
		if c.cfip != "" {
			r.Header.Set("CF-Connecting-IP", c.cfip)
		}
		if got := c.s.clientIP(r); got != c.want {
			t.Errorf("cloudflare %v, %q, %q: got %s, want %s", c.s.cfg.TrustCloudflare, c.ff, c.cfip, got, c.want)
		}
	}

	// Without a trusted proxy in front, only the connection counts.
	direct := &Server{cfg: config.Config{TrustCloudflare: true}}
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "[2606:4700::1]:443"
	r.Header.Set("CF-Connecting-IP", "203.0.113.7")
	if got := direct.clientIP(r); got != "203.0.113.7" {
		t.Errorf("direct from Cloudflare: got %s, want 203.0.113.7", got)
	}
	r.RemoteAddr = "198.51.100.9:443"
	if got := direct.clientIP(r); got != "198.51.100.9" {
		t.Errorf("direct, not Cloudflare: got %s, want 198.51.100.9", got)
	}
}

func TestAPIResponsesAreNotStored(t *testing.T) {
	s := New(config.Config{}, Deps{Log: slog.New(slog.DiscardHandler)})
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/api/nowhere.png", nil))
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control %q, want no-store", got)
	}
}

func TestWebSocketOrigins(t *testing.T) {
	s := New(config.Config{TrustedOrigins: []string{"http://localhost:5173", "not a url", "https://app.example.com"}}, Deps{})
	if want := []string{"localhost:5173", "app.example.com"}; !slices.Equal(s.wsOrigins, want) {
		t.Fatalf("origins %v, want %v", s.wsOrigins, want)
	}
}

func TestRecoverPanics(t *testing.T) {
	s := &Server{log: slog.New(slog.DiscardHandler)}
	rec := httptest.NewRecorder()
	s.recoverPanics(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") })).
		ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), `"internal"`) {
		t.Fatalf("a panic is a 500: %d %s", rec.Code, rec.Body)
	}

	// ErrAbortHandler is how a handler drops a connection on purpose; it
	// is passed on for net/http to handle.
	defer func() {
		if v := recover(); v != http.ErrAbortHandler {
			t.Fatalf("recovered %v", v)
		}
	}()
	s.recoverPanics(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })).
		ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	t.Fatal("ErrAbortHandler should not be swallowed")
}

func TestStatusRecorder(t *testing.T) {
	rec := &statusRecorder{ResponseWriter: httptest.NewRecorder()}
	rec.Write([]byte("hi"))
	rec.WriteHeader(http.StatusTeapot)
	if rec.status != http.StatusOK {
		t.Errorf("writing a body sends 200, got %d", rec.status)
	}
	rec = &statusRecorder{ResponseWriter: httptest.NewRecorder()}
	rec.WriteHeader(http.StatusNotFound)
	rec.WriteHeader(http.StatusTeapot)
	rec.Write([]byte("hi"))
	if rec.status != http.StatusNotFound {
		t.Errorf("the first status is the one sent, got %d", rec.status)
	}
}

func TestDeviceNameParts(t *testing.T) {
	for ua, want := range map[string]string{
		"Mozilla/5.0 Firefox/133.0":                       "Firefox",
		"Mozilla/5.0 (Windows NT 10.0)":                   "Windows",
		strings.Repeat("a", 40) + "/1.0":                  strings.Repeat("a", 40),
		strings.Repeat("a", 41) + "/1.0":                  "Unknown device",
		"Mozilla/5.0 (Linux; Android 14) Chrome/131.0":    "Chrome on Android",
		"Mozilla/5.0 (X11; CrOS x86_64) Chrome/131.0":     "Chrome on ChromeOS",
		"Mozilla/5.0 (iPad; CPU OS 18_1) Safari/605.1.15": "Safari on iPad",
		"Mozilla/5.0 (Windows NT 10.0) OPR/114.0":         "Opera on Windows",
	} {
		if got := deviceName(ua); got != want {
			t.Errorf("deviceName(%q) = %q, want %q", ua, got, want)
		}
	}
}

func TestValidationLimits(t *testing.T) {
	email := func(n int) string { return strings.Repeat("a", n-len("@example.com")) + "@example.com" }
	for _, c := range []struct {
		name string
		err  error
		ok   bool
	}{
		{"name of 40", validateName(strings.Repeat("é", 40)), true},
		{"name of 41", validateName(strings.Repeat("é", 41)), false},
		{"password of 256", validatePassword("password", strings.Repeat("p", 256)), true},
		{"password of 257", validatePassword("password", strings.Repeat("p", 257)), false},
		{"password of 8 runes", validatePassword("password", strings.Repeat("é", 8)), true},
		{"email of 254", validateEmail(email(254)), true},
		{"email of 255", validateEmail(email(255)), false},
		{"group name of 40", validateGroupName(strings.Repeat("g", 40)), true},
		{"group name of 41", validateGroupName(strings.Repeat("g", 41)), false},
		{"empty group name", validateGroupName(""), false},
	} {
		if (c.err == nil) != c.ok {
			t.Errorf("%s: %v", c.name, c.err)
		}
	}
}

// Someone who closes the app while a request is being answered has done
// nothing wrong, and nor has the server.
func TestLeavingIsNoError(t *testing.T) {
	var log strings.Builder
	s := &Server{log: slog.New(slog.NewTextHandler(&log, nil))}
	ctx, leave := context.WithCancel(t.Context())
	r := httptest.NewRequestWithContext(ctx, "GET", "/api/me", nil)
	broken := fmt.Errorf("load: %w", context.Canceled)
	s.writeError(httptest.NewRecorder(), r, broken)
	if !strings.Contains(log.String(), "level=ERROR") {
		t.Errorf("a failure while they wait was logged as %q", log.String())
	}
	log.Reset()
	leave()
	s.writeError(httptest.NewRecorder(), r, broken)
	if log.Len() > 0 {
		t.Errorf("someone leaving was logged: %s", log.String())
	}
}

// Postgres holds no text with a zero byte or bytes that aren't UTF-8, so
// nothing is called that. Asking for it is a mistake of whoever asks, not
// of the server.
func TestTextTheDatabaseCannotHold(t *testing.T) {
	h := newHarness(t)
	ada, _ := h.signup("ada")
	for _, r := range []struct {
		method, path string
		body         any
	}{
		{"GET", "/api/tables/%00", nil},
		{"GET", "/api/tables/%ff%fe", nil},
		{"POST", "/api/tables/a%00b/join", map[string]string{"name": "Mia"}},
		{"GET", "/api/add/%00", nil},
		{"GET", "/api/users/%00", nil},
		{"GET", "/api/users/search?q=%00", nil},
		{"POST", "/api/friend-requests", map[string]string{"handle": "\x00"}},
		{"POST", "/api/auth/login", map[string]string{"login": "a\x00b", "password": "password"}},
		{"POST", "/api/auth/login", map[string]string{"login": "a\x00@example.com", "password": "password"}},
		{"POST", "/api/auth/forgot-password", map[string]string{"email": "a\x00@example.com"}},
	} {
		if res := ada.do(r.method, r.path, r.body); res.status >= 500 {
			t.Errorf("%s %s %v: status %d", r.method, r.path, r.body, res.status)
		}
	}
}
