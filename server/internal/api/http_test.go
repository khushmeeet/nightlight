package api

import (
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
