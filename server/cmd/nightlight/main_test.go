package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWebApp(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"index.html":                      "<html><head></head><body>the app</body></html>",
		"robots.txt":                      "robots",
		"_app/version.json":               `{"version":"1"}`,
		"_app/immutable/entry/app.Ab1.js": "script",
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	base, _ := url.Parse("https://nightlight.example")
	h := webApp(dir, base)

	const immutable = "public, max-age=31536000, immutable"
	tests := []struct {
		path   string
		status int
		body   string
		cache  string
	}{
		{"/", 200, "the app", "no-cache"},
		{"/index.html", 301, "", "no-cache"}, // FileServer redirects to /
		{"/friends", 200, "the app", "no-cache"},
		{"/t/abc123", 200, "the app", "no-cache"},
		{"/robots.txt", 200, "robots", "no-cache"},
		{"/_app/version.json", 200, `{"version":"1"}`, "no-cache"},
		{"/_app/immutable/entry/app.Ab1.js", 200, "script", immutable},
		{"/_app/immutable/entry/app.Old.js", 404, "", ""},
		{"/_app/missing.json", 404, "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			res := rec.Result()
			if res.StatusCode != tc.status {
				t.Fatalf("status %d, want %d", res.StatusCode, tc.status)
			}
			if got := res.Header.Get("Cache-Control"); got != tc.cache {
				t.Errorf("Cache-Control %q, want %q", got, tc.cache)
			}
			if tc.body != "" {
				b, _ := io.ReadAll(res.Body)
				if !strings.Contains(string(b), tc.body) {
					t.Errorf("body %q, want it to contain %q", b, tc.body)
				}
			}
		})
	}
}

// The app's pages carry a link preview, with absolute links, that says
// what a table's link and a friend link are.
func TestWebAppPreview(t *testing.T) {
	dir := t.TempDir()
	page := `<html><head><link rel="icon" href="/x.svg"></head><body>the app</body></html>`
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	base, _ := url.Parse("https://nightlight.example")
	h := webApp(dir, base)

	tests := []struct {
		target string
		want   []string
	}{
		{"/", []string{
			`<title>Nightlight · Play classic games with friends</title>`,
			`<meta property="og:url" content="https://nightlight.example/" />`,
			`<meta property="og:image" content="https://nightlight.example/og.png" />`,
			`<meta name="twitter:card" content="summary_large_image" />`,
			`<link rel="icon" href="/x.svg">`, // the page's own head is kept
		}},
		{"/t/abc123", []string{
			`<meta property="og:title" content="You’re invited to a game on Nightlight" />`,
			`<meta property="og:url" content="https://nightlight.example/t/abc123" />`,
		}},
		{"/add/sam", []string{`<meta property="og:title" content="Be friends on Nightlight" />`}},
		// The query is left out, and the path is escaped.
		{"/reset-password?token=secret", []string{`content="https://nightlight.example/reset-password" />`}},
		{"/x%22%3E%3Cscript%3E", []string{`content="https://nightlight.example/x%22%3E%3Cscript%3E" />`}},
	}
	for _, tc := range tests {
		t.Run(tc.target, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.target, nil))
			res := rec.Result()
			if ct := res.Header.Get("Content-Type"); ct != "text/html; charset=utf-8" {
				t.Errorf("Content-Type %q", ct)
			}
			b, _ := io.ReadAll(res.Body)
			body := string(b)
			for _, w := range tc.want {
				if !strings.Contains(body, w) {
					t.Errorf("body lacks %s\n%s", w, body)
				}
			}
			if strings.Contains(body, "secret") || strings.Contains(body, "<script>") {
				t.Errorf("body has the query or the raw path:\n%s", body)
			}
			if !strings.HasSuffix(body, "</head><body>the app</body></html>") {
				t.Errorf("the tags are not in the head:\n%s", body)
			}
		})
	}
}
