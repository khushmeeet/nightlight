package api

import (
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	start := time.Date(2026, 12, 12, 20, 0, 0, 0, time.UTC)
	l := newLimiter(2, time.Minute)
	if !l.allow("a", start) || !l.allow("a", start.Add(time.Second)) {
		t.Fatal("first two events should pass")
	}
	if l.allow("a", start.Add(2*time.Second)) {
		t.Fatal("third event in the window should fail")
	}
	if !l.allow("b", start.Add(2*time.Second)) {
		t.Fatal("other keys have their own budget")
	}
	if !l.allow("a", start.Add(time.Minute)) {
		t.Fatal("a new window should reset the count")
	}
	l.allow("c", start.Add(3*time.Minute))
	if _, ok := l.counts["b"]; ok {
		t.Fatal("expired windows should be swept")
	}
}

func TestDeviceName(t *testing.T) {
	for ua, want := range map[string]string{
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15":     "Safari on macOS",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0": "Edge on Windows",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/131.0 Mobile/15E148": "Chrome on iPhone",
		"Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0":                                                    "Firefox on Linux",
		"curl/8.7.1": "curl",
		"":           "Unknown device",
	} {
		if got := deviceName(ua); got != want {
			t.Errorf("deviceName(%q) = %q, want %q", ua, got, want)
		}
	}
}

func TestValidation(t *testing.T) {
	valid := func(err error) bool { return err == nil }
	cases := []struct {
		name string
		ok   bool
	}{
		{"email ok", valid(validateEmail(normalizeEmail("  Theo@Example.com ")))},
		{"email no domain dot", !valid(validateEmail("theo@localhost"))},
		{"email display name", !valid(validateEmail("theo <theo@example.com>"))},
		{"handle ok", valid(validateHandle(normalizeHandle("@Rosy_Wren")))},
		{"handle short", !valid(validateHandle("ab"))},
		{"handle dash", !valid(validateHandle("rosy-wren"))},
		{"handle reserved", !valid(validateHandle("admin"))},
		{"name ok", valid(validateName(normalizeName("  Theo   Grey ")))},
		{"name empty", !valid(validateName(normalizeName("   ")))},
		{"name control", !valid(validateName("Theo\x00"))},
		{"password short", !valid(validatePassword("password", "seven77"))},
		{"password ok", valid(validatePassword("password", "eight888"))},
		{"colour ok", valid(validateColour("c", "#3c6e9e"))},
		{"colour bad", !valid(validateColour("c", "blue"))},
	}
	for _, c := range cases {
		if !c.ok {
			t.Errorf("%s: unexpected result", c.name)
		}
	}
	if got := normalizeName("  Theo   Grey "); got != "Theo Grey" {
		t.Errorf("normalizeName = %q", got)
	}
}
