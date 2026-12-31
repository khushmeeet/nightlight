package crowd

import (
	"context"
	"encoding/json"
	"maps"
	mathrand "math/rand/v2"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// faults are what can go wrong.
var faults = map[string]func(c *crowd){
	"crash":            (*crowd).crash,
	"deploy":           (*crowd).deploy,
	"database":         (*crowd).loseDatabase,
	"slow-database":    (*crowd).slowDatabase,
	"connections":      (*crowd).loseWifi,
	"slow-connections": (*crowd).slowWifi,
}

// injectFaults breaks something every now and then, until it is time to go
// home. Afterwards everything works.
func (c *crowd) injectFaults() {
	names := c.Breaks
	if len(names) == 0 {
		names = slices.Collect(maps.Keys(faults))
	}
	var next []string // so that each happens as often as the others
	for c.pause(max(time.Duration(mathrand.ExpFloat64()*float64(c.Faults)), time.Second)) {
		if len(next) == 0 {
			next = slices.Clone(names)
			mathrand.Shuffle(len(next), func(i, j int) { next[i], next[j] = next[j], next[i] })
		}
		faults[next[0]](c)
		next = next[1:]
	}
}

// crash kills the server, sometimes while its database is away.
func (c *crowd) crash() {
	both := chance(25) && (len(c.Breaks) == 0 || slices.Contains(c.Breaks, "database"))
	if both {
		c.Say("the database goes away, and then the server is killed")
		c.trouble.begin()
		c.db.cut()
		c.pause(between(0, 3*time.Second))
	} else {
		c.Say("the server is killed")
	}
	c.did("fault: crash")
	c.replace(func() error { c.srv.kill(); c.db.mend(); return nil }, between(0, 3*time.Second))
	c.trouble.end()
}

// deploy stops the server as a deploy does, and starts it again.
func (c *crowd) deploy() {
	c.Say("the server is deployed again")
	c.did("fault: deploy")
	guests := c.guestTables()
	c.replace(func() error {
		took, err := c.srv.stop()
		if err == nil {
			c.took("the server stops", took)
		}
		return err
	}, between(0, 2*time.Second))
	for l, ev := range guests {
		ev.mu.Lock()
		if l.goodbye == "" && !l.left && l.deaf == nil {
			ev.wrong("%s wasn't told that the deploy ended their game (%d)", l.name, l.why)
		}
		ev.mu.Unlock()
	}
}

// guestTables lists everyone listening at a table that has only guests,
// which ends with the server. A rematch that may still hold a seat for a
// member who stayed behind isn't one.
func (c *crowd) guestTables() map[*link]*evening {
	out := map[*link]*evening{}
	for _, ev := range c.openEvenings() {
		ev.mu.Lock()
		if !ev.memberBehind && !slices.ContainsFunc(ev.people, func(p *person) bool { return p.member }) {
			for _, p := range ev.people {
				if l := p.link; l != nil && l.welcome && l.deaf == nil && time.Since(l.since) > time.Second {
					out[l] = ev
				}
			}
		}
		ev.mu.Unlock()
	}
	return out
}

func (c *crowd) openEvenings() []*evening {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []*evening
	for ev := range c.evenings {
		out = append(out, ev)
	}
	return out
}

func (c *crowd) loseDatabase() {
	d := between(time.Second, 12*time.Second)
	c.Say("the database goes away for %v", d.Round(100*time.Millisecond))
	c.did("fault: database away")
	c.trouble.begin()
	c.db.cut()
	c.pause(d)
	c.db.mend()
	c.trouble.end()
}

func (c *crowd) slowDatabase() {
	d, slow := between(5*time.Second, 15*time.Second), between(20*time.Millisecond, time.Second)
	c.Say("the database takes %v longer for %v", slow.Round(time.Millisecond), d.Round(100*time.Millisecond))
	c.did("fault: slow database")
	c.trouble.begin()
	c.db.slow(slow)
	c.pause(d)
	c.db.mend()
	c.trouble.end()
}

func (c *crowd) loseWifi() {
	c.Say("everyone with a bad connection loses it")
	c.did("fault: connections lost")
	c.wifiDown.begin()
	c.wifi.cut()
	c.pause(between(0, 5*time.Second))
	c.wifi.mend()
	c.wifiDown.end()
}

func (c *crowd) slowWifi() {
	d, slow := between(5*time.Second, 15*time.Second), between(50*time.Millisecond, 1500*time.Millisecond)
	c.Say("bad connections take %v longer for %v", slow.Round(time.Millisecond), d.Round(100*time.Millisecond))
	c.did("fault: slow connections")
	c.wifiDown.begin()
	c.wifi.slow(slow)
	c.pause(d)
	c.wifi.mend()
	c.wifiDown.end()
}

// alarmed is closed when the server goes down.
func (c *crowd) alarmed() <-chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.alarm
}

// kept is a table as the database holds it.
type kept struct {
	Version int64
	Phase   string
	Members []int64
	Guests  []string
}

// replace ends the server with end, tells every judge what it left behind,
// and starts it again after a while.
func (c *crowd) replace(end func() error, after time.Duration) {
	c.replacing.Lock()
	defer c.replacing.Unlock()
	c.down.begin()
	c.mu.Lock()
	close(c.alarm)
	c.mu.Unlock()
	if err := end(); err != nil {
		c.problem(nil, "deploying: %v", err)
	}

	// Nobody can connect from here on. Once everyone has read the last of
	// what the server told them, it is known what the database must hold.
	c.gate.Lock()
	defer c.gate.Unlock()
	for start := time.Now(); c.links.Load() > 0; time.Sleep(5 * time.Millisecond) {
		if time.Since(start) > 30*time.Second {
			c.problem(nil, "%d connections are still open, 30 seconds after the server went", c.links.Load())
			break
		}
	}
	tables, err := c.stored()
	if err != nil {
		c.problem(nil, "reading the tables: %v", err)
	}
	for _, ev := range c.openEvenings() {
		ev.afterServer(tables[ev.slug])
	}

	time.Sleep(after)
	start := time.Now()
	if err := c.srv.start(); err != nil {
		c.problem(nil, "%v", err)
	}
	c.took("the server starts", time.Since(start))
	c.mu.Lock()
	c.alarm = make(chan struct{})
	c.mu.Unlock()
	c.down.end()
}

// stored reads every table from the database.
func (c *crowd) stored() (map[string]*kept, error) {
	rows, err := c.admin.Query(context.Background(), `
		SELECT t.slug, json_build_object('version', t.version, 'phase', t.phase,
			'members', (SELECT coalesce(json_agg(user_id), '[]') FROM seats WHERE table_slug = t.slug AND user_id IS NOT NULL),
			'guests', (SELECT coalesce(json_agg(guest_name), '[]') FROM seats WHERE table_slug = t.slug AND guest_name IS NOT NULL))
		FROM tables t`)
	if err != nil {
		return nil, err
	}
	out := map[string]*kept{}
	var slug string
	var data []byte
	_, err = pgx.ForEachRow(rows, []any{&slug, &data}, func() error {
		k := &kept{}
		out[slug] = k
		return json.Unmarshal(data, k)
	})
	return out, err
}

// afterServer works out what a server that is gone left of the table, which
// is nil if it left nothing.
func (ev *evening) afterServer(k *kept) {
	ev.mu.Lock()
	defer ev.mu.Unlock()
	unsaved := ev.c.trouble.since(time.Now().Add(-catchUp))
	if ev.closed != "" {
		return
	}
	defer func() {
		for _, p := range ev.people {
			p.nudge()
		}
	}()
	if k == nil {
		member := slices.ContainsFunc(ev.people, func(p *person) bool { return p.member && p.seated && !p.gone && !p.deleted && !p.sureAt.IsZero() })
		if member && ev.v > 0 && !unsaved {
			ev.wrong("a table with members was lost with the server")
		}
		ev.note("the table is lost with the server")
		ev.lost = true
		return
	}
	ev.note("the server went, leaving version %d in phase %s", k.Version, k.Phase)
	ev.judge.Restarted(k.Version, unsaved)
	ev.v = min(ev.v, k.Version)
	ev.phase, ev.drawFrom, ev.changed = k.Phase, -1, time.Now()
	if k.Phase != "finished" {
		ev.over = false // the end was never stored
	}
	for _, p := range ev.people {
		p.seated = p.seated && (slices.Contains(k.Members, p.id) || slices.Contains(k.Guests, p.name))
	}
}
