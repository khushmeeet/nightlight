// Package sim plays the games with simulated people who do their worst, on
// the real tables and WebSocket code, while the server restarts, crashes
// and loses its database around them. A judge (package judge) watches every
// position and every message, and says when a promise is broken.
//
// It all happens in memory and in simulated time (testing/synctest): an
// hour's wait takes no time, and one thing happens at a time, chosen by a
// seed. A run that finds something prints its seed and what everyone did,
// and the same seed plays it again:
//
//	go test ./internal/sim -sim.game poker -sim.seed 123
//	go test ./internal/sim -sim.for 5m -sim.from 1000
package sim

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"
	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/game/catalogue"
	"github.com/khushmeeet/nightlight/server/internal/judge"
	"github.com/khushmeeet/nightlight/server/internal/store"
	"github.com/khushmeeet/nightlight/server/internal/table"
)

// world is one simulated evening: a few people, one game, perhaps a
// rematch, and whatever goes wrong meanwhile.
type world struct {
	t      *testing.T
	seed   uint64
	rng    *rand.Rand
	games  *game.Catalogue
	engine game.Engine
	info   game.Info
	start  time.Time
	db     *database
	srv    *server // nil while it is down
	stormy bool    // the server and database have trouble
	healAt time.Time
	pingAt time.Time
	bootAt time.Time
	people []*person
	born   int     // people made up so far
	links  []*link // every connection still open
	table  *evening
	log    []string
	stats  map[string]int

	// cleanAt is how much trouble the database had had when it last held
	// all that players had been told, and troubleAt when it last had any.
	cleanAt, lastTrouble int
	troubleAt            time.Time
	// finishes are the members seated at each table whose game was seen to
	// end, unless a crash took the end back. tables counts the tables.
	finishes map[string][]int64
	tables   int

	mu       sync.Mutex
	latest   map[string][]byte // each table's game, as last audited
	faults   []string          // what the judge said of positions
	audited  int
	seedings uint64
}

// evening is the table being played at.
type evening struct {
	slug  string
	judge *judge.Table
	setup table.Setup
	phase string
	seats []judge.Seat
	// emptySince is when the last connection went, or zero.
	emptySince time.Time
	closed     string // why the table closed, once anyone was told
	lost       bool   // a guest table that went with its server
	over       bool
	next       string // the rematch's slug
	drawFrom   int    // the seat offering a draw, or -1
	started    time.Time
	seen       []string
}

// broken is what a world panics with once it has found something.
type broken string

func (w *world) fail(format string, args ...any) { panic(broken(fmt.Sprintf(format, args...))) }

// note adds a line to the story of the run.
func (w *world) note(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	if len(line) > 300 {
		line = line[:300] + "…"
	}
	w.log = append(w.log, fmt.Sprintf("%12s  %s", time.Since(w.start).Round(time.Millisecond), line))
}

func (w *world) did(what string) { w.stats[what]++ }

// chance is true once in n.
func (w *world) chance(n int) bool { return w.rng.IntN(n) == 0 }

func pick[T any](w *world, from []T) T { return from[w.rng.IntN(len(from))] }

// between is a random duration, more often short than long.
func (w *world) between(low, high time.Duration) time.Duration {
	f := w.rng.Float64()
	return low + time.Duration(f*f*float64(high-low))
}

// tableSeed gives each new table a seed that follows from the world's.
func (w *world) tableSeed() (seed [32]byte) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.seedings++
	binary.LittleEndian.PutUint64(seed[:], w.seed)
	binary.LittleEndian.PutUint64(seed[8:], w.seedings)
	return seed
}

// audit judges a position. It runs on the table's goroutine.
func (w *world) audit(p table.Position) {
	err := judge.Position(p.Engine, p.Game, p.Seats)
	data, _ := json.Marshal(p.Game)
	w.mu.Lock()
	defer w.mu.Unlock()
	w.audited++
	w.latest[p.Slug] = data
	if err != nil {
		w.faults = append(w.faults, fmt.Sprintf("version %d: %v", p.V, err))
	}
}

// game is a copy of the table's game as it really is, with everything its
// players aren't told, or nil if there is none.
func (w *world) game() game.Game {
	w.mu.Lock()
	data := w.latest[w.table.slug]
	w.mu.Unlock()
	if data == nil {
		return nil
	}
	g, err := w.engine.Load(data)
	if err != nil {
		return nil
	}
	return g
}

// quitters are those who have gone for good while it is their turn.
// Players may not be told whose turn it is, so this asks the game.
func (w *world) quitters() []*person {
	g := w.game()
	if g == nil {
		return nil
	}
	toMove := g.ToMove()
	return slices.DeleteFunc(slices.Clone(w.people), func(p *person) bool {
		return !p.gone || !p.seated || !slices.Contains(toMove, p.seat)
	})
}

// Running a world -------------------------------------------------------------

// outcome is how a run went.
type outcome struct {
	problem string
	log     []string
	stats   map[string]int
	audited int
}

// run plays one world from its seed. It must be called in a synctest
// bubble.
func run(t *testing.T, games *game.Catalogue, id string, seed uint64, stormy bool) (out outcome) {
	engine, ok := games.Lookup(id)
	if !ok {
		t.Fatalf("no game %q", id)
	}
	w := &world{
		t: t, seed: seed, rng: rand.New(rand.NewPCG(seed, 99)), games: games, engine: engine, info: engine.Info(),
		start: time.Now(), db: newDatabase(), stormy: stormy, stats: map[string]int{}, finishes: map[string][]int64{}, latest: map[string][]byte{},
	}
	defer func() {
		v := recover()
		if b, ok := v.(broken); ok {
			out.problem = string(b)
		} else if v != nil {
			w.tidy()
			panic(v)
		}
		w.tidy()
		out.log, out.stats, out.audited = w.log, w.stats, w.audited
	}()
	w.srv = w.newServer()
	w.gather()
	w.arrive()
	w.play(60 + w.rng.IntN(120))
	if w.follow() {
		w.play(30 + w.rng.IntN(60))
	}
	w.calm()
	w.leave()
	return out
}

// tidy ends whatever is still running, so the bubble can end.
func (w *world) tidy() {
	w.db.heal()
	for _, l := range w.links {
		l.drop()
	}
	if w.srv != nil {
		w.srv.bury()
	}
	time.Sleep(time.Minute) // writers and handshakes give up
}

// settle lets everything that was started finish, then hears what everyone
// was told and checks it.
func (w *world) settle() {
	for {
		synctest.Wait()
		w.hear()
		if !w.db.isBusy() {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if w.srv != nil && w.srv.isDead() {
		w.crashed()
	}
	w.mu.Lock()
	faults := w.faults
	w.mu.Unlock()
	if len(faults) > 0 {
		w.fail("a position the rules don't allow: %s", strings.Join(faults, "\n"))
	}
	if w.srv == nil || w.table == nil {
		return
	}
	for _, line := range w.srv.takeErrors() {
		if w.db.trouble() == w.cleanAt || strings.Contains(line, "panic") {
			w.fail("the server logged: %s", line)
		}
	}
	var deaf []string
	for _, l := range w.links {
		if l.deaf != nil {
			deaf = append(deaf, l.name)
		}
	}
	w.table.judge.Settled(deaf...)
	w.checkStored()
}

// hear passes on what has arrived on every connection.
func (w *world) hear() {
	open := w.links[:0:0]
	for _, l := range w.links {
		msgs, ended := l.take()
		var p *person
		for _, q := range w.people {
			if q.owns(l) {
				p = q
			}
		}
		for _, data := range msgs {
			if w.table != nil && l.slug == w.table.slug {
				m := w.table.judge.Received(l.name, data)
				if p != nil {
					p.hear(w, l, m)
				}
			}
		}
		if !ended {
			open = append(open, l)
			continue
		}
		if w.table != nil {
			w.table.judge.Ended(l.name)
		}
		if p != nil && p.link == l {
			if p.welcome {
				p.lostAt = l.lastAt
			}
			p.link, p.why = nil, int(l.why)
			// Whether a goodbye gets out before the connection ends is
			// chance, and nobody acts on it.
			if l.why == -1 || l.why == websocket.StatusNormalClosure {
				w.note("%s is disconnected", p.name)
			} else {
				w.note("%s is disconnected (%d)", p.name, l.why)
			}
		}
	}
	w.links = open
	if w.table != nil {
		if slices.ContainsFunc(w.people, (*person).listening) {
			w.table.emptySince = time.Time{}
		} else if w.table.emptySince.IsZero() {
			w.table.emptySince = time.Now()
		}
	}
}

// catchUp is how long after its last trouble the database may still lack
// something: tables try again a little sooner than this.
const catchUp = 20 * time.Second

// checkStored checks that the database holds what players were told: they
// must never see what a crash could take back. After the database has had
// trouble it may lag for a while.
func (w *world) checkStored() {
	if n := w.db.trouble(); n != w.lastTrouble {
		w.lastTrouble, w.troubleAt = n, time.Now()
	}
	if w.lastTrouble != w.cleanAt && time.Since(w.troubleAt) > catchUp && w.healAt.IsZero() {
		w.cleanAt = w.lastTrouble
	}
	ev := w.table
	if ev.closed != "" || ev.lost || !w.hasMember() || w.db.down {
		return
	}
	row, ok := w.db.row(ev.slug)
	if ok && row.Version > ev.judge.Newest() && !slices.ContainsFunc(w.people, (*person).listening) {
		return // nobody has heard the news yet
	}
	if !ok || row.Version != ev.judge.Newest() {
		// A table everyone has left may have closed.
		if w.db.trouble() == w.cleanAt && ev.emptySince.IsZero() {
			w.fail("players were told of version %d, but the database holds %d (a row %v)", ev.judge.Newest(), row.Version, ok)
		}
		return
	}
	if ev.phase != "" && row.Phase != ev.phase {
		// The same version, but not the same one: a refused move that was
		// stored after all, while players went on to something else.
		if w.db.trouble() == w.cleanAt {
			w.fail("players see phase %s, but the database holds %s", ev.phase, row.Phase)
		}
		return
	}
	for _, s := range ev.seats {
		if s.Kind != "member" {
			continue
		}
		found := false
		for _, r := range row.Seats {
			found = found || r.UserID != nil && *r.UserID == s.UserID && r.Seat == s.Seat
		}
		if !found && w.db.trouble() != w.cleanAt {
			return
		}
		if !found {
			w.fail("%s plays at version %d, but the database has nobody in seat %d, so they couldn't come back after a dropped connection", s.Name, row.Version, s.Seat)
		}
	}
	// Only someone at the table shows that there is no later version.
	if slices.ContainsFunc(w.people, (*person).listening) {
		w.cleanAt = w.db.trouble()
	}
}

// hasMember reports whether the table is one the database keeps, for all
// that is certain: a member whose account was half deleted may be gone.
func (w *world) hasMember() bool {
	return slices.ContainsFunc(w.people, func(p *person) bool { return p.isMember() && p.seated && !p.deleted && !p.leaving })
}

// pingEvery is how often each player's app says it is still there.
const pingEvery = 20 * time.Second

// pass lets time go by, with everyone's app pinging as it does.
func (w *world) pass(d time.Duration) {
	for until := time.Now().Add(d); time.Now().Before(until); {
		step := time.Until(until)
		if len(w.links) > 0 {
			step = min(step, max(time.Until(w.pingAt), time.Millisecond))
		}
		time.Sleep(step)
		if len(w.links) > 0 && !time.Now().Before(w.pingAt) {
			w.pingAt = time.Now().Add(pingEvery)
			for _, p := range w.people {
				if p.link != nil && p.welcome && !p.mute {
					p.link.send(judge.Request{Type: "ping"})
				}
			}
		}
		w.settle()
		if !w.healAt.IsZero() && !time.Now().Before(w.healAt) {
			w.note("the database is well again")
			w.db.heal()
			w.healAt = time.Time{}
		}
	}
}

// The people ------------------------------------------------------------------

// gather decides who plays.
func (w *world) gather() {
	most := min(w.info.MaxPlayers, 4)
	n := 1 + w.rng.IntN(most)
	if n == 1 && most > 1 && !w.chance(4) {
		n = 2
	}
	members := w.rng.IntN(3) // 0: nobody, 1: some, 2: everybody
	for range n {
		w.people = append(w.people, w.newcomer(members == 2 || members == 1 && w.chance(2)))
	}
}

// newcomer makes up a person.
func (w *world) newcomer(isMember bool) *person {
	p := &person{name: fmt.Sprintf("p%d", w.born), kind: pick(w, kinds), seat: -1}
	w.born++
	p.player = table.Player{GuestID: p.name, Name: p.name}
	if isMember {
		p.player = member(int64(w.born))
	}
	w.note("%s is %s (member %v)", p.name, p.kind.name, p.isMember())
	return p
}

// open has the first person open a table.
func (w *world) open() {
	n := len(w.people)
	setup := table.Setup{Players: max(n, w.info.MinPlayers), Pace: table.PaceLive, Options: game.Options{}}
	if spare := w.info.MaxPlayers - setup.Players; spare > 0 && w.chance(2) {
		setup.Players += w.rng.IntN(spare + 1)
	}
	setup.FillWithBots = setup.Players > n
	for _, o := range w.info.Options {
		setup.Options[o.Key] = pick(w, o.Choices).Value
	}
	everyone := !slices.ContainsFunc(w.people, func(p *person) bool { return !p.isMember() })
	switch {
	case everyone && w.chance(3):
		setup.Pace = table.PaceSlow
	case w.chance(3):
		setup.Clock = &table.Clock{Initial: 30 + w.rng.IntN(300), Increment: w.rng.IntN(6)}
	}
	host := w.people[0]
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	tb, err := w.srv.reg.Create(ctx, host.player, w.info.ID, setup, -1)
	if err != nil || w.srv.isDead() {
		if w.db.trouble() == w.cleanAt && !w.srv.isDead() {
			w.fail("opening a table: %v", err)
		}
		return
	}
	w.note("%s opens a table: %d seats, bots %v, %s, clock %+v, %v", host.name, setup.Players, setup.FillWithBots, setup.Pace, setup.Clock, setup.Options)
	w.sit(tb.Slug(), setup)
	host.seated = true
}

// sit makes slug the table everyone is at.
func (w *world) sit(slug string, setup table.Setup) {
	w.tables++
	w.table = &evening{slug: slug, setup: setup, drawFrom: -1, emptySince: time.Now()}
	w.table.judge = judge.NewTable(func(problem string) { w.fail("%s", problem) })
	for _, p := range w.people {
		p.stand()
	}
}

// arrive fills the lobby and starts the game, trying again whenever
// something goes wrong.
func (w *world) arrive() {
	defer func(stormy bool) { w.stormy = stormy }(w.stormy)
	for i := range 400 {
		if w.table != nil && w.table.phase == "playing" {
			return
		}
		if i == 200 {
			w.stormy = false // they would like to play tonight
		}
		w.trouble(12)
		if w.srv == nil {
			w.wait()
			continue
		}
		if w.table == nil || w.table.lost || w.table.closed != "" {
			w.table = nil
			w.open()
			w.settle()
			w.pass(w.between(200*time.Millisecond, 3*time.Second))
			continue
		}
		w.lobbyStep()
		w.pass(w.between(200*time.Millisecond, 3*time.Second))
	}
	w.fail("the game never started")
}

// lobbyStep has one person do what they need to before the start, or
// something else that people do in lobbies.
func (w *world) lobbyStep() {
	for _, p := range w.people {
		switch {
		case !p.seated:
			w.join(p)
			return
		case p.link == nil:
			p.connect(w)
			return
		case p.lobby == nil:
			w.settle()
			return
		}
	}
	p := pick(w, w.people)
	switch r := w.rng.IntN(12); {
	case r == 0 && !p.hosts():
		w.leaveLobby(p)
	case r == 1:
		p.refused(w, judge.Request{Type: "move", V: p.lobby.V, Move: "0"}, "wrong_phase")
	case r == 2 && !p.hosts():
		p.refused(w, judge.Request{Type: "start"}, "not_host")
	case r == 3:
		p.drop(w, w.between(0, 5*time.Second))
	case r == 4 && p.hosts():
		w.removeFromLobby(p)
	default:
		for _, q := range w.people {
			if !q.hosts() && !q.lobby.Seats[q.seat].Ready {
				q.expectAck(w, judge.Request{Type: "ready"})
				return
			}
		}
		for _, q := range w.people {
			if q.hosts() {
				q.expectAck(w, judge.Request{Type: "start"})
				return
			}
		}
	}
}

// call runs a request to the table that the app makes over HTTP.
func (w *world) call(what string, fn func(ctx context.Context, tb *table.Table) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	before := w.db.trouble()
	srv := w.srv
	tb, err := srv.reg.Get(ctx, w.table.slug)
	if err == nil {
		err = fn(ctx, tb)
	}
	var e *table.Error
	if err != nil && !errors.As(err, &e) && w.db.trouble() == before && !srv.isDead() {
		w.fail("%s: %v", what, err)
	}
	if err == nil && srv.isDead() {
		return errDead // it can't have answered
	}
	return err
}

func (w *world) join(p *person) {
	err := w.call(p.name+" joins", func(ctx context.Context, tb *table.Table) error {
		_, err := tb.Join(ctx, p.player, -1)
		return err
	})
	w.note("%s joins: %v", p.name, err)
	if errors.Is(err, table.ErrFull) {
		// There are never more people than seats, and those who are gone
		// for good have made room.
		w.fail("%s found every seat taken at a table for %d, with %d people about", p.name, w.table.setup.Players, len(w.people))
	}
	if err == nil {
		p.seated = true
	}
	w.settle()
}

func (w *world) leaveLobby(p *person) {
	err := w.call(p.name+" leaves", func(ctx context.Context, tb *table.Table) error { return tb.Leave(ctx, p.player) })
	w.note("%s leaves the lobby: %v", p.name, err)
	if err == nil {
		p.stand()
	}
	w.settle()
}

// removeFromLobby has the host take back someone's seat, or try to take
// their own, or one whose player isn't who the host thinks.
func (w *world) removeFromLobby(host *person) {
	seat := host.lobby.Seats[w.rng.IntN(len(host.lobby.Seats))]
	name := seat.Name
	if w.chance(4) {
		name = "Nobody"
	}
	i := slices.IndexFunc(w.people, func(p *person) bool { return p.seated && p.lobby != nil && p.seat == seat.Seat })
	err := w.call(host.name+" removes "+name, func(ctx context.Context, tb *table.Table) error {
		return tb.Remove(ctx, host.player, seat.Seat, name)
	})
	w.note("%s takes back seat %d from %q: %v", host.name, seat.Seat, name, err)
	switch {
	case err != nil:
	case i < 0 || seat.Host || name != seat.Name:
		w.fail("%s took back seat %d from %q, which holds %+v", host.name, seat.Seat, name, seat)
	default:
		w.did("removed")
		p := w.people[i]
		p.seated = false // before looking at what is stored: no member may be left
		listening := p.listening()
		w.settle()
		if listening && p.farewell != "removed" && w.srv != nil && !w.srv.isDead() {
			w.fail("%s was removed, but told %q", p.name, p.farewell)
		}
		p.stand()
	}
	w.settle()
}

// Play ------------------------------------------------------------------------

// done reports whether there is nothing left to play.
func (w *world) done() bool {
	return w.table.closed != "" || w.table.lost
}

// play has people take turns doing what they do.
func (w *world) play(steps int) {
	for range steps {
		if w.done() {
			return
		}
		w.trouble(35)
		if w.srv == nil {
			w.wait()
			continue
		}
		p := w.next()
		if p == nil {
			w.wait()
			continue
		}
		p.act(w)
		w.pass(w.between(150*time.Millisecond, 4*time.Second))
	}
}

// next is who does something now: mostly someone who can move.
func (w *world) next() *person {
	var able, moving []*person
	for _, p := range w.people {
		if p.gone || p.link == nil && time.Now().Before(p.back) {
			continue
		}
		able = append(able, p)
		if p.link != nil && p.canMove() {
			moving = append(moving, p)
		}
	}
	switch {
	case len(moving) > 0 && !w.chance(5):
		return pick(w, moving)
	case len(able) > 0:
		return pick(w, able)
	}
	return nil
}

// wait passes the time until something may happen again.
func (w *world) wait() {
	now := time.Now()
	until := now.Add(w.between(time.Second, 30*time.Second))
	if w.srv == nil {
		if now.Before(w.bootAt) {
			time.Sleep(w.bootAt.Sub(now))
		}
		w.boot()
		return
	}
	for _, p := range w.people {
		if !p.gone && p.link == nil && p.back.After(now) && p.back.Before(until) {
			until = p.back
		}
	}
	w.pass(until.Sub(now))
}

// Trouble ---------------------------------------------------------------------

// trouble makes something go wrong, about once in n calls.
func (w *world) trouble(n int) {
	if !w.stormy || w.srv == nil || !w.chance(n) {
		return
	}
	switch w.rng.IntN(7) {
	case 0:
		w.stop()
	case 1:
		w.note("the server is killed")
		w.did("crash")
		w.srv.die()
		w.settle()
	case 2, 3:
		in, after := 1+w.rng.IntN(3), w.chance(2)
		w.note("the server will die at write %d from now, after it %v", in, after)
		w.db.set(func(d *database) { d.dieIn, d.dieAfter = in, after })
	case 4:
		w.healAt = time.Now().Add(w.between(time.Second, 3*time.Minute))
		w.note("the database goes away for %v", time.Until(w.healAt))
		w.did("outage")
		w.db.set(func(d *database) { d.down = true })
	case 5:
		w.healAt = time.Now().Add(w.between(time.Second, time.Minute))
		slow := w.between(10*time.Millisecond, 7*time.Second)
		w.note("the database takes %v to answer, for %v", slow, time.Until(w.healAt))
		w.did("slow database")
		w.db.set(func(d *database) { d.delay = slow })
	case 6:
		w.note("the answer to the next write will be lost")
		w.did("lost answer")
		w.db.set(func(d *database) { d.loseReply = true })
	}
}

// stop has the server restart as it does for a deploy.
func (w *world) stop() {
	w.note("the server restarts")
	w.did("restart")
	guests := w.table != nil && !w.hasMember() && w.table.closed == ""
	if guests {
		// A member whose join a crash cut off has a seat all the same, if
		// it was stored first. Then the table is kept.
		row, _ := w.db.row(w.table.slug)
		guests = !slices.ContainsFunc(row.Seats, func(s store.SeatRow) bool { return s.UserID != nil })
	}
	var told []*person
	for _, p := range w.people {
		if guests && p.link != nil && p.welcome && p.link.deaf == nil {
			told = append(told, p)
		}
	}
	srv := w.srv
	if err := srv.stop(); err != nil {
		w.fail("shutting down: %v", err)
	}
	synctest.Wait()
	w.hear()
	for _, p := range told {
		if p.farewell != "restarting" {
			w.fail("%s wasn't told that the restart ended their game (%q)", p.name, p.farewell)
		}
	}
	w.srv = nil
	w.afterServer()
}

// crashed clears up after a server that died.
func (w *world) crashed() {
	w.note("the server is dead")
	srv := w.srv
	w.srv = nil
	srv.bury()
	synctest.Wait()
	w.hear()
	w.afterServer()
}

// afterServer works out what a server that is gone left behind.
func (w *world) afterServer() {
	w.bootAt = time.Now().Add(w.between(0, 90*time.Second))
	w.db.set(func(d *database) { d.dieIn = 0 })
	ev := w.table
	if ev == nil || ev.closed != "" {
		return
	}
	row, ok := w.db.row(ev.slug)
	if !ok {
		if w.hasMember() && w.db.trouble() == w.cleanAt && ev.judge.Newest() > 0 && ev.emptySince.IsZero() {
			w.fail("a table with members was lost with the server")
		}
		w.note("the table is lost")
		delete(w.finishes, ev.slug)
		ev.lost = true
		return
	}
	ev.judge.Restarted(row.Version, w.db.trouble() != w.cleanAt)
	ev.phase, ev.drawFrom, ev.seats = row.Phase, -1, nil
	if row.Phase != "finished" {
		// The end was never stored, nor even the start, perhaps.
		ev.over = false
		delete(w.finishes, ev.slug)
	}
	ev.emptySince = time.Now()
	var state struct {
		Seats []struct{ Resigned bool }
	}
	if err := json.Unmarshal(row.State, &state); err != nil {
		w.fail("the database holds an unreadable table: %v", err)
	}
	// Someone who sat down or resigned while the database was away may
	// find that forgotten. Whether it should have been stored is for the
	// judge to say, from the versions.
	for _, p := range w.people {
		p.seated = p.seated && slices.ContainsFunc(row.Seats, func(s store.SeatRow) bool {
			return s.UserID != nil && *s.UserID == p.player.UserID || s.GuestName != nil && *s.GuestName == p.name
		})
		p.resigned = p.resigned && p.seated && p.seat < len(state.Seats) && state.Seats[p.seat].Resigned
	}
}

func (w *world) boot() {
	w.note("the server starts")
	w.srv = w.newServer()
	if w.table != nil {
		w.table.emptySince = time.Now()
	}
}

// The end ---------------------------------------------------------------------

// follow moves everyone to the rematch, if there is one.
func (w *world) follow() bool {
	if w.done() || w.table.next == "" || w.srv == nil {
		return false
	}
	slug, setup := w.table.next, w.table.setup
	for _, l := range w.links {
		l.drop()
	}
	synctest.Wait()
	w.hear()
	w.note("everyone follows to the rematch")
	w.did("rematch")
	w.sit(slug, setup)
	for _, p := range w.people {
		// Someone who may have lost their seat asks for it again.
		p.seated, p.gone, p.resigned = !p.deleted && !p.leaving, false, false
		p.leaving = false
	}
	// Someone new takes the place of anyone who deleted their account.
	for i, p := range w.people {
		if p.deleted {
			w.people[i] = w.newcomer(p.isMember())
		}
	}
	w.wait()
	return true
}

// calm ends the trouble and has everyone who is still around play on
// properly: whatever happened before, the game must be playable to its
// end, or at least until they all resign.
func (w *world) calm() {
	w.note("all is calm from here")
	w.db.heal()
	w.healAt = time.Time{}
	w.stormy = false
	if w.srv == nil {
		w.boot()
	}
	w.pass(time.Second)
	idle, last := 0, int64(0)
	for i := 0; !w.done() && !w.table.over; i++ {
		if v := w.table.judge.Newest(); v != last {
			idle, last = 0, v
		}
		for _, p := range w.people {
			if !p.gone && p.link == nil && !w.done() {
				p.gone = !p.seated && w.table.phase != "lobby" // it began without them
				if p.seated {
					p.connect(w)
				}
			}
			p.mute = false
			if p.link != nil {
				p.link.unplug()
			}
		}
		w.settle()
		if w.done() || w.table.over {
			return
		}
		var here, moving []*person
		for _, p := range w.people {
			if p.link != nil && !p.gone {
				here = append(here, p)
				if p.canMove() {
					moving = append(moving, p)
				}
			}
		}
		switch {
		case w.table.phase == "lobby":
			w.lobbyStep()
			w.pass(time.Second)
		case len(here) == 0:
			return // everyone left for good
		case w.slow() && len(w.quitters()) > 0:
			w.awaitQuitter()
		case i > 250:
			// Long enough: end it.
			for _, p := range here {
				if p.link != nil && !w.table.over && !p.out() {
					p.resign(w)
				}
			}
			if !w.table.over && !w.done() {
				if w.slowGoesOn() {
					return // for those who left, until their time runs out
				}
				w.fail("everyone has resigned, but the game goes on")
			}
		case len(moving) > 0:
			pick(w, moving).move(w, 90)
			w.pass(150 * time.Millisecond)
		default:
			// A bot is to move, or someone whose seat is still held.
			if idle++; idle > 100 {
				for _, p := range w.people {
					w.note("%s: seat %d, connected %v, gone %v, resigned %v, may move %v", p.name, p.seat, p.link != nil, p.gone, p.resigned, p.canMove())
				}
				w.fail("nothing has happened for %d seconds, with %v to move", idle, w.game().ToMove())
			}
			w.pass(time.Second)
		}
	}
}

// slowMove is how long a slow game waits for someone's move.
const slowMove = 3 * 24 * time.Hour

func (w *world) slow() bool { return w.table.setup.Pace == table.PaceSlow }

// slowGoesOn reports whether people who have gone are still in a slow game
// with each other.
func (w *world) slowGoesOn() bool {
	n := 0
	for _, p := range w.people {
		if p.gone && p.seated && !p.resigned && !p.deleted {
			n++
		}
	}
	return w.slow() && n > 1
}

// awaitQuitter has everyone leave a slow game until the time of whoever
// it waits for has run out. When they come back, it must have moved on.
func (w *world) awaitQuitter() {
	w.note("everyone waits for those who left to run out of time")
	w.did("waited for a quitter")
	late := w.quitters()
	var here []*person
	for _, p := range w.people {
		if p.link != nil {
			here = append(here, p)
			p.drop(w, slowMove)
		}
	}
	w.pass(slowMove + time.Minute)
	for _, p := range here {
		p.connect(w)
	}
	p := here[0]
	if p.link == nil || p.state == nil || w.table.over {
		return
	}
	still := w.quitters()
	for _, q := range late {
		if slices.Contains(still, q) {
			w.fail("the game still waits for %s, who has been gone for three days", q.name)
		}
	}
}

// alone reports whether a slow game is down to one person, or none: then
// nobody else waits, and there is no limit.
func (w *world) alone() bool {
	n := 0
	for _, p := range w.people {
		out := p.seat >= 0 && w.table.seats != nil && (w.table.seats[p.seat].Out || w.table.seats[p.seat].Resigned)
		if p.seated && !p.resigned && !p.deleted && !p.leaving && !out {
			n++
		}
	}
	return w.slow() && n < 2
}

// playOut has someone look in on a slow game that was left unfinished,
// every few days. Those who don't move drop out one by one, until it ends.
func (w *world) playOut() {
	if !w.slow() {
		return
	}
	for range 2 * len(w.people) {
		row, ok := w.db.row(w.table.slug)
		if !ok || row.Phase != "playing" || w.alone() {
			return
		}
		w.pass(slowMove + time.Hour)
		for _, p := range w.people {
			if p.seated && !p.deleted {
				p.connect(w) // bots only play while someone is there
				w.pass(2 * time.Minute)
				if p.link != nil {
					p.drop(w, slowMove)
				}
				break
			}
		}
	}
	w.fail("a slow game that nobody plays goes on for weeks")
}

// leave has everyone go, and checks that the table clears itself up and
// the server stops cleanly.
func (w *world) leave() {
	w.note("everyone goes home")
	for _, l := range w.links {
		l.drop()
	}
	w.settle()
	ev := w.table
	w.playOut()
	w.pass(8 * 24 * time.Hour)
	if n := w.srv.reg.Running(); n > 0 {
		w.fail("%d tables are still running a week after everyone left", n)
	}
	if row, ok := w.db.row(ev.slug); ok {
		// A slow game that nobody else is in waits for ever, by design.
		// Anything else must be gone, or due to go.
		forever := row.ExpiresAt == nil && !(row.Phase == "playing" && w.alone())
		if forever || row.ExpiresAt != nil && row.ExpiresAt.After(time.Now()) {
			w.fail("the table is still stored a week after everyone left, in phase %s, to be deleted %v", row.Phase, row.ExpiresAt)
		}
	}
	for _, p := range w.people {
		if !p.isMember() || p.deleted || p.leaving {
			continue
		}
		seen := 0
		for _, ids := range w.finishes {
			if slices.Contains(ids, p.player.UserID) {
				seen++
			}
		}
		// A game may also end with nobody there to see it.
		if got := w.db.played(p.player.UserID); got < seen || got > w.tables {
			w.fail("%s saw %d games end at %d tables, but %d were counted", p.name, seen, w.tables, got)
		}
	}
	if err := w.srv.stop(); err != nil {
		w.fail("shutting down: %v", err)
	}
	w.srv = nil
}

func gamesUnderTest() *game.Catalogue { return catalogue.Games(nil) }
