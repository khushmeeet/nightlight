// Package storetest gives tests a fresh, migrated Postgres database.
package storetest

import (
	"context"
	"crypto/rand"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/khushmeeet/nightlight/server/internal/store"
)

// EnvURL names the variable holding the Postgres URL tests connect to. The
// role must be allowed to create databases.
const EnvURL = "NIGHTLIGHT_TEST_DATABASE_URL"

// New returns a Store backed by a new, empty, migrated database that is
// dropped when the test ends. It skips the test when EnvURL is unset.
func New(t testing.TB) *store.Store {
	t.Helper()
	st, _ := NewWithControl(t)
	return st
}

// DB lets a test take its database away and bring it back, as a
// database restart or a network fault would.
type DB struct {
	t     testing.TB
	admin string // a URL for the server, outside the test's database
	name  string
	url   string
}

// URL is the test database's connection URL, for a server under test.
func (d *DB) URL() string { return d.url }

// NewWithControl is New, and also returns control of the database.
func NewWithControl(t testing.TB) (*store.Store, *DB) {
	t.Helper()
	base := os.Getenv(EnvURL)
	if base == "" {
		// In CI a skipped test would pass without testing anything.
		if os.Getenv("CI") != "" {
			t.Fatal(EnvURL + " must be set in CI, where every test runs")
		}
		t.Skip(EnvURL + " is not set; skipping a test that needs Postgres")
	}

	// Cleanups run after the test's context is cancelled, so this setup
	// uses its own.
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatalf("storetest: connect: %v", err)
	}
	name := "nightlight_test_" + strings.ToLower(rand.Text()[:12])
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("storetest: create database: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("storetest: drop database: %v", err)
		}
		admin.Close(ctx)
	})

	u, err := url.Parse(base)
	if err != nil {
		t.Fatalf("storetest: parse %s: %v", EnvURL, err)
	}
	u.Path = "/" + name
	st, err := store.Open(ctx, u.String())
	if err != nil {
		t.Fatalf("storetest: %v", err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("storetest: %v", err)
	}
	return st, &DB{t: t, admin: base, name: name, url: u.String()}
}

// Down takes the database away: it refuses new connections and ends the
// ones it has, so every query fails until Up.
func (d *DB) Down() {
	d.t.Helper()
	d.exec("ALTER DATABASE " + d.name + " ALLOW_CONNECTIONS false")
	d.exec("SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '" + d.name + "' AND pid <> pg_backend_pid()")
}

// Up brings the database back after Down.
func (d *DB) Up() {
	d.t.Helper()
	d.exec("ALTER DATABASE " + d.name + " ALLOW_CONNECTIONS true")
}

func (d *DB) exec(sql string) {
	d.t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, d.admin)
	if err != nil {
		d.t.Fatalf("storetest: connect: %v", err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, sql); err != nil {
		d.t.Fatalf("storetest: %s: %v", sql, err)
	}
}
