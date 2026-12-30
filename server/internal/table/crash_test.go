package table

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"testing"
	"testing/synctest"
	"time"

	"github.com/khushmeeet/nightlight/server/internal/auth"
	"github.com/khushmeeet/nightlight/server/internal/game"
)

// Bugs in a game's rules, and requests that cross with a shutdown.

// shaky is Count to Ten with bugs in it, for the tests of what a panic in
// the rules does: a move that adds 2 panics once the total has reached 2,
// and a game that has been counted to 7 can't be shown or loaded.
type shaky struct{ countTo }

type shakyGame struct{ *countGame }

func (shaky) Info() game.Info {
	i := countTo{}.Info()
	i.ID, i.Name = "shaky", "Count to Ten, with bugs"
	return i
}

func (shaky) New(n int, opts game.Options, rng *rand.Rand) (game.Game, error) {
	g, err := countTo{}.New(n, opts, rng)
	return shakyGame{g.(*countGame)}, err
}

func (shaky) Load(data []byte) (game.Game, error) {
	g := shakyGame{new(countGame)}
	if err := json.Unmarshal(data, g.countGame); err != nil {
		return nil, err
	}
	g.crack()
	return g, nil
}

func (g shakyGame) crack() {
	if g.Total == 7 {
		panic("shaky: seven")
	}
}

func (g shakyGame) View(seat int) any {
	g.crack()
	return g.countGame.View(seat)
}

func (g shakyGame) Apply(seat int, move string, rng *rand.Rand) error {
	if move == "2" && g.Total >= 2 {
		g.Total += 50 // half done when it goes wrong
		panic("shaky: two too many")
	}
	return g.countGame.Apply(seat, move, rng)
}

func shakyRegistry(t *testing.T, st Store) *Registry {
	t.Helper()
	r := NewRegistry(game.NewCatalogue(shaky{}, countTo{}), auth.NewSigner([]byte("0123456789abcdef0123456789abcdef")), Options{Store: st})
	t.Cleanup(func() { r.Shutdown(context.Background()) })
	return r
}

// TestPanicStaysAtItsTable checks that a bug in one game's rules ends that
// table and nothing else: the guests at it, whose game can't be loaded
// again, are told, and a game at another table plays on.
func TestPanicStaysAtItsTable(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := shakyRegistry(t, nil)
		tb, a, b, st := startTwo(t, r, "shaky", Setup{})
		other, oa, ob, ost := startTwo(t, r, "count", Setup{})

		a.move(st.V, "2")
		a.expect("ack")
		b.move(st.V+1, "2")
		for _, p := range []*player{a, b} {
			if m := p.expect("closed"); m.Reason != "crashed" {
				t.Fatalf("%s is told %q", p.c.player.Name, m.Reason)
			}
		}
		if _, err := r.Get(t.Context(), tb.Slug()); !errors.Is(err, ErrNotFound) {
			t.Fatalf("the broken table: %v, want ErrNotFound", err)
		}
		if _, err := tb.Summary(t.Context(), ann); !errors.Is(err, ErrNotFound) {
			t.Fatalf("a request to the broken table: %v, want ErrNotFound", err)
		}

		oa.move(ost.V, "2")
		oa.expect("ack")
		if s := ob.latest("state"); s.V != ost.V+1 {
			t.Fatalf("the other table is at version %d", s.V)
		}
		if _, err := other.Summary(t.Context(), ann); err != nil {
			t.Fatal(err)
		}
	})
}

// TestMemberGameSurvivesAPanic checks that a member's game goes back to
// its last saved move after a panic, as it does after a restart, and can
// be played on another way.
func TestMemberGameSurvivesAPanic(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := shakyRegistry(t, newMemStore())
		tb, c, d, st := startMembers(t, r, "shaky", Setup{})
		c.move(st.V, "2")
		c.expect("ack")
		d.move(st.V+1, "2")
		for _, p := range []*player{c, d} {
			p.expectNone("closed") // so their apps reconnect
			if !p.c.closed {
				t.Fatalf("%s's connection should have ended", p.c.player.Name)
			}
		}

		woken, err := r.Get(t.Context(), tb.Slug())
		if err != nil {
			t.Fatal(err)
		}
		c, d = connect(t, woken, cat), connect(t, woken, dan)
		if s := d.expect("state"); s.V != st.V+1 || string(s.View) != `{"Total":2,"Turn":1,"Players":2,"Winner":-1}` {
			t.Fatalf("the game came back as v%d %s", s.V, s.View)
		}
		d.move(st.V+1, "1")
		d.expect("ack")
	})
}

// TestTableThatKeepsPanickingIsClosed checks that a game that can't be
// played on isn't reloaded for ever: after a few panics its table is
// closed for good and its players are told.
func TestTableThatKeepsPanickingIsClosed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := newMemStore()
		r := shakyRegistry(t, store)
		tb, c, _, st := startMembers(t, r, "shaky", Setup{})
		c.move(st.V, "2")
		c.expect("ack")
		for try := 1; ; try++ {
			if try > maxPanics {
				t.Fatalf("still going after %d panics", try)
			}
			woken, err := r.Get(t.Context(), tb.Slug())
			if err != nil {
				t.Fatal(err)
			}
			d := connect(t, woken, dan)
			d.move(st.V+1, "2")
			d.drain()
			if !d.c.closed {
				t.Fatal("the connection should have ended")
			}
			if try == maxPanics {
				if m := d.expect("closed"); m.Reason != "crashed" {
					t.Fatalf("closed: %q", m.Reason)
				}
				break
			}
			d.expectNone("closed")
		}
		if _, ok := store.row(tb.Slug()); ok {
			t.Fatal("the closed table is still stored")
		}
		if n := len(r.panics); n != 0 {
			t.Fatalf("%d closed tables' panics are still counted", n)
		}
	})
}

// TestPanicWhileLoading checks a stored game that can't be loaded: each
// request for it fails, rather than wait for ever on the one before.
func TestPanicWhileLoading(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := newMemStore()
		r := shakyRegistry(t, store)
		tb, _, _, _ := startMembers(t, r, "shaky", Setup{})
		r.Shutdown(t.Context())
		row, _ := store.row(tb.Slug())
		var snap snapshot
		if err := json.Unmarshal(row.State, &snap); err != nil {
			t.Fatal(err)
		}
		snap.State = json.RawMessage(`{"Total":7,"Turn":0,"Players":2,"Winner":-1}`)
		data, _ := json.Marshal(snap)
		store.SaveTableState(t.Context(), tb.Slug(), row.Phase, row.Version, data, nil)

		r = shakyRegistry(t, store)
		for range 2 {
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			_, err := r.Get(ctx, tb.Slug())
			cancel()
			if err == nil || errors.Is(err, ErrNotFound) || errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("loading a broken game: %v", err)
			}
		}
	})
}

// slowStore holds up loading a table until released, as a busy database
// does.
type slowStore struct {
	*memStore
	loading, release chan struct{}
}

func (s slowStore) TableState(ctx context.Context, slug string) (json.RawMessage, error) {
	close(s.loading)
	<-s.release
	return s.memStore.TableState(ctx, slug)
}

// TestShutdownWhileATableLoads checks a player who comes back to a stored
// game just as the server stops: the table isn't started once the server
// is stopping, which would hold the shutdown up until its deadline, and
// the player is sent back to try again.
func TestShutdownWhileATableLoads(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		tb, _, _, _ := startMembers(t, r, "four-in-a-row", Setup{})
		r.Shutdown(t.Context())

		slow := slowStore{st, make(chan struct{}), make(chan struct{})}
		r = NewRegistry(r.catalogue, r.signer, Options{Store: slow})
		got := make(chan error, 1)
		go func() {
			_, err := r.Get(context.Background(), tb.Slug())
			got <- err
		}()
		<-slow.loading
		if err := r.Shutdown(t.Context()); err != nil {
			t.Fatal(err)
		}
		close(slow.release)
		if err := <-got; !errors.Is(err, ErrClosing) {
			t.Fatalf("a table that loaded after the shutdown: %v, want ErrClosing", err)
		}
		if n := len(r.tables); n != 0 {
			t.Fatalf("%d tables are running after the shutdown", n)
		}
	})
}
