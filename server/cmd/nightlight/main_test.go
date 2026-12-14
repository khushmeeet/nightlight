package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestWebApp(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"index.html":                      "the app",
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
	h := webApp(dir)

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
				if string(b) != tc.body {
					t.Errorf("body %q, want %q", b, tc.body)
				}
			}
		})
	}
}
