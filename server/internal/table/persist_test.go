package table

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/khushmeeet/nightlight/server/internal/auth"
	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/game/fourinarow"
	"github.com/khushmeeet/nightlight/server/internal/store"
)

// memStore is an in-memory Store that can be told to fail, as if the
// database had gone away: then every call fails.
type memStore struct {
	mu    sync.Mutex
	rows  map[string]store.TableRow
	plays map[int64]int
	fail  bool
	lose  bool   // make the next save, but report that it failed
	saved func() // called after each save, if set
	blind bool   // fail to load tables
	full  bool   // fail to save tables, but go on reading them
}

var errDown = errors.New("database is down")

func newMemStore() *memStore {
	return &memStore{rows: make(map[string]store.TableRow), plays: make(map[int64]int)}
}

// clone copies what is stored, as a server that crashed now would leave
// it.
func (m *memStore) clone() *memStore {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := newMemStore()
	maps.Copy(c.rows, m.rows)
	maps.Copy(c.plays, m.plays)
	return c
}

// onSave has fn called after each save that succeeds.
func (m *memStore) onSave(fn func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.saved = fn
}

func (m *memStore) noteSave() {
	m.mu.Lock()
	fn := m.saved
	m.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func (m *memStore) loseNext() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lose = true
}

func (m *memStore) setFull(full bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.full = full
}

func (m *memStore) SaveTable(_ context.Context, t store.TableRow) (err error) {
	defer func() {
		if err == nil {
			m.noteSave()
		}
	}()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail || m.full {
		return errDown
	}
	// The row points into the live table; a database keeps a copy.
	t.Seats = slices.Clone(t.Seats)
	for i, s := range t.Seats {
		if s.UserID != nil {
			t.Seats[i].UserID = new(*s.UserID)
		}
	}
	countPlays(m.plays, m.rows[t.Slug], t)
	m.rows[t.Slug] = t
	if m.lose {
		m.lose = false
		return errDown
	}
	return nil
}

func (m *memStore) SaveTableState(_ context.Context, slug, phase string, version int64, state json.RawMessage, expiresAt *time.Time) (err error) {
	defer func() {
		if err == nil {
			m.noteSave()
		}
	}()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail || m.full {
		return errDown
	}
	row, ok := m.rows[slug]
	if !ok {
		return store.ErrNotFound
	}
	row.Phase, row.Version, row.State, row.ExpiresAt = phase, version, state, expiresAt
	m.rows[slug] = row
	if m.lose {
		m.lose = false
		return errDown
	}
	return nil
}

func (m *memStore) TableState(_ context.Context, slug string) (json.RawMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail || m.blind {
		return nil, errDown
	}
	row, ok := m.rows[slug]
	if !ok {
		return nil, store.ErrNotFound
	}
	return row.State, nil
}

func (m *memStore) TableExists(_ context.Context, slug string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail {
		return false, errDown
	}
	_, ok := m.rows[slug]
	return ok, nil
}

func (m *memStore) DeleteTable(_ context.Context, slug string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail {
		return errDown
	}
	delete(m.rows, slug)
	return nil
}

func (m *memStore) UserTables(_ context.Context, userID int64) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail {
		return nil, errDown
	}
	var out []string
	for _, slug := range slices.Sorted(maps.Keys(m.rows)) {
		for _, s := range m.rows[slug].Seats {
			if s.UserID != nil && *s.UserID == userID {
				out = append(out, slug)
			}
		}
	}
	return out, nil
}

// countPlays counts plays as the database does when a table is saved.
func countPlays(plays map[int64]int, was, is store.TableRow) {
	count := func(row store.TableRow, n int) {
		for _, s := range row.Seats {
			if s.UserID != nil {
				plays[*s.UserID] += n
			}
		}
	}
	const finished = string(PhaseFinished)
	if was.Phase == finished && is.Phase != finished {
		count(was, -1)
	}
	if was.Phase != finished && is.Phase == finished {
		count(is, 1)
	}
}

func (m *memStore) row(slug string) (store.TableRow, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	row, ok := m.rows[slug]
	return row, ok
}

func (m *memStore) played(userID int64) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.plays[userID]
}

func (m *memStore) setFail(fail bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.fail = fail
}

var dan = Player{UserID: 4, Name: "Dan", Handle: "dan"}

func newStoredRegistry(t *testing.T, st *memStore) *Registry {
	t.Helper()
	cat := game.NewCatalogue(fourinarow.Engine{}, countTo{}, pickTwo{}, pickQuietly{}, countOn{}, countScore{})
	r := NewRegistry(cat, auth.NewSigner([]byte("0123456789abcdef0123456789abcdef")), Options{Store: st})
	t.Cleanup(func() { r.Shutdown(context.Background()) })
	return r
}

// startMembers opens a table of gameID for cat (host, seat 0) and dan,
// both members and connected, and starts it.
func startMembers(t *testing.T, r *Registry, gameID string, setup Setup) (*Table, *player, *player, msg) {
	t.Helper()
	tb, err := r.Create(t.Context(), cat, gameID, setup, -1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tb.Join(t.Context(), dan, -1); err != nil {
		t.Fatal(err)
	}
	c, d := connect(t, tb, cat), connect(t, tb, dan)
	d.send(inMsg{Type: msgReady})
	c.send(inMsg{Type: msgStart})
	st := c.expect("state")
	d.expect("state")
	return tb, c, d, st
}

func TestMemberTablesAreSaved(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)

		// Guests leave nothing behind.
		guests, _ := r.Create(t.Context(), ann, "four-in-a-row", Setup{}, -1)
		guests.Join(t.Context(), bob, -1)
		synctest.Wait()
		if _, ok := st.row(guests.Slug()); ok {
			t.Fatal("a guest-only table must not be stored")
		}

		tb, c, _, first := startMembers(t, r, "four-in-a-row", Setup{})
		c.move(first.V, "3")
		c.expect("ack")
		row, ok := st.row(tb.Slug())
		if !ok || row.Phase != "playing" || row.Version != first.V+1 || len(row.Seats) != 2 || *row.HostID != cat.UserID {
			t.Fatalf("stored row %+v", row)
		}
		var snap snapshot
		if err := json.Unmarshal(row.State, &snap); err != nil || snap.LastMove.Move != "3" {
			t.Fatalf("snapshot %+v, %v", snap, err)
		}
	})
}

func TestUnsavedMoveIsRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		_, c, d, first := startMembers(t, newStoredRegistry(t, st), "four-in-a-row", Setup{Clock: &Clock{Initial: 60}})
		d.drain()
		d.queued = nil

		st.setFail(true)
		time.Sleep(5 * time.Second)
		c.move(first.V, "3")
		if rj := c.expect("reject"); rj.Reason != "save_failed" || rj.V != first.V {
			t.Fatalf("reject %+v", rj)
		}
		d.expectNone("state") // nobody hears of a move that wasn't saved

		st.setFail(false)
		c.move(first.V, "3")
		c.expect("ack")
		s := d.expect("state")
		var view struct{ Cells [6][7]int }
		json.Unmarshal(s.View, &view)
		if s.V != first.V+1 || view.Cells[0][3] != 1 || view.Cells[1][3] != 0 {
			t.Fatalf("the refused move should have left no trace: v%d %v", s.V, view.Cells)
		}
		if left := s.Clock.Left[0]; left != 55_000 {
			t.Fatalf("clock should show only the time used: %d", left)
		}
	})
}

func TestSlowGameSleepsAndWakes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		tb, c, d, first := startMembers(t, r, "four-in-a-row", Setup{Pace: PaceSlow})
		c.move(first.V, "2")
		c.expect("ack")
		c.disconnect()
		d.disconnect()

		time.Sleep(sleepAfter + time.Second)
		r.mu.Lock()
		awake := r.tables[tb.Slug()] != nil
		r.mu.Unlock()
		if awake {
			t.Fatal("an idle slow game should go to sleep")
		}
		if _, ok := st.row(tb.Slug()); !ok {
			t.Fatal("a sleeping game keeps its row")
		}

		woken, err := r.Get(t.Context(), tb.Slug())
		if err != nil {
			t.Fatal(err)
		}
		d2 := connect(t, woken, dan)
		s := d2.expect("state")
		if s.V != first.V+1 || !slices.Equal(s.ToMove, []int{1}) || len(s.Legal) != 7 {
			t.Fatalf("woken state %+v", s)
		}
		d2.move(s.V, "4")
		d2.expect("ack")
	})
}

func TestMemberGamesSurviveRestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		tb, c, _, first := startMembers(t, r, "four-in-a-row", Setup{})
		c.move(first.V, "3")
		c.expect("ack")

		guests, _ := r.Create(t.Context(), ann, "four-in-a-row", Setup{}, -1)
		a := connect(t, guests, ann)

		if err := r.Shutdown(t.Context()); err != nil {
			t.Fatal(err)
		}
		if m := a.latest("closed"); m.Reason != "restarting" {
			t.Fatalf("guest table: %+v", m)
		}
		c.drain()
		for _, m := range c.queued {
			if m.Type == "closed" {
				t.Fatal("member tables reconnect after a restart; they must not be closed")
			}
		}

		r2 := newStoredRegistry(t, st)
		woken, err := r2.Get(t.Context(), tb.Slug())
		if err != nil {
			t.Fatal(err)
		}
		c2 := connect(t, woken, cat)
		if s := c2.expect("state"); s.V != first.V+1 || !slices.Equal(s.ToMove, []int{1}) {
			t.Fatalf("restored state %+v", s)
		}
		if _, err := r2.Get(t.Context(), guests.Slug()); !errors.Is(err, ErrNotFound) {
			t.Fatal("guest tables do not survive a restart")
		}

		// Dan has not come back: Dan's grace period started with the reload,
		// and when it ends Dan has left the game.
		time.Sleep(gracePeriod + time.Second)
		if over := c2.latest("game-over"); over.Result.Reason != "left" || !slices.Equal(over.Result.Winners, []int{0}) {
			t.Fatalf("after the grace period: %+v", over.Result)
		}
	})
}

func TestLobbySurvivesRestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		// Dan sits after an empty seat, which must not end the saved seats.
		tb, _ := r.Create(t.Context(), cat, "count", Setup{Players: 3}, -1)
		tb.Join(t.Context(), dan, 2)
		r.Shutdown(t.Context())

		// Dan's tables are found through the saved seats, before the table
		// is loaded.
		r2 := newStoredRegistry(t, st)
		if sums, err := r2.PlayerTables(t.Context(), dan); err != nil || len(sums) != 1 || sums[0].Slug != tb.Slug() {
			t.Fatalf("Dan's tables after the restart: %+v, %v", sums, err)
		}
		woken, err := r2.Get(t.Context(), tb.Slug())
		if err != nil {
			t.Fatal(err)
		}
		sum, _ := woken.Summary(t.Context(), dan)
		if sum.Phase != PhaseLobby || sum.OpenSeats != 1 || sum.YourSeat == nil || *sum.YourSeat != 2 {
			t.Fatalf("restored lobby %+v", sum)
		}
	})
}

func TestFinishedGameSurvivesRestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		tb, c, d, _ := startMembers(t, r, "four-in-a-row", Setup{})
		d.send(inMsg{Type: msgResign})
		c.expect("game-over")
		time.Sleep(rematchWindow - time.Minute)
		r.Shutdown(t.Context())
		time.Sleep(time.Hour) // the server was down a while

		// The rematch window restarts with the server rather than closing
		// the table the moment it loads.
		r2 := newStoredRegistry(t, st)
		woken, err := r2.Get(t.Context(), tb.Slug())
		if err != nil {
			t.Fatal(err)
		}
		connect(t, woken, cat).expect("game-over")
		time.Sleep(rematchWindow - time.Second)
		if _, err := r2.Get(t.Context(), tb.Slug()); err != nil {
			t.Fatal("closed too early")
		}
		time.Sleep(2 * time.Second)
		if _, err := r2.Get(t.Context(), tb.Slug()); !errors.Is(err, ErrNotFound) {
			t.Fatal("the table closes when its rematch window ends")
		}
	})
}

func TestRemoveHost(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		lobby, _ := r.Create(t.Context(), cat, "four-in-a-row", Setup{}, -1)
		lobby.Join(t.Context(), dan, -1)
		tb, _, d, _ := startMembers(t, r, "four-in-a-row", Setup{}) // cat hosts, in seat 0

		if err := r.RemoveMember(t.Context(), cat.UserID); err != nil {
			t.Fatal(err)
		}
		if _, err := r.Get(t.Context(), lobby.Slug()); !errors.Is(err, ErrNotFound) {
			t.Fatal("the lobby cat hosted is cancelled")
		}
		if over := d.latest("game-over"); over.Result.Reason != "left" || !slices.Equal(over.Result.Winners, []int{1}) {
			t.Fatalf("cat's game: %+v", over.Result)
		}
		if sum, _ := tb.Summary(t.Context(), dan); sum.Seats[0].Name != "Former player" {
			t.Fatalf("cat's seat should be wiped: %+v", sum.Seats[0])
		}
	})
}

func TestGuestsPlaysAreNotCounted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		tb, _ := newStoredRegistry(t, st).Create(t.Context(), cat, "four-in-a-row", Setup{}, -1)
		tb.Join(t.Context(), ann, -1)
		c, a := connect(t, tb, cat), connect(t, tb, ann)
		a.send(inMsg{Type: msgReady})
		c.send(inMsg{Type: msgStart})
		a.send(inMsg{Type: msgResign})
		c.expect("game-over")
		if st.played(cat.UserID) != 1 || st.played(0) != 0 {
			t.Fatalf("plays: cat %d, guests %d", st.played(cat.UserID), st.played(0))
		}
	})
}

func TestPlayerTables(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		slugs := func(sums []Summary, err error) []string {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
			var out []string
			for _, s := range sums {
				out = append(out, s.Slug)
			}
			return out
		}

		// Without a store, tables are found in memory.
		r := newRegistry(t)
		annsTable, _ := r.Create(t.Context(), ann, "four-in-a-row", Setup{}, -1)
		r.Create(t.Context(), bob, "four-in-a-row", Setup{}, -1)
		catsTable, _ := r.Create(t.Context(), cat, "count", Setup{}, -1)
		if got := slugs(r.PlayerTables(t.Context(), ann)); !slices.Equal(got, []string{annsTable.Slug()}) {
			t.Fatalf("ann's tables: %v", got)
		}
		if got := slugs(r.PlayerTables(t.Context(), cat)); !slices.Equal(got, []string{catsTable.Slug()}) {
			t.Fatalf("cat's tables: %v", got)
		}

		// With one, a member's sleeping games are found too, and guests'
		// tables still come from memory.
		st := newMemStore()
		rs := newStoredRegistry(t, st)
		slow, c, d, _ := startMembers(t, rs, "four-in-a-row", Setup{Pace: PaceSlow})
		c.disconnect()
		d.disconnect()
		time.Sleep(sleepAfter + time.Second)
		if got := slugs(rs.PlayerTables(t.Context(), dan)); !slices.Equal(got, []string{slow.Slug()}) {
			t.Fatalf("dan's tables: %v", got)
		}
		guests, _ := rs.Create(t.Context(), ann, "four-in-a-row", Setup{}, -1)
		if got := slugs(rs.PlayerTables(t.Context(), ann)); !slices.Equal(got, []string{guests.Slug()}) {
			t.Fatalf("ann's tables: %v", got)
		}
	})
}

// takenOnce is a store in which the first slug asked about is taken.
type takenOnce struct {
	*memStore
	mu    sync.Mutex
	asked []string
}

func (s *takenOnce) TableExists(_ context.Context, slug string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked = append(s.asked, slug)
	return len(s.asked) == 1, nil
}

func TestSlugsAvoidSleepingTables(t *testing.T) {
	st := &takenOnce{memStore: newMemStore()}
	r := NewRegistry(game.NewCatalogue(fourinarow.Engine{}), auth.NewSigner([]byte("0123456789abcdef0123456789abcdef")), Options{Store: st})
	t.Cleanup(func() { r.Shutdown(context.Background()) })
	tb, err := r.Create(t.Context(), cat, "four-in-a-row", Setup{}, -1)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.asked) != 2 || tb.Slug() != st.asked[1] {
		t.Fatalf("slug %s after asking about %v", tb.Slug(), st.asked)
	}
}

// TestPlaysCountExactlyOnce ends a game in the ways that used to lose a
// play or count it twice: the server dying straight after the end is
// saved, the database being away as the game ends, for longer than the
// table would have stayed, and an answer lost on the winning move, which
// is then refused and made again.
func TestPlaysCountExactlyOnce(t *testing.T) {
	once := func(t *testing.T, when string, st *memStore) {
		t.Helper()
		if c, d := st.played(cat.UserID), st.played(dan.UserID); c != 1 || d != 1 {
			t.Errorf("%s: plays: cat %d, dan %d", when, c, d)
		}
	}
	t.Run("crash", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			st := newMemStore()
			tb, _, d, _ := startMembers(t, newStoredRegistry(t, st), "four-in-a-row", Setup{})
			var left *memStore
			st.onSave(func() {
				if left == nil {
					left = st.clone()
				}
			})
			d.send(inMsg{Type: msgResign})
			d.expect("game-over")
			if _, err := newStoredRegistry(t, left).Get(t.Context(), tb.Slug()); err != nil {
				t.Fatal(err)
			}
			once(t, "after a crash", left)
		})
	})
	t.Run("outage", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			st := newMemStore()
			tb, _, d, _ := startMembers(t, newStoredRegistry(t, st), "four-in-a-row", Setup{})
			st.setFail(true)
			d.send(inMsg{Type: msgResign})
			d.expect("game-over")
			time.Sleep(2 * rematchWindow)
			st.setFail(false)
			time.Sleep(saveRetry)
			synctest.Wait()
			once(t, "after an outage", st)
			if _, ok := st.row(tb.Slug()); ok {
				t.Error("the table should be gone by now")
			}
		})
	})
	t.Run("lost answer", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			st := newMemStore()
			_, c, d, first := startMembers(t, newStoredRegistry(t, st), "four-in-a-row", Setup{})
			v := playToTheBrink(c, d, first.V)
			st.loseNext()
			c.move(v, "0")
			if rj := c.expect("reject"); rj.Reason != "save_failed" {
				t.Fatalf("got %+v", rj)
			}
			time.Sleep(saveRetry)
			synctest.Wait()
			if n := st.played(cat.UserID); n != 0 {
				t.Errorf("a game that isn't over counts %d plays", n)
			}
			c.move(v, "0")
			c.expect("ack")
			once(t, "after a lost answer", st)
		})
	})
}

func TestPlaysCountedAtGameOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		tb, c, d, _ := startMembers(t, newStoredRegistry(t, st), "four-in-a-row", Setup{})
		d.send(inMsg{Type: msgResign})
		c.expect("game-over")
		if st.played(cat.UserID) != 1 || st.played(dan.UserID) != 1 {
			t.Fatalf("plays: cat %d, dan %d", st.played(cat.UserID), st.played(dan.UserID))
		}
		if row, _ := st.row(tb.Slug()); row.Phase != "finished" {
			t.Fatalf("row phase %q", row.Phase)
		}
		time.Sleep(rematchWindow + time.Second)
		if _, ok := st.row(tb.Slug()); ok {
			t.Fatal("a finished table's row goes when the table closes")
		}
	})
}

func TestAbandonedLiveGame(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		tb, c, d, _ := startMembers(t, r, "four-in-a-row", Setup{})
		c.disconnect()
		d.disconnect()
		time.Sleep(abandonAfter + time.Second)
		if _, err := r.Get(t.Context(), tb.Slug()); !errors.Is(err, ErrNotFound) {
			t.Fatal("an abandoned game should be gone")
		}
		if st.played(cat.UserID)+st.played(dan.UserID) != 0 {
			t.Fatal("abandoned games count nothing")
		}
	})
}

func TestRemoveMember(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		tb, c, _, _ := startMembers(t, r, "four-in-a-row", Setup{})
		lobby, _ := r.Create(t.Context(), cat, "four-in-a-row", Setup{}, -1)
		lobby.Join(t.Context(), dan, -1)
		synctest.Wait()

		if err := r.RemoveMember(t.Context(), dan.UserID); err != nil {
			t.Fatal(err)
		}
		if over := c.latest("game-over"); over.Result.Reason != "left" || over.Result.Winners[0] != 0 {
			t.Fatalf("dan's game: %+v", over.Result)
		}
		sum, _ := tb.Summary(t.Context(), cat)
		if sum.Seats[1].Name != "Former player" || sum.Seats[1].UserID != 0 {
			t.Fatalf("dan's seat should be wiped: %+v", sum.Seats[1])
		}
		sum, _ = lobby.Summary(t.Context(), cat)
		if sum.OpenSeats != 1 {
			t.Fatalf("dan should have left the lobby: %+v", sum.Seats)
		}
		if st.played(dan.UserID) != 0 || st.played(cat.UserID) != 1 {
			t.Fatal("only the remaining member's game is counted")
		}
	})
}

// TestRemoveMemberAfterTheEnd deletes the account of someone whose game is
// over. The others stop seeing their name, and a rematch leaves their seat
// open: nobody could ever fill it, or press Ready in it.
func TestRemoveMemberAfterTheEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newStoredRegistry(t, newMemStore())
		_, c, d, _ := startMembers(t, r, "four-in-a-row", Setup{})
		d.send(inMsg{Type: msgResign})
		over := c.expect("game-over")

		if err := r.RemoveMember(t.Context(), dan.UserID); err != nil {
			t.Fatal(err)
		}
		if st := c.latest("state"); st.Seats[1].Name != "Former player" || st.V <= over.V || st.Phase != PhaseFinished {
			t.Fatalf("cat still sees %+v at version %d", st.Seats[1], st.V)
		}

		c.send(inMsg{Type: msgRematch, Ref: "again"})
		tb, err := r.Get(t.Context(), c.latest("offer").Slug)
		if err != nil {
			t.Fatal(err)
		}
		if sum, _ := tb.Summary(t.Context(), cat); sum.OpenSeats != 1 {
			t.Fatalf("dan's seat should be open: %+v", sum.Seats)
		}
	})
}

// TestUnsavedChangesAreRetried has the database away while someone joins
// and while a game ends. Neither is refused, so both must be stored soon
// after it is back, without waiting for anything else to happen: until
// then the member who joined can't connect, and a crash would bring the
// finished game back as one being played.
func TestUnsavedChangesAreRetried(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		lobby, _ := r.Create(t.Context(), cat, "four-in-a-row", Setup{}, -1)
		tb, _, d, _ := startMembers(t, r, "four-in-a-row", Setup{})

		st.setFail(true)
		if _, err := lobby.Join(t.Context(), dan, -1); err != nil {
			t.Fatal(err)
		}
		d.send(inMsg{Type: msgResign})
		over := d.expect("game-over")
		time.Sleep(time.Minute)
		st.setFail(false)
		time.Sleep(saveRetry)
		synctest.Wait()

		if row, _ := st.row(lobby.Slug()); len(row.Seats) != 2 {
			t.Errorf("the lobby is stored with seats %+v", row.Seats)
		}
		if row, _ := st.row(tb.Slug()); row.Phase != string(PhaseFinished) || row.Version != over.V {
			t.Errorf("the finished game is stored in phase %s at version %d, not %d", row.Phase, row.Version, over.V)
		}
	})
}

// TestMoveWithdrawsTheDrawOffer makes a move while a draw is on offer.
// Both players must be told the offer is gone, or their screens go on
// showing it, with an answer that is refused and no way to offer again.
func TestMoveWithdrawsTheDrawOffer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, c, d, first := startMembers(t, newStoredRegistry(t, newMemStore()), "count", Setup{})
		c.send(inMsg{Type: msgOfferDraw})
		c.expect("offer")
		d.expect("offer")
		c.move(first.V, "1")
		for _, p := range []*player{c, d} {
			if o := p.expect("offer"); o.Kind != "draw" || o.Status != "declined" || o.From != 0 {
				t.Fatalf("told %+v", o)
			}
		}
		d.send(inMsg{Type: msgOfferDraw})
		if o := c.expect("offer"); o.Status != "open" || o.From != 1 {
			t.Fatalf("told %+v", o)
		}
	})
}

// TestUnsavedMoveKeepsTheDrawOffer makes a move that can't be saved while
// a draw is on offer. The move never happened, so the offer stands: the
// other player's screen still shows it.
func TestUnsavedMoveKeepsTheDrawOffer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		_, c, d, first := startMembers(t, newStoredRegistry(t, st), "count", Setup{})
		c.send(inMsg{Type: msgOfferDraw})
		d.expect("offer")
		st.setFail(true)
		c.move(first.V, "1")
		c.expect("reject")
		st.setFail(false)
		d.send(inMsg{Type: msgAnswerDraw, Accept: true})
		if over := d.expect("game-over"); over.Result.Reason != "draw" {
			t.Fatalf("result %+v", over.Result)
		}
	})
}

// TestRefusedMoveIsForgotten loses the database's answer to a move it did
// store. The player is told the move wasn't made, so before long the
// database must say so too, or a crash would bring the move back.
func TestRefusedMoveIsForgotten(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		tb, c, _, first := startMembers(t, newStoredRegistry(t, st), "four-in-a-row", Setup{})
		st.mu.Lock()
		st.lose = true
		st.mu.Unlock()
		c.move(first.V, "3")
		c.expect("reject")
		if row, _ := st.row(tb.Slug()); row.Version != first.V+1 {
			t.Fatal("the move should have been stored")
		}
		time.Sleep(saveRetry)
		synctest.Wait()
		if row, _ := st.row(tb.Slug()); row.Version != first.V {
			t.Fatalf("the refused move is still stored, at version %d", row.Version)
		}
	})
}

// TestSeated finds a member's seat at a table whose row lacks it, as it
// does for a while after they join with the database away.
func TestSeated(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		tb, _ := r.Create(t.Context(), cat, "four-in-a-row", Setup{}, -1)
		if r.Seated(t.Context(), tb.Slug(), dan) {
			t.Fatal("dan hasn't joined")
		}
		st.setFail(true)
		tb.Join(t.Context(), dan, -1)
		if !r.Seated(t.Context(), tb.Slug(), dan) {
			t.Fatal("dan has joined")
		}
		if r.Seated(t.Context(), "no-such-table-1", dan) {
			t.Fatal("there is no such table")
		}
	})
}

// TestLiveGamesExpire has the server crash during a live game that nobody
// comes back to. Its row must not be kept for ever; but a game that is
// only quiet must never lose its row, and a slow game waits as long as it
// takes.
func TestLiveGamesExpire(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		live, _, _, _ := startMembers(t, r, "four-in-a-row", Setup{})
		slow, _, _, _ := startMembers(t, r, "four-in-a-row", Setup{Pace: PaceSlow})

		row, _ := st.row(live.Slug())
		if row.ExpiresAt == nil || time.Until(*row.ExpiresAt) != liveIdle {
			t.Fatalf("a live game expires at %v", row.ExpiresAt)
		}
		if row, _ := st.row(slow.Slug()); row.ExpiresAt != nil {
			t.Fatalf("a slow game expires at %v", row.ExpiresAt)
		}
		for range 72 { // hours without a move
			time.Sleep(time.Hour)
			if row, _ := st.row(live.Slug()); time.Until(*row.ExpiresAt) < liveIdle/3 {
				t.Fatal("a live game with its players there may be deleted")
			}
		}

		// Loading it after a restart starts the day again too.
		quiet := st.clone()
		time.Sleep(liveIdle / 2)
		r = newStoredRegistry(t, quiet)
		if _, err := r.Get(t.Context(), live.Slug()); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if row, _ := quiet.row(live.Slug()); time.Until(*row.ExpiresAt) != liveIdle {
			t.Fatalf("a live game just loaded expires in %v", time.Until(*row.ExpiresAt))
		}
	})
}

// TestSeatsMissedAreSavedWithTheNextMove starts a game while the database
// is away. The next move must store the seats too, not only the game.
func TestSeatsMissedAreSavedWithTheNextMove(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		tb, _ := r.Create(t.Context(), cat, "four-in-a-row", Setup{FillWithBots: true}, -1)
		c := connect(t, tb, cat)
		synctest.Wait()

		st.setFail(true)
		c.send(inMsg{Type: msgStart})
		first := c.expect("state")
		st.setFail(false)
		c.move(first.V, "3")
		c.expect("ack")
		if row, _ := st.row(tb.Slug()); len(row.Seats) != 2 {
			t.Fatalf("stored with seats %+v", row.Seats)
		}
	})
}

// TestRematchSurvivesARestart asks for a rematch before and after the
// server crashes: everyone must end up at the same table.
func TestRematchSurvivesARestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		tb, c, d, _ := startMembers(t, newStoredRegistry(t, st), "four-in-a-row", Setup{})
		d.send(inMsg{Type: msgResign})
		c.send(inMsg{Type: msgRematch})
		first := c.expect("offer").Slug

		crashed := newStoredRegistry(t, st.clone())
		tb, err := crashed.Get(t.Context(), tb.Slug())
		if err != nil {
			t.Fatal(err)
		}
		d = connect(t, tb, dan)
		d.send(inMsg{Type: msgRematch})
		if again := d.latest("offer").Slug; again != first {
			t.Fatalf("the rematch was at %s, and is now at %s", first, again)
		}
	})
}

// TestRematchThatCantBeSaved asks for one while the database is away.
func TestRematchThatCantBeSaved(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		_, c, d, _ := startMembers(t, newStoredRegistry(t, st), "four-in-a-row", Setup{})
		d.send(inMsg{Type: msgResign})
		c.expect("game-over")
		st.setFail(true)
		c.send(inMsg{Type: msgRematch, Ref: "again"})
		if m := c.expect("reject"); m.Reason != ErrRematchFailed.Code {
			t.Fatalf("refused as %s", m.Reason)
		}
		st.setFail(false)
		c.send(inMsg{Type: msgRematch, Ref: "again"})
		c.expect("offer")
	})
}

// TestRemoveMemberFromATableThatWontLoad deletes an account while one of
// its tables can't be read. That must fail, to be tried again: the table
// would go on naming someone who doesn't exist, and the database refuses
// to store such a table.
func TestRemoveMemberFromATableThatWontLoad(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		startMembers(t, newStoredRegistry(t, st), "four-in-a-row", Setup{Pace: PaceSlow})
		asleep := st.clone()
		r := newStoredRegistry(t, asleep)
		asleep.blind = true
		if err := r.RemoveMember(t.Context(), dan.UserID); !errors.Is(err, errDown) {
			t.Fatalf("got %v", err)
		}
		asleep.blind = false
		if err := r.RemoveMember(t.Context(), dan.UserID); err != nil {
			t.Fatal(err)
		}
	})
}

// TestSeatTheStoreMissed has dan sit down while the database is away, and
// look for his games, or delete his account, before the table has saved
// again. The database doesn't know of his seat; the table does.
func TestSeatTheStoreMissed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		tb, _ := r.Create(t.Context(), cat, "four-in-a-row", Setup{}, -1)
		st.setFail(true)
		if _, err := tb.Join(t.Context(), dan, -1); err != nil {
			t.Fatal(err)
		}
		st.setFail(false)

		games, err := r.PlayerTables(t.Context(), dan)
		if err != nil || len(games) != 1 {
			t.Fatalf("dan's games are %+v, %v", games, err)
		}
		if err := r.RemoveMember(t.Context(), dan.UserID); err != nil {
			t.Fatal(err)
		}
		if r.Seated(t.Context(), tb.Slug(), dan) {
			t.Fatal("a table seats someone whose account is gone")
		}
		if games, _ := r.PlayerTables(t.Context(), cat); len(games) != 1 {
			t.Fatalf("cat's games are %+v", games)
		}
	})
}

// TestRemoveMemberThatCantBeSaved deletes an account while its table can be
// read but not saved. That must fail until the database no longer names
// them: a table reloaded after a crash would seat someone who doesn't
// exist, and could never be saved.
func TestRemoveMemberThatCantBeSaved(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		startMembers(t, r, "four-in-a-row", Setup{Pace: PaceSlow})
		st.setFull(true)
		for range 2 { // asking again changes nothing
			if err := r.RemoveMember(t.Context(), dan.UserID); !errors.Is(err, errDown) {
				t.Fatalf("got %v", err)
			}
		}
		st.setFull(false)
		if err := r.RemoveMember(t.Context(), dan.UserID); err != nil {
			t.Fatal(err)
		}
		if left, _ := st.UserTables(t.Context(), dan.UserID); len(left) != 0 {
			t.Fatalf("the database still seats dan at %v", left)
		}
	})
}

// presenceLog records what a registry tells presence.
type presenceLog struct {
	mu  sync.Mutex
	log []string
}

func (p *presenceLog) Connected(id int64, slug, game string) {
	p.add(fmt.Sprintf("+%d %s", id, game))
}

func (p *presenceLog) Disconnected(id int64, slug string) { p.add(fmt.Sprintf("-%d", id)) }

func (p *presenceLog) add(s string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.log = append(p.log, s)
}

func (p *presenceLog) take() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := p.log
	p.log = nil
	return out
}

func TestPresenceFollowsConnections(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pl := &presenceLog{}
		r := NewRegistry(game.NewCatalogue(fourinarow.Engine{}), auth.NewSigner([]byte("0123456789abcdef0123456789abcdef")), Options{Presence: pl})
		t.Cleanup(func() { r.Shutdown(context.Background()) })

		tb, c, d, _ := startMembers(t, r, "four-in-a-row", Setup{})
		g := connect(t, tb, cat) // replaces c: no disconnect in between
		c.disconnect()           // the replaced connection going changes nothing
		synctest.Wait()
		if got := pl.take(); !slices.Equal(got, []string{"+3 four-in-a-row", "+4 four-in-a-row", "+3 four-in-a-row"}) {
			t.Fatalf("presence %v", got)
		}
		g.disconnect()
		d.send(inMsg{Type: msgResign})
		time.Sleep(rematchWindow + time.Second)
		if got := pl.take(); !slices.Equal(got, []string{"-3", "-4"}) {
			t.Fatalf("presence %v", got)
		}
	})
}

func TestRestartWithdrawsDrawOffer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		tb, _, d, _ := startMembers(t, r, "count", Setup{})
		d.send(inMsg{Type: msgOfferDraw})
		d.expect("ack")
		r.Shutdown(t.Context())

		woken, err := newStoredRegistry(t, st).Get(t.Context(), tb.Slug())
		if err != nil {
			t.Fatal(err)
		}
		c := connect(t, woken, cat)
		c.expectNone("offer")
		c.send(inMsg{Type: msgAnswerDraw, Accept: true})
		if rj := c.expect("reject"); rj.Reason != "not_allowed" {
			t.Fatalf("an offer from before the restart: %+v", rj)
		}
	})
}

func TestSlowGameSurvivesRestartWithoutBots(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		tb, _, _, _ := startMembers(t, r, "four-in-a-row", Setup{Pace: PaceSlow})
		r.Shutdown(t.Context())

		woken, err := newStoredRegistry(t, st).Get(t.Context(), tb.Slug())
		if err != nil {
			t.Fatal(err)
		}
		c := connect(t, woken, cat)
		// Slow games wait for players as long as it takes: no grace period
		// starts for Dan, so no bot takes Dan's seat.
		time.Sleep(gracePeriod + time.Second)
		for _, m := range c.drain() {
			if m.Type == "presence" && m.HeldUntil != nil {
				t.Fatalf("Dan's seat is held as in a live game: %+v", m)
			}
		}
		if s := c.latest("state"); s.Seats[1].BotPlaying {
			t.Fatalf("a bot took Dan's seat in a slow game: %+v", s.Seats[1])
		}
	})
}

func TestTurnsSurviveRestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		tb, c, _, first := startMembers(t, r, "pick", Setup{})
		c.move(first.V, "3")
		c.expect("ack")
		if err := r.Shutdown(t.Context()); err != nil {
			t.Fatal(err)
		}

		r2 := newStoredRegistry(t, st)
		woken, err := r2.Get(t.Context(), tb.Slug())
		if err != nil {
			t.Fatal(err)
		}
		c2, d2 := connect(t, woken, cat), connect(t, woken, dan)
		c2.expect("state")
		d2.expect("state")

		// Cat's own move made her start-of-game view stale, and that is
		// remembered; Dan's turn still began at the start.
		c2.move(first.V, "3")
		if rj := c2.expect("reject"); rj.Reason != "stale" {
			t.Fatalf("Cat's old view: %+v", rj)
		}
		d2.move(first.V, "1")
		d2.expect("ack")
		// Dan's move doesn't start a new turn for Cat, who was already
		// moving when the table was reloaded.
		c2.move(first.V+1, "3")
		c2.expect("ack")
	})
}

func TestBotRetriesAfterFailedSave(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		tb, err := r.Create(t.Context(), cat, "count", Setup{FillWithBots: true}, -1)
		if err != nil {
			t.Fatal(err)
		}
		c := connect(t, tb, cat)
		c.send(inMsg{Type: msgStart})
		first := c.expect("state")
		c.move(first.V, "1")
		c.latest("state")

		st.setFail(true) // the bot's move can't be saved
		time.Sleep(botDelay)
		c.expectNone("state")
		st.setFail(false)
		time.Sleep(botRetry)
		if s := c.latest("state"); s.LastMove.Seat != 1 || !slices.Equal(s.ToMove, []int{0}) {
			t.Fatalf("the bot should try again: %+v", s)
		}
	})
}

func TestRestartingServerSendsPlayersBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		tb, _, _, _ := startMembers(t, r, "four-in-a-row", Setup{})
		r.Shutdown(t.Context())
		// A player reconnecting before the server stops is told to try
		// again, not that the table has gone.
		if _, err := r.Get(t.Context(), tb.Slug()); !errors.Is(err, ErrClosing) {
			t.Fatalf("a saved table while the server stops: %v", err)
		}
		// So is a request that reached the table as it stopped.
		if _, err := tb.Summary(t.Context(), cat); !errors.Is(err, ErrClosing) {
			t.Fatalf("a request to a stopped table: %v", err)
		}
		if _, ok := st.row(tb.Slug()); !ok {
			t.Fatal("the table is saved for after the restart")
		}
	})
}

// TestSlowGameTimeLimit leaves a slow game waiting for Dan. Three days
// after Dan's turn began, and no sooner, Cat wins on time: whether Cat sat
// there, the game slept, or the server restarted meanwhile. A game asleep
// is settled as it wakes, before anyone sees it or can move in it.
func TestSlowGameTimeLimit(t *testing.T) {
	over := func(t *testing.T, s msg) {
		t.Helper()
		if s.Phase != PhaseFinished || s.Result == nil || s.Result.Reason != "timeout" || !slices.Equal(s.Result.Winners, []int{0}) {
			t.Fatalf("Cat should have won on time: %+v, result %+v", s, s.Result)
		}
	}
	t.Run("awake", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			_, c, d, first := startMembers(t, newStoredRegistry(t, newMemStore()), "four-in-a-row", Setup{Pace: PaceSlow})
			time.Sleep(time.Hour)
			c.move(first.V, "2")
			by := time.Now().Add(slowMove)
			if s := c.expect("state"); s.MoveBy == nil || !s.MoveBy.Equal(by) {
				t.Fatalf("Dan has until %v, not %v", s.MoveBy, by)
			}
			c.expect("ack")
			d.disconnect()
			time.Sleep(slowMove - time.Second)
			c.expectNone("state")
			time.Sleep(time.Second)
			over(t, c.expect("state"))
			c.expect("game-over")
		})
	})
	for _, restart := range []bool{false, true} {
		t.Run(map[bool]string{false: "asleep", true: "restarted"}[restart], func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				st := newMemStore()
				r := newStoredRegistry(t, st)
				tb, c, d, first := startMembers(t, r, "four-in-a-row", Setup{Pace: PaceSlow})
				c.move(first.V, "2")
				c.expect("ack")
				moved := time.Now()
				c.disconnect()
				d.disconnect()
				if restart {
					time.Sleep(time.Minute)
					r.Shutdown(t.Context())
					r = newStoredRegistry(t, st)
				}

				// Looking at the game, or waking it, doesn't give Dan more time.
				time.Sleep(slowMove - time.Hour)
				mine, err := r.PlayerTables(t.Context(), dan)
				if err != nil || len(mine) != 1 || mine[0].Phase != PhasePlaying || mine[0].MoveBy == nil || !mine[0].MoveBy.Equal(moved.Add(slowMove)) {
					t.Fatalf("Dan's games an hour before: %+v, %v", mine, err)
				}
				time.Sleep(2 * time.Hour)
				mine, err = r.PlayerTables(t.Context(), dan)
				if err != nil || len(mine) != 1 || mine[0].Phase != PhaseFinished || mine[0].MoveBy != nil {
					t.Fatalf("Dan's games an hour after: %+v, %v", mine, err)
				}
				woken, err := r.Get(t.Context(), tb.Slug())
				if err != nil {
					t.Fatal(err)
				}
				over(t, connect(t, woken, cat).expect("state"))
				if row, _ := st.row(tb.Slug()); row.Phase != string(PhaseFinished) || st.played(cat.UserID) != 1 || st.played(dan.UserID) != 1 {
					t.Fatalf("stored as %s, with plays %d and %d", row.Phase, st.played(cat.UserID), st.played(dan.UserID))
				}
			})
		})
	}
}

// TestSlowGameGoesOnWithoutALatePlayer has three members at a game that
// plays on without one who took too long: that player is shown as gone,
// not as having resigned, and the next has three days from then.
func TestSlowGameGoesOnWithoutALatePlayer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newStoredRegistry(t, newMemStore())
		tb, _ := r.Create(t.Context(), cat, "count-on", Setup{Players: 3, Pace: PaceSlow}, -1)
		eve := Player{UserID: 5, Name: "Eve", Handle: "eve"}
		tb.Join(t.Context(), dan, -1)
		tb.Join(t.Context(), eve, -1)
		c, d, e := connect(t, tb, cat), connect(t, tb, dan), connect(t, tb, eve)
		d.send(inMsg{Type: msgReady})
		e.send(inMsg{Type: msgReady})
		c.send(inMsg{Type: msgStart})
		c.move(c.expect("state").V, "1")
		c.expect("ack")
		for _, p := range []*player{c, d, e} {
			p.disconnect()
		}

		time.Sleep(2 * slowMove)
		mine, err := r.PlayerTables(t.Context(), eve)
		if err != nil || len(mine) != 1 {
			t.Fatalf("Eve's games: %+v, %v", mine, err)
		}
		s := mine[0]
		if dans := s.Seats[1]; !dans.Out || dans.Resigned || s.Phase != PhasePlaying || !slices.Equal(s.ToMove, []int{2}) {
			t.Fatalf("the game should go on without Dan: %+v", s)
		}
		if s.MoveBy == nil || !s.MoveBy.Equal(time.Now().Add(slowMove)) {
			t.Fatalf("Eve has until %v, %v from now", s.MoveBy, slowMove)
		}
	})
}

// TestNobodyWaitingNoLimit plays a slow game against bots, where nobody
// minds how long it takes.
func TestNobodyWaitingNoLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newStoredRegistry(t, newMemStore())
		tb, _ := r.Create(t.Context(), cat, "four-in-a-row", Setup{Pace: PaceSlow, FillWithBots: true}, -1)
		c := connect(t, tb, cat)
		c.send(inMsg{Type: msgStart})
		s := c.expect("state")
		if s.MoveBy != nil {
			t.Fatalf("there is a limit, %v, with nobody waiting", s.MoveBy)
		}
		c.disconnect()
		time.Sleep(10 * slowMove)
		mine, err := r.PlayerTables(t.Context(), cat)
		if err != nil || len(mine) != 1 || mine[0].Phase != PhasePlaying || mine[0].V != s.V {
			t.Fatalf("the game should still be waiting: %+v, %v", mine, err)
		}
	})
}

func TestSlowGameResultStays(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		tb, c, d, _ := startMembers(t, r, "four-in-a-row", Setup{Pace: PaceSlow})
		d.send(inMsg{Type: msgResign})
		c.expect("game-over")
		ended := time.Now()
		c.disconnect()
		d.disconnect()

		// The finished game sleeps, and its row expires a week after the end.
		time.Sleep(sleepAfter + time.Second)
		r.mu.Lock()
		awake := r.tables[tb.Slug()] != nil
		r.mu.Unlock()
		row, ok := st.row(tb.Slug())
		if awake || !ok || row.ExpiresAt == nil || !row.ExpiresAt.Equal(ended.Add(resultWindow)) {
			t.Fatalf("a finished slow game should sleep until %v: awake %v, row %v %+v", ended.Add(resultWindow), awake, ok, row.ExpiresAt)
		}

		// Days later, Dan comes back to see the result. Waking it doesn't
		// extend its life.
		time.Sleep(3 * 24 * time.Hour)
		woken, err := r.Get(t.Context(), tb.Slug())
		if err != nil {
			t.Fatal(err)
		}
		d2 := connect(t, woken, dan)
		if over := d2.expect("game-over"); over.Result.Reason != "resigned" {
			t.Fatalf("game over %+v", over.Result)
		}
		d2.disconnect()
		time.Sleep(sleepAfter + time.Second)
		if row, _ := st.row(tb.Slug()); !row.ExpiresAt.Equal(ended.Add(resultWindow)) {
			t.Fatalf("expiry moved to %v", row.ExpiresAt)
		}

		// After the week, loading it closes it.
		time.Sleep(4 * 24 * time.Hour)
		if woken, err = r.Get(t.Context(), tb.Slug()); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		if _, ok := st.row(tb.Slug()); ok {
			t.Fatal("the result should be gone after a week")
		}
	})
}

func TestSleepingLobbyKeepsItsExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		created := time.Now()
		tb, err := r.Create(t.Context(), cat, "four-in-a-row", Setup{Pace: PaceSlow}, -1)
		if err != nil {
			t.Fatal(err)
		}
		expiry := func() time.Time {
			t.Helper()
			row, ok := st.row(tb.Slug())
			if !ok || row.ExpiresAt == nil {
				t.Fatalf("lobby row %v, expiry %v", ok, row.ExpiresAt)
			}
			return *row.ExpiresAt
		}
		if got := expiry(); !got.Equal(created.Add(lobbyIdle)) {
			t.Fatalf("a new lobby expires at %v, want %v", got, created.Add(lobbyIdle))
		}

		// Looking at the lobby now and then, as "Your games" does, doesn't
		// keep it alive.
		for range 3 {
			time.Sleep(sleepAfter + time.Second)
			if _, err := r.Get(t.Context(), tb.Slug()); err != nil {
				t.Fatal(err)
			}
		}
		time.Sleep(sleepAfter + time.Second)
		if got := expiry(); !got.Equal(created.Add(lobbyIdle)) {
			t.Fatalf("waking the lobby moved its expiry to %v", got)
		}
		time.Sleep(lobbyIdle)
		if _, err := r.Get(t.Context(), tb.Slug()); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		if _, ok := st.row(tb.Slug()); ok {
			t.Fatal("an idle lobby should close when loaded after its expiry")
		}
	})
}

// TestRemoveLastMemberPausesGrace checks that when the last person at a
// table deletes their account, the players away stop losing time: the
// table is empty, as if they had disconnected.
func TestRemoveLastMemberPausesGrace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newStoredRegistry(t, newMemStore())
		tb, _ := r.Create(t.Context(), ann, "count-on", Setup{Players: 3}, -1)
		tb.Join(t.Context(), bob, -1)
		tb.Join(t.Context(), cat, -1)
		a, b, c := connect(t, tb, ann), connect(t, tb, bob), connect(t, tb, cat)
		b.send(inMsg{Type: msgReady})
		c.send(inMsg{Type: msgReady})
		a.send(inMsg{Type: msgStart})
		synctest.Wait()
		a.disconnect()
		b.disconnect()
		time.Sleep(10 * time.Second)
		// Cat, the last one there, deletes their account; Ann and Bob each
		// have 50 seconds left.
		if err := r.RemoveMember(t.Context(), cat.UserID); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Minute)
		a = connect(t, tb, ann)
		time.Sleep(time.Second)
		a.expectNone("game-over") // bob's minute stopped with the table empty
		back := time.Now()
		if p := a.latest("presence"); p.Seat != 1 || p.HeldUntil == nil || !p.HeldUntil.Equal(back.Add(49*time.Second)) {
			t.Fatalf("bob's seat should be held for the rest of his minute: %+v", p)
		}
		time.Sleep(49 * time.Second)
		if over := a.expect("game-over"); over.Result.Reason != "left" || !slices.Equal(over.Result.Winners, []int{0}) {
			t.Fatalf("bob didn't come back, so ann wins: %+v", over.Result)
		}
	})
}
