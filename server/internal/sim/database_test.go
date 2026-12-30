package sim

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/khushmeeet/nightlight/server/internal/store"
)

// database stands in for Postgres. It outlives the servers that use it,
// and can go away, answer slowly, lose the answer to a write it made, or
// see the server die at a chosen write.
type database struct {
	mu    sync.Mutex
	rows  map[string]store.TableRow
	plays map[int64]int

	down  bool
	delay time.Duration // how long each operation takes
	// loseReply has the next write made, but reported as failed.
	loseReply bool
	// dieIn counts down the writes until the server dies, 0 for never:
	// before the write that reaches it is made, or after with dieAfter.
	dieIn    int
	dieAfter bool

	// asked counts the operations begun at one instant.
	asked   int
	instant time.Time

	busy     int // operations under way
	failures int // operations that failed
	died     int // servers that died at a write
}

var (
	errDown = errors.New("the database is down")
	errDead = errors.New("the server is dead")
	errLost = errors.New("the connection to the database was lost")
)

func newDatabase() *database {
	return &database{rows: map[string]store.TableRow{}, plays: map[int64]int{}}
}

// heal ends whatever trouble the database was in.
func (d *database) heal() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.down, d.delay, d.loseReply, d.dieIn = false, 0, false, 0
}

func (d *database) set(change func(*database)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	change(d)
}

// trouble is how many operations have gone wrong so far.
func (d *database) trouble() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.failures
}

func (d *database) isBusy() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.busy > 0
}

func (d *database) row(slug string) (store.TableRow, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	r, ok := d.rows[slug]
	return r, ok
}

func (d *database) played(user int64) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.plays[user]
}

// dbConn is one server's connection to the database: a table.Store that
// stops working for good when the server dies.
type dbConn struct {
	*database
	srv *server
}

// do runs one operation. fn runs with the database locked.
func (c dbConn) do(ctx context.Context, write bool, fn func() error) error {
	d := c.database
	d.mu.Lock()
	defer d.mu.Unlock()
	if c.srv.isDead() {
		return errDead
	}
	// A table that tries again without a pause would hold time still for
	// ever. A panic stops it, and is logged as an error for all to see.
	if now := time.Now(); !now.Equal(d.instant) {
		d.asked, d.instant = 0, now
	}
	if d.asked++; d.asked > 1000 {
		d.asked = 0
		panic("the database was asked a thousand things at once")
	}
	if d.delay > 0 {
		d.busy++
		wait := d.delay
		d.mu.Unlock()
		timer := time.NewTimer(wait)
		var err error
		select {
		case <-timer.C:
		case <-ctx.Done():
			err = ctx.Err()
		}
		timer.Stop()
		d.mu.Lock()
		d.busy--
		if c.srv.isDead() {
			return errDead
		}
		if err != nil {
			d.failures++
			return err
		}
	}
	if d.down {
		d.failures++
		return errDown
	}
	if write && d.dieIn > 0 {
		if d.dieIn--; d.dieIn == 0 {
			if d.dieAfter {
				fn()
			}
			d.died++
			c.srv.die()
			return errDead
		}
	}
	err := fn()
	if write && d.loseReply {
		d.loseReply = false
		d.failures++
		return errLost
	}
	return err
}

func (c dbConn) SaveTable(ctx context.Context, t store.TableRow) error {
	// The row points into the live table; a database keeps a copy.
	t.Seats = slices.Clone(t.Seats)
	for i, s := range t.Seats {
		if s.UserID != nil {
			t.Seats[i].UserID = new(*s.UserID)
		}
	}
	return c.do(ctx, true, func() error {
		c.count(c.rows[t.Slug], t)
		c.rows[t.Slug] = t
		return nil
	})
}

// count counts plays as the database does when a table is saved over was.
func (d *database) count(was, is store.TableRow) {
	add := func(row store.TableRow, n int) {
		for _, s := range row.Seats {
			if s.UserID != nil {
				d.plays[*s.UserID] += n
			}
		}
	}
	if was.Phase == "finished" && is.Phase != "finished" {
		add(was, -1)
	}
	if was.Phase != "finished" && is.Phase == "finished" {
		add(is, 1)
	}
}

func (c dbConn) SaveTableState(ctx context.Context, slug, phase string, version int64, state json.RawMessage, expiresAt *time.Time) error {
	return c.do(ctx, true, func() error {
		row, ok := c.rows[slug]
		if !ok {
			return store.ErrNotFound
		}
		row.Phase, row.Version, row.State, row.ExpiresAt = phase, version, state, expiresAt
		c.rows[slug] = row
		return nil
	})
}

func (c dbConn) TableState(ctx context.Context, slug string) (state json.RawMessage, err error) {
	err = c.do(ctx, false, func() error {
		row, ok := c.rows[slug]
		if !ok {
			return store.ErrNotFound
		}
		state = row.State
		return nil
	})
	return state, err
}

func (c dbConn) TableExists(ctx context.Context, slug string) (ok bool, err error) {
	err = c.do(ctx, false, func() error {
		_, ok = c.rows[slug]
		return nil
	})
	return ok, err
}

func (c dbConn) DeleteTable(ctx context.Context, slug string) error {
	return c.do(ctx, true, func() error {
		delete(c.rows, slug)
		return nil
	})
}

func (c dbConn) UserTables(ctx context.Context, user int64) (out []string, err error) {
	err = c.do(ctx, false, func() error {
		for _, slug := range slices.Sorted(maps.Keys(c.rows)) {
			if slices.ContainsFunc(c.rows[slug].Seats, func(s store.SeatRow) bool { return s.UserID != nil && *s.UserID == user }) {
				out = append(out, slug)
			}
		}
		return nil
	})
	return out, err
}
