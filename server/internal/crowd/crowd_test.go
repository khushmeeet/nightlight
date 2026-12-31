package crowd

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestCrowd has a small crowd play for a few seconds, while the server and
// its database come and go. Longer and larger ones are for cmd/crowd.
func TestCrowd(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the server as a process")
	}
	db := os.Getenv("NIGHTLIGHT_TEST_DATABASE_URL")
	if db == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("NIGHTLIGHT_TEST_DATABASE_URL is not set")
		}
		t.Skip("NIGHTLIGHT_TEST_DATABASE_URL is not set; skipping a test that needs Postgres")
	}
	server := filepath.Join(t.TempDir(), "nightlight")
	if out, err := exec.Command("go", "build", "-o", server, "../../cmd/nightlight").CombinedOutput(); err != nil {
		t.Fatalf("building the server: %v\n%s", err, out)
	}
	for _, c := range []struct {
		name string
		o    Options
	}{
		{"calm", Options{People: 25, Rush: 15}},
		{"crashes", Options{People: 25, Faults: 3 * time.Second, Breaks: []string{"crash", "deploy"}}},
		{"everything", Options{People: 25, Faults: 2 * time.Second}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			o := c.o
			o.Server, o.Database = server, db
			o.Members, o.Bots = 70, 40
			o.For, o.Think, o.Evening = 15*time.Second, 200*time.Millisecond, 10*time.Second
			var said bytes.Buffer
			o.Say = func(format string, args ...any) { t.Logf(format, args...) }
			r, err := Run(t.Context(), o)
			if err != nil {
				t.Fatal(err)
			}
			r.Print(&said)
			if len(r.Problems) > 0 {
				t.Errorf("%d kinds of problem:\n%s", len(r.Problems), &said)
			}
			// A crowd that did nothing would have found nothing.
			if r.Counts["move"] < 15 || r.Counts["game over"] == 0 {
				t.Errorf("they hardly played:\n%s", &said)
			}
		})
	}
}

// TestOnlyOnThisMachine checks that a crowd can't be let loose elsewhere.
func TestOnlyOnThisMachine(t *testing.T) {
	for _, url := range []string{
		"postgres://nightlight@db.example.com/nightlight",
		"postgres://nightlight@10.0.0.7:5432/nightlight",
		"host=nightlight.flycast user=nightlight",
		// Whoever connects goes on to the next host if one doesn't answer.
		"postgres://nightlight@localhost:1,db.example.com:5432/nightlight",
	} {
		_, err := Run(t.Context(), Options{Server: "/nonexistent", Database: url, People: 1, For: time.Second})
		if err == nil || !strings.Contains(err.Error(), "only plays on a database on this machine") {
			t.Errorf("a crowd on %s: %v", url, err)
		}
	}
	for host, want := range map[string]bool{
		"localhost": true, "127.0.0.1": true, "::1": true, "/var/run/postgresql": true,
		"": false, "nightlight.games": false, "0.0.0.0": false, "localhost.example.com": false,
	} {
		if local(host) != want {
			t.Errorf("local(%q) is %v", host, !want)
		}
	}
}
