// Package crowd plays Nightlight as a crowd of real people would: many at
// once, over real connections, against the real server run as a process of
// its own on a real database. Some play properly, and some drop their
// connection, stall, quit, cheat or throw rubbish at the server. Meanwhile
// the server is killed, deployed again and cut off from its database.
//
// Package sim does the same in simulated time, one thing at a time and from
// a seed, which finds mistakes in the tables and lets them be played again.
// The crowd finds what only shows with a real server: limits, races, slow
// answers, and whatever the pieces around the tables get wrong. The same
// judge (package judge) watches every table in both.
//
// The crowd only ever plays on a server that it started itself, with a
// database of its own on this machine, so it can't be let loose on
// production.
//
//	go run ./cmd/crowd -people 200 -for 1m -faults 15s
package crowd

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	mathrand "math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/game/catalogue"
)

// Options say what kind of crowd it is.
type Options struct {
	// Server is the server program to run.
	Server string
	// Database is a Postgres on this machine whose role may create
	// databases. The crowd makes one for itself and drops it afterwards.
	Database string
	// Env is added to the server's environment.
	Env []string

	People int
	// Members is how many in a hundred have an account.
	Members int
	// For is how long they play, once everyone has arrived.
	For time.Duration
	// Think is how long people take over a move, on average.
	Think time.Duration
	// Evening is how long a game may take before everyone gives up on it.
	Evening time.Duration
	// Games and Kinds narrow down what is played, and by whom.
	Games, Kinds []string
	// Bots is how many in a hundred tables have more seats than people.
	Bots int
	// Faults is how long there is between faults, on average. Zero is for
	// none.
	Faults time.Duration
	// Breaks narrows down what goes wrong: crash, deploy, database,
	// slow-database, connections, slow-connections.
	Breaks []string
	// Rush is how many members sign in again at the same moment, a third
	// of the way through.
	Rush int

	// ServerLog gets what the server logs, if set.
	ServerLog io.Writer
	// Say reports on progress, if set.
	Say func(format string, args ...any)
}

// crowd is one run.
type crowd struct {
	Options
	games []game.Info
	kinds []*kind
	srv   *server
	db    *wire         // between the server and its database
	wifi  *wire         // between the server and people with bad connections
	admin *pgxpool.Pool // the same database, whatever happens to the wire
	http  *http.Client
	*figures
	start time.Time

	// gate is held by whoever is connecting to a table, and by the fault
	// injector while it replaces the server, so that nobody is connected
	// while the judges are told what the last one left behind.
	gate sync.RWMutex
	// down is the server being away, and trouble its database.
	down, trouble spell
	wifiDown      spell        // bad connections being worse
	replacing     sync.Mutex   // held while the server is being replaced
	links         atomic.Int64 // connections to tables still being read

	home     chan struct{} // closed once it is time to go home
	homeward context.Context

	mu       sync.Mutex
	alarm    chan struct{} // closed when the server goes down
	evenings map[*evening]bool
	most     int // evenings at once
	people   int
	members  int
	regulars []*person     // members with an account to sign in to
	finished map[int64]int // games each member saw the end of
	tables   map[int64]int // tables each member has sat at
	problems []Problem
	conns    int // the most the server has had open
}

// catchUp is how long after trouble with the database something may still
// be put down to it: tables try to save again after 15 seconds.
const catchUp = 25 * time.Second

// Run lets a crowd loose and reports how it went. The error is for a crowd
// that couldn't play at all; what it found wrong is in the report.
func Run(ctx context.Context, o Options) (*Report, error) {
	c := &crowd{
		Options: o, figures: newFigures(), start: time.Now(),
		home: make(chan struct{}), alarm: make(chan struct{}), evenings: map[*evening]bool{},
		finished: map[int64]int{}, tables: map[int64]int{},
	}
	if c.Say == nil {
		c.Say = func(string, ...any) {}
	}
	if err := c.choose(); err != nil {
		return nil, err
	}
	clear, err := c.setUp(ctx)
	defer clear()
	if err != nil {
		return nil, err
	}
	return c.run(ctx)
}

// choose works out which games are played and what kinds of people come.
func (c *crowd) choose() error {
	for _, info := range catalogue.Games(nil).Infos() {
		if len(c.Games) == 0 || slices.Contains(c.Games, info.ID) {
			c.games = append(c.games, info)
		}
	}
	for _, k := range kinds {
		if len(c.Kinds) == 0 || slices.Contains(c.Kinds, k.name) {
			c.kinds = append(c.kinds, k)
		}
	}
	for _, name := range c.Breaks {
		if faults[name] == nil {
			return fmt.Errorf("nothing breaks a %q", name)
		}
	}
	if len(c.games) == 0 || len(c.kinds) == 0 {
		return fmt.Errorf("there is nobody of the kinds %q to play %q", c.Kinds, c.Games)
	}
	return nil
}

// local reports whether host is this machine.
func local(host string) bool {
	if strings.HasPrefix(host, "/") || host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// setUp makes the database, and starts the server on it. Call clear when
// done, whether or not it worked.
func (c *crowd) setUp(ctx context.Context) (clear func(), err error) {
	var undo []func()
	clear = func() {
		for _, f := range slices.Backward(undo) {
			f()
		}
	}
	cfg, err := pgx.ParseConfig(c.Database)
	if err != nil {
		return clear, err
	}
	hosts := []string{cfg.Host}
	for _, f := range cfg.Fallbacks { // tried if the first doesn't answer
		hosts = append(hosts, f.Host)
	}
	for _, host := range hosts {
		if !local(host) {
			return clear, fmt.Errorf("the crowd only plays on a database on this machine, not on %s", host)
		}
	}
	main, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return clear, err
	}
	undo = append(undo, func() { main.Close(context.Background()) })
	name := "nightlight_crowd_" + strings.ToLower(rand.Text()[:12])
	if _, err := main.Exec(ctx, "CREATE DATABASE "+name+" ENCODING 'UTF8' TEMPLATE template0"); err != nil {
		return clear, err
	}
	undo = append(undo, func() { main.Exec(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)") })

	network, addr := "tcp", net.JoinHostPort(cfg.Host, strconv.Itoa(int(cfg.Port)))
	if strings.HasPrefix(cfg.Host, "/") {
		network, addr = "unix", filepath.Join(cfg.Host, fmt.Sprintf(".s.PGSQL.%d", cfg.Port))
	}
	if c.db, err = newWire(network, addr); err != nil {
		return clear, err
	}
	undo = append(undo, c.db.close)

	own, err := pgxpool.ParseConfig(c.Database)
	if err != nil {
		return clear, err
	}
	own.ConnConfig.Database, own.MaxConns = name, 4
	if c.admin, err = pgxpool.NewWithConfig(ctx, own); err != nil {
		return clear, err
	}
	undo = append(undo, c.admin.Close)

	// As many connections as in production, however many processors there are
	// here: see checkQuiet.
	through := url.URL{Scheme: "postgres", User: url.UserPassword(cfg.User, cfg.Password), Host: c.db.addr(), Path: "/" + name, RawQuery: "sslmode=disable&pool_max_conns=4"}
	if c.srv, err = newServer(c.Server, through.String(), c.ServerLog, c.Env); err != nil {
		return clear, err
	}
	if c.wifi, err = newWire("tcp", c.srv.addr); err != nil {
		return clear, err
	}
	undo = append(undo, c.wifi.close)
	c.http = &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			DialContext:         (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
			MaxIdleConnsPerHost: 200,
			IdleConnTimeout:     20 * time.Second,
		},
	}
	if err := c.srv.start(); err != nil {
		return clear, err
	}
	undo = append(undo, func() {
		if gone, _ := c.srv.hasExited(); !gone {
			c.srv.kill()
		}
	})
	return clear, nil
}

func (c *crowd) run(ctx context.Context) (*Report, error) {
	var stop context.CancelFunc
	c.homeward, stop = context.WithCancel(ctx)
	defer stop()
	before := c.srv.measure().conns

	c.Say("%d people arrive", c.People)
	circles := c.arrive()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if len(c.problems) > 0 && len(circles) == 0 {
		return nil, errors.New(c.problems[0].What)
	}
	c.Say("everyone is here after %v; they play for %v", time.Since(c.start).Round(time.Second), c.For)

	watching := make(chan struct{})
	var watchers sync.WaitGroup
	watchers.Go(func() { c.watch(watching) })
	began, used := time.Now(), c.srv.measure().cpu
	var playing sync.WaitGroup
	for _, circle := range circles {
		playing.Go(func() { circle.play(c) })
	}
	var pests sync.WaitGroup
	if len(c.Kinds) == 0 {
		pests.Go(c.pester)
		pests.Go(c.dawdle)
	}
	if c.Rush > 0 {
		pests.Go(func() {
			if c.pause(c.For / 3) {
				c.rush()
			}
		})
	}
	if c.Faults > 0 {
		pests.Go(c.injectFaults)
	}
	select {
	case <-time.After(c.For):
	case <-ctx.Done():
	}
	took, cpu := time.Since(began), c.srv.measure().cpu-used
	c.Say("time to go home")
	close(c.home)
	stop()
	pests.Wait() // the last fault is over before anyone counts anything
	playing.Wait()
	c.checkQuiet(before)
	c.checkCounts()
	close(watching)
	watchers.Wait()
	if ctx.Err() == nil {
		if took, err := c.srv.stop(); err != nil {
			c.problem(nil, "stopping at the end: %v", err)
		} else {
			c.took("the server stops", took)
		}
		c.checkLog()
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	return &Report{
		People: c.people, Members: c.members, Tables: c.most, Took: took, CPU: cpu,
		Counts: c.counts(), Timings: c.timings(), Connections: c.conns, Memory: c.srv.peakMemory(),
		Problems: c.problems,
	}, nil
}

// pause waits for d, and reports false if it is time to go home instead.
func (c *crowd) pause(d time.Duration) bool {
	select {
	case <-time.After(d):
		return true
	case <-c.home:
		return false
	}
}

func (c *crowd) isLate() bool {
	select {
	case <-c.home:
		return true
	default:
		return false
	}
}

// problem notes something wrong, with the story of the table it was at.
func (c *crowd) problem(story []string, format string, args ...any) {
	p := Problem{At: time.Since(c.start), What: fmt.Sprintf(format, args...), Story: story}
	alike := details.ReplaceAllString(p.What, "#")
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.problems {
		if q := &c.problems[i]; details.ReplaceAllString(q.What, "#") == alike {
			q.Again++
			return
		}
	}
	c.Say("PROBLEM: %.300s", p.What)
	c.problems = append(c.problems, p)
}

// details are what differs between one problem and another like it: names,
// numbers, times and tables.
var details = regexp.MustCompile(`[a-z]+-[a-z]+-\d+|p?\d[\d.:TZ-]*[a-zµ]*`)

// excused reports whether something that was begun at at and went wrong can
// be put down to the server being away, or its database.
func (c *crowd) excused(at time.Time) bool {
	return c.down.since(at.Add(-time.Second)) || c.trouble.since(at.Add(-time.Second))
}

// unsaved reports whether something the server knew at at may not be in
// the database, or may have been lost since because it wasn't.
func (c *crowd) unsaved(at time.Time) bool {
	return c.down.since(at.Add(-time.Second)) || c.trouble.since(at.Add(-catchUp))
}

// arrive has everyone sign up, a few at a time, and find who they play
// with.
func (c *crowd) arrive() []*circle {
	var circles []*circle
	for left := c.People; left > 0; {
		n := min(1+mathrand.IntN(4), left)
		left -= n
		k := &circle{}
		for range n {
			k.people = append(k.people, c.newcomer(chance(c.Members)))
		}
		circles = append(circles, k)
	}
	var all sync.WaitGroup
	doors := make(chan struct{}, 8)
	for _, k := range circles {
		for _, p := range k.people {
			if !p.member {
				continue
			}
			doors <- struct{}{}
			all.Go(func() {
				defer func() { <-doors }()
				p.signUp()
			})
		}
	}
	all.Wait()
	return circles
}

// chance is true this often in a hundred.
func chance(percent int) bool { return mathrand.IntN(100) < percent }

func pick[T any](from []T) T { return from[mathrand.IntN(len(from))] }

// between is a random duration, more often short than long.
func between(low, high time.Duration) time.Duration {
	f := mathrand.Float64()
	return low + time.Duration(f*f*float64(high-low))
}

// watch keeps an eye on the server until done is closed.
func (c *crowd) watch(done chan struct{}) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-done:
			return
		case <-tick.C:
		}
		u := c.srv.measure()
		c.mu.Lock()
		c.conns = max(c.conns, u.conns)
		c.mu.Unlock()
		c.checkLog()
		if gone, err := c.srv.hasExited(); gone && !c.down.going() {
			c.problem(c.srv.lastErrors(10), "the server died: %v", err)
			c.replace(func() error { return nil }, 0)
		}
	}
}

// checkLog looks for errors the server logged that nothing explains.
func (c *crowd) checkLog() {
	for _, e := range c.srv.takeErrors() {
		if strings.Contains(e.line, "panic") || !c.excused(e.at.Add(-10*time.Second)) {
			c.problem(nil, "the server logged: %.2000s", e.line)
		}
	}
}

// checkQuiet checks that the server lets go of everyone once they have
// left. It had before connections open at the start.
func (c *crowd) checkQuiet(before int) {
	c.http.CloseIdleConnections()
	if before < 0 {
		return
	}
	const spare = 15 // to the database (4 at most) and Stockfish, and a few just closing
	n := 0
	for range 40 {
		if n = c.srv.measure().conns; n <= before+spare {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	c.problem(nil, "everyone left 20 seconds ago, but the server still has %d connections open, after %d at the start", n, before)
}

// checkCounts checks that every game a member saw the end of was counted
// for them, and none twice.
func (c *crowd) checkCounts() {
	rows, err := c.admin.Query(context.Background(), "SELECT user_id, sum(plays) FROM play_counts GROUP BY user_id")
	if err != nil {
		c.problem(nil, "reading the play counts: %v", err)
		return
	}
	plays := map[int64]int{}
	var id int64
	var n int
	if _, err := pgx.ForEachRow(rows, []any{&id, &n}, func() error { plays[id] = n; return nil }); err != nil {
		c.problem(nil, "reading the play counts: %v", err)
	}
	c.mu.Lock()
	var wrong []string
	for _, p := range c.regulars {
		if got := plays[p.id]; !p.deleted && (got < c.finished[p.id] || got > c.tables[p.id]) {
			wrong = append(wrong, fmt.Sprintf("%s saw %d games end at %d tables, but %d were counted", p.name, c.finished[p.id], c.tables[p.id], got))
		}
	}
	c.mu.Unlock()
	if len(wrong) > 0 {
		c.problem(wrong, "%d members' games were counted wrong", len(wrong))
	}
}
