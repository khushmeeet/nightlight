// Command crowd plays Nightlight as a crowd of people would, against a real
// server that it starts itself on this machine, and reports what broke and
// how fast everything was. See package crowd.
//
//	make db-up
//	go run ./cmd/crowd -people 200 -for 1m -faults 15s
//
// It takes no address: it can't be used on a server that anyone uses.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/khushmeeet/nightlight/server/internal/crowd"
)

func main() {
	ok, err := run()
	if err != nil {
		fmt.Fprintln(os.Stderr, "crowd:", err)
	}
	if err != nil || !ok {
		os.Exit(1)
	}
}

func run() (ok bool, err error) {
	var o crowd.Options
	db := os.Getenv("NIGHTLIGHT_TEST_DATABASE_URL")
	if db == "" {
		db = "postgres://nightlight:nightlight@localhost:5433/nightlight?sslmode=disable"
	}
	flag.IntVar(&o.People, "people", 100, "how many people come")
	flag.DurationVar(&o.For, "for", time.Minute, "how long they play")
	flag.IntVar(&o.Members, "members", 60, "how many in a hundred have an account")
	flag.IntVar(&o.Bots, "bots", 40, "how many in a hundred tables have seats for bots")
	flag.DurationVar(&o.Think, "think", 2*time.Second, "how long people take over a move, on average")
	flag.DurationVar(&o.Evening, "evening", 90*time.Second, "how long a game may take before everyone resigns")
	flag.DurationVar(&o.Faults, "faults", 0, "how long between faults, on average; none if zero")
	flag.IntVar(&o.Rush, "rush", 0, "how many members sign in at the same moment, a third of the way through")
	flag.StringVar(&o.Database, "db", db, "a Postgres on this machine, whose role may create databases")
	flag.StringVar(&o.Server, "server", "", "the server program to run, instead of building it")
	games := flag.String("games", "", "play only these games, such as chess,poker")
	kinds := flag.String("kinds", "", "only these kinds of people: regular, dropper, quitter, staller, cheater, vandal, socialiser")
	breaks := flag.String("break", "", "only break these: crash, deploy, database, slow-database, connections, slow-connections")
	logTo := flag.String("log", "", "a file to keep the server's log in")
	flag.Parse()
	if flag.NArg() > 0 {
		return false, fmt.Errorf("unexpected %q", flag.Args())
	}
	split := func(s string) []string {
		return strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' })
	}
	o.Games, o.Kinds, o.Breaks = split(*games), split(*kinds), split(*breaks)

	if o.Server == "" {
		dir, err := os.MkdirTemp("", "crowd")
		if err != nil {
			return false, err
		}
		defer os.RemoveAll(dir)
		o.Server = filepath.Join(dir, "nightlight")
		build := exec.Command("go", "build", "-o", o.Server, "github.com/khushmeeet/nightlight/server/cmd/nightlight")
		build.Stderr = os.Stderr
		if err := build.Run(); err != nil {
			return false, fmt.Errorf("building the server: %w", err)
		}
	}
	if *logTo != "" {
		f, err := os.Create(*logTo)
		if err != nil {
			return false, err
		}
		defer f.Close()
		o.ServerLog = io.Writer(f)
	}
	start := time.Now()
	o.Say = func(format string, args ...any) {
		fmt.Fprintf(os.Stderr, "%7.1fs  %s\n", time.Since(start).Seconds(), fmt.Sprintf(format, args...))
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	report, err := crowd.Run(ctx, o)
	if err != nil {
		if ctx.Err() != nil {
			return false, errors.New("stopped")
		}
		return false, err
	}
	report.Print(os.Stdout)
	return len(report.Problems) == 0, nil
}
