package table

import (
	"cmp"
	"context"
	crand "crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math/rand/v2"
	"runtime/debug"
	"slices"
	"sync"
	"time"

	"github.com/khushmeeet/nightlight/server/internal/auth"
	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/store"
)

// GuestTokenTTL is how long a guest token lasts. It names one table, so in
// practice it stops being useful when that table's game ends.
const GuestTokenTTL = 48 * time.Hour

// Registry finds, starts, reloads and removes tables. Its map is the only
// structure tables share.
type Registry struct {
	catalogue *game.Catalogue
	signer    *auth.Signer
	store     Store
	presence  Presence
	audit     func(Position)
	seed      func() [32]byte
	log       *slog.Logger

	mu      sync.Mutex
	tables  map[string]*Table
	loading map[string]chan struct{} // slugs being loaded from the store
	panics  map[string]int           // how often each stored table has panicked
	closing bool
	running sync.WaitGroup
	// writers are the connections still sending what their table gave
	// them, which Shutdown lets finish: the last of it, such as that a
	// guest's table is lost, must go out before the process exits.
	writers sync.WaitGroup
}

// Presence hears when members connect to a table and leave it, so their
// friends can see what they are playing. *presence.Hub implements it.
type Presence interface {
	Connected(userID int64, slug, game string)
	Disconnected(userID int64, slug string)
}

// Options are the parts of a registry that may be left out.
type Options struct {
	Store    Store    // keeps member tables; without one, tables live in memory only
	Presence Presence // told about member connections, if set
	Log      *slog.Logger
	// Audit, if set, is shown each table's game after every change, on the
	// table's goroutine. A judge watches games through it (package judge).
	// It must not change the game.
	Audit func(Position)
	// Seed gives the seeds for each new table: one for its name, one for its
	// dice and cards. Without one they come from the system, and can't be
	// guessed; a simulation sets it so that a run can be played again.
	Seed func() [32]byte
}

// Position is a table's game as Options.Audit sees it.
type Position struct {
	Slug  string
	V     int64
	Phase Phase
	Seats int
	Game  game.Game
	// Engine is the game's rules.
	Engine game.Engine
}

// NewRegistry returns an empty registry.
func NewRegistry(catalogue *game.Catalogue, signer *auth.Signer, opts Options) *Registry {
	if opts.Seed == nil {
		opts.Seed = randomSeed
	}
	return &Registry{
		catalogue: catalogue,
		signer:    signer,
		store:     opts.Store,
		presence:  opts.Presence,
		audit:     opts.Audit,
		seed:      opts.Seed,
		log:       cmp.Or(opts.Log, slog.New(slog.DiscardHandler)),
		tables:    make(map[string]*Table),
		loading:   make(map[string]chan struct{}),
		panics:    make(map[string]int),
	}
}

// randomSeed is a seed nobody can guess.
func randomSeed() (seed [32]byte) {
	crand.Read(seed[:])
	return seed
}

// Create opens a table for gameID with host seated at hostSeat (-1 for
// the first seat).
func (r *Registry) Create(ctx context.Context, host Player, gameID string, setup Setup, hostSeat int) (*Table, error) {
	engine, ok := r.catalogue.Lookup(gameID)
	if !ok {
		return nil, invalidf("There is no game called %q.", gameID)
	}
	setup, err := setup.normalize(engine.Info(), host)
	if err != nil {
		return nil, err
	}
	if hostSeat < 0 {
		hostSeat = 0
	}
	if hostSeat >= setup.Players {
		return nil, invalidf("There is no seat %d.", hostSeat+1)
	}
	return r.open(ctx, engine, setup, host, func(t *Table) {
		t.seats[hostSeat] = seat{player: host, taken: true, ready: true, joinedAt: time.Now()}
	})
}

// createRematch opens a table like from's, with players already seated.
// It runs on from's goroutine.
func (r *Registry) createRematch(from *Table, host Player, players []*Player) (*Table, error) {
	ctx, cancel := context.WithTimeout(context.Background(), saveTimeout)
	defer cancel()
	return r.open(ctx, from.engine, from.setup, host, func(t *Table) {
		for i, p := range players {
			if p != nil {
				t.seats[i] = seat{player: *p, taken: true, ready: p.Is(host), joinedAt: time.Now()}
			}
		}
	})
}

// open registers a new table under a fresh slug and starts it. seat fills
// in the first seats. A member table is saved before anyone can see it,
// so invites, which point at its row, can be sent straight away.
func (r *Registry) open(ctx context.Context, engine game.Engine, setup Setup, host Player, seat func(*Table)) (*Table, error) {
	slug, err := r.freeSlug(ctx)
	if err != nil {
		return nil, err
	}
	t := newTable(r, slug, engine, setup, host)
	seat(t)
	if err := t.save(true); err != nil {
		return nil, err
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closing {
		return nil, ErrClosing // a stored lobby stays, and expires
	}
	r.tables[slug] = t
	r.running.Go(t.run)
	return t, nil
}

// freeSlug picks a slug no running or sleeping table uses.
func (r *Registry) freeSlug(ctx context.Context) (string, error) {
	for {
		slug := newSlug(r.seed())
		r.mu.Lock()
		inUse := r.tables[slug] != nil || r.loading[slug] != nil
		r.mu.Unlock()
		if !inUse && r.store != nil {
			var err error
			if inUse, err = r.store.TableExists(ctx, slug); err != nil {
				return "", err
			}
		}
		if !inUse {
			return slug, nil
		}
	}
}

// Get returns the table with the given slug, waking it from the store if
// it is asleep.
func (r *Registry) Get(ctx context.Context, slug string) (*Table, error) {
	for {
		r.mu.Lock()
		if t := r.tables[slug]; t != nil {
			r.mu.Unlock()
			return t, nil
		}
		if r.store == nil {
			r.mu.Unlock()
			return nil, ErrNotFound
		}
		if r.closing {
			// It may be saved, to be loaded after the restart.
			r.mu.Unlock()
			return nil, ErrClosing
		}
		if wait := r.loading[slug]; wait != nil {
			// Someone else is loading it; wait and look again.
			r.mu.Unlock()
			select {
			case <-wait:
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		done := make(chan struct{})
		r.loading[slug] = done
		r.mu.Unlock()

		t, err := r.load(ctx, slug)

		r.mu.Lock()
		delete(r.loading, slug)
		close(done)
		if err == nil && r.closing {
			// The server began to stop meanwhile. Shutdown has already
			// listed the tables to stop, and would wait in vain for this
			// one, so it stays in the store until after the restart.
			t, err = nil, ErrClosing
		}
		if err == nil {
			r.tables[slug] = t
			r.running.Go(t.run)
		}
		r.mu.Unlock()
		return t, err
	}
}

// load rebuilds a table from the store. A game that panics as it is loaded
// is an error like any other, so that Get can let the next request try.
func (r *Registry) load(ctx context.Context, slug string) (t *Table, err error) {
	defer func() {
		if v := recover(); v != nil {
			t, err = nil, fmt.Errorf("table %s: panic: %v\n%s", slug, v, debug.Stack())
		}
	}()
	data, err := r.store.TableState(ctx, slug)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var head struct {
		Game  string `json:"game"`
		Setup Setup  `json:"setup"`
		Host  Player `json:"host"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, fmt.Errorf("table %s: %w", slug, err)
	}
	engine, ok := r.catalogue.Lookup(head.Game)
	if !ok {
		return nil, fmt.Errorf("table %s: unknown game %q", slug, head.Game)
	}
	t = newTable(r, slug, engine, head.Setup, head.Host)
	if err := t.restore(data); err != nil {
		return nil, fmt.Errorf("table %s: %w", slug, err)
	}
	t.resume()
	t.audit()
	return t, nil
}

// Running is how many tables are in memory: every table but those asleep.
func (r *Registry) Running() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.tables)
}

func (r *Registry) isClosing() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.closing
}

func (r *Registry) remove(t *Table) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.tables[t.slug] == t {
		delete(r.tables, t.slug)
	}
	if !t.asleep {
		delete(r.panics, t.slug)
	}
}

// panicked counts a stored table's panic and returns how many it has had.
func (r *Registry) panicked(slug string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.panics[slug]++
	return r.panics[slug]
}

// Seated reports whether p has a seat at a table that is running. The
// database may not know yet, if it was away when they sat down. False says
// nothing about a table that is asleep.
func (r *Registry) Seated(ctx context.Context, slug string, p Player) bool {
	r.mu.Lock()
	t := r.tables[slug]
	r.mu.Unlock()
	if t == nil {
		return false
	}
	seated, err := do(ctx, t, func() (bool, error) { return t.seatOf(p) >= 0, nil })
	return err == nil && seated
}

// playerSlugs lists the tables where p may have a seat, sorted: those in
// memory that must be asked, and those where the store says p sits. The
// store knows all of a member's tables but the ones whose seats it has yet
// to hear of; guests' tables are only in memory.
func (r *Registry) playerSlugs(ctx context.Context, p Player) (all, stored []string, err error) {
	inStore := p.IsMember() && r.store != nil
	// Memory first: a table that saves its seats meanwhile is then in the
	// store's answer.
	r.mu.Lock()
	for slug, t := range r.tables {
		if !inStore || t.seatsBehind.Load() {
			all = append(all, slug)
		}
	}
	r.mu.Unlock()
	if inStore {
		if stored, err = r.store.UserTables(ctx, p.UserID); err != nil {
			return nil, nil, err
		}
		all = append(all, stored...)
	}
	slices.Sort(all)
	return slices.Compact(all), stored, nil
}

// PlayerTables summarises the tables where p has a seat, for the Your
// games list. Sleeping slow games are woken to answer.
func (r *Registry) PlayerTables(ctx context.Context, p Player) ([]Summary, error) {
	slugs, _, err := r.playerSlugs(ctx, p)
	if err != nil {
		return nil, err
	}
	out := []Summary{}
	for _, slug := range slugs {
		t, err := r.Get(ctx, slug)
		if err != nil {
			continue // ended meanwhile
		}
		s, err := t.Summary(ctx, p)
		if err == nil && s.YourSeat != nil && s.Phase != PhaseClosed {
			out = append(out, s)
		}
	}
	return out, nil
}

// RemoveMember takes a member who is deleting their account out of every
// table: they leave lobbies and resign running games. It fails if a table
// that named them couldn't be saved without them. Call it again then, and
// only delete the account once it succeeds.
func (r *Registry) RemoveMember(ctx context.Context, userID int64) error {
	p := Player{UserID: userID}
	slugs, stored, err := r.playerSlugs(ctx, p)
	if err != nil {
		return err
	}
	for _, slug := range slugs {
		t, err := r.Get(ctx, slug)
		if errors.Is(err, ErrNotFound) {
			continue // ended meanwhile
		}
		if err != nil {
			return err
		}
		err = t.call(ctx, func() error {
			t.removeMember(userID)
			if t.phase != PhaseClosed && t.seatsBehind.Load() && slices.Contains(stored, slug) {
				return t.save(true) // the store still has them there
			}
			return nil
		})
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	return nil
}

// Shutdown stops accepting tables and stops the running ones: member
// tables save and sleep, to be reloaded when players reconnect after the
// restart; guest-only tables close. It waits for the goroutines until ctx
// expires.
func (r *Registry) Shutdown(ctx context.Context) error {
	r.mu.Lock()
	r.closing = true
	tables := slices.Collect(maps.Values(r.tables))
	r.mu.Unlock()

	for _, t := range tables {
		t.post(func() {
			if r.store == nil || !t.hasMember() {
				t.close("restarting")
				return
			}
			// The time players have spent on their move so far is theirs
			// to keep paying for: charge it now, since the clocks start
			// again from the reload and the time the server is down is
			// charged to nobody.
			t.chargeClocks(time.Now())
			// Every announced move is saved already, so if this save
			// fails the last one stands.
			if err := t.save(true); err != nil {
				t.log.Error("save table at shutdown", "err", err)
			}
			t.stop()
		})
	}
	// The tables stop first, which gives each connection its last
	// messages; then the connections send them.
	for _, wg := range []*sync.WaitGroup{&r.running, &r.writers} {
		done := make(chan struct{})
		go func() {
			wg.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// startWriter runs c's writer. Shutdown waits for the writers started
// before it, until their queues are sent.
func (r *Registry) startWriter(c *client, readerDone <-chan struct{}) {
	r.mu.Lock()
	// Once Shutdown has begun it may be waiting, and a WaitGroup can't
	// grow from zero then. A connection that late is closed with its
	// table anyway.
	tracked := !r.closing
	if tracked {
		r.writers.Add(1)
	}
	r.mu.Unlock()
	sent := func() {}
	if tracked {
		sent = sync.OnceFunc(r.writers.Done)
	}
	go c.writeLoop(readerDone, sent)
}

// newSlug returns a readable table name such as rosy-wren-512. About four
// million names keep the slugs of running tables hard to guess.
func newSlug(seed [32]byte) string {
	rng := rand.New(rand.NewChaCha8(seed))
	return fmt.Sprintf("%s-%s-%d",
		slugAdjectives[rng.IntN(len(slugAdjectives))],
		slugNouns[rng.IntN(len(slugNouns))],
		10+rng.IntN(990))
}

var slugAdjectives = []string{
	"amber", "ashen", "autumn", "bold", "brave", "bright", "brisk", "calm",
	"clever", "cosy", "crisp", "dapper", "dawn", "deep", "dusky", "early",
	"eager", "fair", "fancy", "fern", "fleet", "fond", "gentle", "glad",
	"golden", "grand", "hazel", "honey", "hushed", "ivory", "jolly", "keen",
	"kind", "lively", "lucky", "lunar", "mellow", "merry", "misty", "noble",
	"olive", "pale", "plucky", "polar", "proud", "quick", "quiet", "rapid",
	"rosy", "ruby", "rustic", "sandy", "silent", "silver", "sleepy", "snowy",
	"spry", "starry", "steady", "sunny", "swift", "tawny", "witty", "young",
}

var slugNouns = []string{
	"badger", "bear", "beetle", "bison", "crane", "cricket", "crow", "deer",
	"dove", "eagle", "egret", "falcon", "finch", "fox", "gecko", "goose",
	"hare", "hawk", "heron", "ibis", "jay", "kestrel", "kite", "lark",
	"lemur", "lynx", "magpie", "marten", "mink", "mole", "moose", "moth",
	"newt", "otter", "owl", "panda", "petrel", "pike", "plover", "puffin",
	"quail", "raven", "robin", "salmon", "seal", "shrew", "skylark", "sparrow",
	"stoat", "stork", "swan", "swift", "tern", "thrush", "toad", "trout",
	"vole", "walrus", "weasel", "whale", "wolf", "wombat", "wren", "yak",
}
