package table

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/khushmeeet/nightlight/server/internal/game/fourinarow"
	"github.com/khushmeeet/nightlight/server/internal/store"
)

// Edge cases of the table runtime: requests that don't fit the moment,
// clients that can't keep up, and the database going away around moves,
// restarts and sleeping games.

// TestRequestsThatDontFitThePhase checks that nothing can be played in
// the lobby or after the end, that the lobby's requests are refused once
// the game is on, and that a player whose seat a bot plays can't move
// for it.
func TestRequestsThatDontFitThePhase(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tb, _ := newRegistry(t).Create(t.Context(), ann, "count-on", Setup{Players: 3}, -1)
		tb.Join(t.Context(), bob, -1)
		tb.Join(t.Context(), cat, -1)
		a, b, c := connect(t, tb, ann), connect(t, tb, bob), connect(t, tb, cat)
		refused := func(p *player, m inMsg, reason string) {
			t.Helper()
			m.Ref = "r-" + m.Type
			p.send(m)
			if rj := p.expect("reject"); rj.Ref != m.Ref || rj.Reason != reason {
				t.Fatalf("%s %+v: got %+v, want %s", p.c.player.Name, m, rj, reason)
			}
		}

		// The lobby.
		refused(b, inMsg{Type: msgMove, V: 1, Move: "1"}, "wrong_phase")
		refused(b, inMsg{Type: msgResign}, "wrong_phase")
		refused(b, inMsg{Type: msgOfferDraw}, "wrong_phase")
		refused(b, inMsg{Type: msgAnswerDraw, Accept: true}, "not_allowed")
		refused(b, inMsg{Type: msgRematch}, "wrong_phase")
		refused(b, inMsg{Type: "teleport"}, "bad_message")

		b.send(inMsg{Type: msgReady})
		c.send(inMsg{Type: msgReady})
		a.send(inMsg{Type: msgStart})
		st := a.expect("state")

		// The game: the lobby is over.
		refused(b, inMsg{Type: msgReady}, "started")
		refused(b, inMsg{Type: msgUnready}, "started")
		refused(a, inMsg{Type: msgStart}, "started")

		// Bob resigns on his turn; his seat leaves play, with no bot in
		// it, and his turn passes to Cat.
		a.move(st.V, "2")
		a.expect("ack")
		b.send(inMsg{Type: msgResign})
		st = b.latest("state") // and the ack after it
		if !slices.Equal(st.ToMove, []int{2}) || !st.Seats[1].Out || st.Seats[1].BotPlaying || len(st.Legal) != 0 {
			t.Fatalf("Bob's seat leaves play, and Bob is offered nothing: %+v", st)
		}
		refused(b, inMsg{Type: msgMove, V: st.V, Move: "1"}, "not_your_turn")
		refused(b, inMsg{Type: msgResign}, "not_allowed")
		refused(b, inMsg{Type: msgOfferDraw}, "not_allowed")
		st = c.latest("state")
		time.Sleep(botDelay)
		c.expectNone("state") // nobody plays for Bob

		// Ann and Cat count up to ten between them. Cat sees every change.
		for st.Phase == PhasePlaying {
			switch {
			case slices.Equal(st.ToMove, []int{0}):
				a.move(st.V, "2")
			case slices.Equal(st.ToMove, []int{2}):
				c.move(st.V, "2")
			default:
				t.Fatalf("Bob's seat is out of play, but is to move: %+v", st)
			}
			st = c.latest("state")
		}
		a.expect("game-over")

		// After the end.
		refused(a, inMsg{Type: msgMove, V: st.V, Move: "1"}, "wrong_phase")
		refused(c, inMsg{Type: msgResign}, "wrong_phase")
		refused(c, inMsg{Type: msgOfferDraw}, "wrong_phase")
		refused(c, inMsg{Type: msgReady}, "started")
	})
}

// TestSlowClientIsDropped checks that a client that stops reading can't
// hold the table up: once its queue is full it is cut off, the game goes
// on, and when it comes back it gets the whole state again.
func TestSlowClientIsDropped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tb, a, _, st := startTwo(t, newRegistry(t), "count", Setup{})
		// Bob's new connection never reads what it is sent.
		slow := &client{player: bob, seat: -1, out: make(chan []byte, outQueue)}
		if err := tb.call(t.Context(), func() error { return tb.attach(slow, "") }); err != nil {
			t.Fatal(err)
		}
		// Ann comes and goes, which Bob is told about each time.
		for range outQueue {
			a.disconnect()
			a = connect(t, tb, ann)
		}
		synctest.Wait()
		if !slow.closed || slow.reason != "too slow" {
			t.Fatalf("a client that doesn't read should be cut off: closed %v, %q", slow.closed, slow.reason)
		}
		// The table didn't wait for Bob.
		a.move(st.V, "2")
		a.expect("ack")

		// Bob's reader notices the closed connection, and Bob reconnects.
		tb.post(func() { tb.detach(slow) })
		b := connect(t, tb, bob)
		b.expect("welcome")
		if s := b.expect("state"); s.V != st.V+1 || s.LastMove == nil || s.LastMove.Move != "2" || !slices.Equal(s.ToMove, []int{1}) {
			t.Fatalf("Bob should get the latest state: %+v", s)
		}
		b.move(st.V+1, "1")
		b.expect("ack")
	})
}

// TestWinningMoveThatCantBeSaved checks the move that ends a game: if it
// can't be saved, the game isn't over and nobody's play is counted; once
// the database is back it can be made again, and counts once.
func TestWinningMoveThatCantBeSaved(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		tb, c, d, first := startMembers(t, newStoredRegistry(t, st), "four-in-a-row", Setup{})
		v := playToTheBrink(c, d, first.V)

		st.setFail(true)
		c.move(v, "0")
		if rj := c.expect("reject"); rj.Reason != "save_failed" || rj.V != v {
			t.Fatalf("the winning move can't be saved: %+v", rj)
		}
		c.expectNone("game-over")
		d.expectNone("state")
		if st.played(cat.UserID)+st.played(dan.UserID) != 0 {
			t.Fatal("a game that isn't over counts nothing")
		}

		st.setFail(false)
		c.move(v, "0")
		c.expect("ack")
		if over := d.expect("game-over"); over.Result.Reason != "finished" || !slices.Equal(over.Result.Winners, []int{0}) {
			t.Fatalf("game over %+v", over.Result)
		}
		if st.played(cat.UserID) != 1 || st.played(dan.UserID) != 1 {
			t.Fatalf("plays: cat %d, dan %d", st.played(cat.UserID), st.played(dan.UserID))
		}
		if row, _ := st.row(tb.Slug()); row.Phase != "finished" {
			t.Fatalf("stored phase %q", row.Phase)
		}
	})
}

// TestWinningMoveSurvivesACrash checks that the move that ends a game and
// the end itself are saved together: whichever save turns out to be the
// last before the server dies, what is stored is either waiting for the
// winning move or over, never in between with nobody to move.
func TestWinningMoveSurvivesACrash(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		tb, c, d, first := startMembers(t, newStoredRegistry(t, st), "four-in-a-row", Setup{})
		v := playToTheBrink(c, d, first.V)

		var saves []store.TableRow
		st.onSave(func() {
			row, _ := st.row(tb.Slug())
			saves = append(saves, row)
		})
		c.move(v, "0")
		c.expect("ack")
		d.expect("game-over")
		if len(saves) == 0 {
			t.Fatal("the winning move wasn't saved")
		}
		for i, row := range saves {
			var snap snapshot
			if err := json.Unmarshal(row.State, &snap); err != nil {
				t.Fatal(err)
			}
			g, err := fourinarow.Engine{}.Load(snap.State)
			if err != nil {
				t.Fatal(err)
			}
			if over := g.Result() != nil; over != (snap.Phase == PhaseFinished) || over != (snap.Result != nil) || row.Phase != string(snap.Phase) {
				t.Errorf("save %d of %d has a game with result %+v in a table that is %s", i+1, len(saves), g.Result(), row.Phase)
			}
		}
	})
}

// TestStuckGameIsFinished checks a table stored by an older server that
// died between saving the winning move and saving the end: it is stored
// as still being played, with nobody to move. Loading it ends the game,
// for whoever won it, and counts it once.
func TestStuckGameIsFinished(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		tb, c, d, first := startMembers(t, newStoredRegistry(t, st), "four-in-a-row", Setup{})
		v := playToTheBrink(c, d, first.V)
		stuck := st.clone()
		c.move(v, "0")
		c.expect("ack")

		// What the older server left: the game after the winning move, in
		// a table that hasn't noticed.
		row, _ := st.row(tb.Slug())
		var snap snapshot
		if err := json.Unmarshal(row.State, &snap); err != nil {
			t.Fatal(err)
		}
		snap.Phase, snap.Result, snap.EndedAt, snap.Version = PhasePlaying, nil, time.Time{}, v+1
		data, err := json.Marshal(snap)
		if err != nil {
			t.Fatal(err)
		}
		if err := stuck.SaveTableState(t.Context(), tb.Slug(), string(PhasePlaying), v+1, data, nil); err != nil {
			t.Fatal(err)
		}

		r := newStoredRegistry(t, stuck)
		for range 2 {
			woken, err := r.Get(t.Context(), tb.Slug())
			if err != nil {
				t.Fatal(err)
			}
			over := connect(t, woken, dan).expect("game-over")
			if over.Result.Reason != "finished" || !slices.Equal(over.Result.Winners, []int{0}) {
				t.Fatalf("game over %+v", over.Result)
			}
			if stuck.played(cat.UserID) != 1 || stuck.played(dan.UserID) != 1 {
				t.Fatalf("plays: cat %d, dan %d", stuck.played(cat.UserID), stuck.played(dan.UserID))
			}
			r.Shutdown(t.Context())
			r = newStoredRegistry(t, stuck) // and it stays finished
		}
	})
}

// playToTheBrink plays Four in a Row until c, in seat 0, wins by dropping
// one more piece in column 0, and returns the version to make it at.
func playToTheBrink(c, d *player, v int64) int64 {
	c.t.Helper()
	// Cat stacks column 0 while Dan stacks column 1.
	for i := range 6 {
		p, col := c, "0"
		if i%2 == 1 {
			p, col = d, "1"
		}
		p.move(v, col)
		p.expect("ack")
		v++
	}
	d.drain()
	d.queued = nil
	return v
}

// TestClockAcrossRestart checks that the time a player spent thinking
// before the server stopped is charged to them, and the time it was down
// is not.
func TestClockAcrossRestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		tb, _, _, first := startMembers(t, r, "four-in-a-row", Setup{Clock: &Clock{Initial: 60}})
		if first.Clock == nil || !slices.Equal(first.Clock.Running, []int{0}) {
			t.Fatalf("Cat's clock should run: %+v", first.Clock)
		}
		time.Sleep(10 * time.Second)
		if err := r.Shutdown(t.Context()); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Hour)

		woken, err := newStoredRegistry(t, st).Get(t.Context(), tb.Slug())
		if err != nil {
			t.Fatal(err)
		}
		s := connect(t, woken, cat).expect("state")
		if s.Clock.Left[0] != 50_000 || s.Clock.Left[1] != 60_000 {
			t.Fatalf("Cat thought for ten seconds before the restart: %+v", s.Clock)
		}
	})
}

// TestClockRunsOutAcrossRestart checks that a player whose clock ran out
// just as the server stopped loses on time when it comes back, rather
// than being given their time again.
func TestClockRunsOutAcrossRestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		tb, _, _, _ := startMembers(t, r, "four-in-a-row", Setup{Clock: &Clock{Initial: 30}})
		time.Sleep(29 * time.Second)
		r.Shutdown(t.Context())
		time.Sleep(time.Minute)

		woken, err := newStoredRegistry(t, st).Get(t.Context(), tb.Slug())
		if err != nil {
			t.Fatal(err)
		}
		c := connect(t, woken, cat)
		time.Sleep(2 * time.Second)
		if over := c.latest("game-over"); over.Result.Reason != "timeout" || !slices.Equal(over.Result.Winners, []int{1}) {
			t.Fatalf("Cat had a second left: %+v", over.Result)
		}
	})
}

// TestFailedSaveAtShutdown checks that if the database is away as the
// server stops, the game comes back as of the last move anyone saw: every
// move was saved before it was announced.
func TestFailedSaveAtShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		tb, c, d, first := startMembers(t, r, "four-in-a-row", Setup{})
		c.move(first.V, "3")
		c.expect("ack")
		d.move(first.V+1, "4")
		d.expect("ack")

		st.setFail(true)
		if err := r.Shutdown(t.Context()); err != nil {
			t.Fatal(err)
		}
		st.setFail(false)

		woken, err := newStoredRegistry(t, st).Get(t.Context(), tb.Slug())
		if err != nil {
			t.Fatal(err)
		}
		s := connect(t, woken, cat).expect("state")
		if s.V != first.V+2 || !slices.Equal(s.ToMove, []int{0}) || *s.LastMove != (LastMove{Seat: 1, Move: "4", V: first.V + 2}) {
			t.Fatalf("restored state %+v", s)
		}
	})
}

// TestDatabaseDownWhileLoading checks that a table that can't be loaded
// because the database is away is not reported as gone, and loads once
// the database is back.
func TestDatabaseDownWhileLoading(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		tb, c, _, first := startMembers(t, r, "four-in-a-row", Setup{})
		c.move(first.V, "3")
		c.expect("ack")
		r.Shutdown(t.Context())

		st.setFail(true)
		r2 := newStoredRegistry(t, st)
		_, err := r2.Get(t.Context(), tb.Slug())
		if err == nil || errors.Is(err, ErrNotFound) {
			t.Fatalf("loading with the database away: %v; it must not say the table is gone", err)
		}
		// New tables wait for the database too, so a new slug can't clash
		// with a saved table's.
		if _, err := r2.Create(t.Context(), ann, "four-in-a-row", Setup{}, -1); err == nil {
			t.Fatal("a table was opened without checking its slug is free")
		}

		st.setFail(false)
		woken, err := r2.Get(t.Context(), tb.Slug())
		if err != nil {
			t.Fatal(err)
		}
		if s := connect(t, woken, cat).expect("state"); s.V != first.V+1 {
			t.Fatalf("restored state %+v", s)
		}
	})
}

// TestGuestGamesCarryOnWhileDatabaseDown checks that a game with no
// members, which is never saved, isn't held up by the database.
func TestGuestGamesCarryOnWhileDatabaseDown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		tb, err := r.Create(t.Context(), ann, "four-in-a-row", Setup{}, -1)
		if err != nil {
			t.Fatal(err)
		}
		st.setFail(true)
		tb.Join(t.Context(), bob, -1)
		a, b := connect(t, tb, ann), connect(t, tb, bob)
		b.send(inMsg{Type: msgReady})
		a.send(inMsg{Type: msgStart})
		v := a.expect("state").V
		for i := range 7 {
			p, col := a, "3"
			if i%2 == 1 {
				p, col = b, "4"
			}
			p.move(v, col)
			p.expect("ack")
			v++
		}
		if over := b.expect("game-over"); !slices.Equal(over.Result.Winners, []int{0}) {
			t.Fatalf("game over %+v", over.Result)
		}
	})
}

// TestSlowGameStaysAwakeWhileDatabaseDown checks that a slow game that
// can't be saved doesn't go to sleep, which would lose it, and sleeps
// once the database is back.
func TestSlowGameStaysAwakeWhileDatabaseDown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		tb, c, d, first := startMembers(t, r, "four-in-a-row", Setup{Pace: PaceSlow})
		c.move(first.V, "2")
		c.expect("ack")
		c.disconnect()
		d.disconnect()
		awake := func() bool {
			r.mu.Lock()
			defer r.mu.Unlock()
			return r.tables[tb.Slug()] != nil
		}

		st.setFail(true)
		time.Sleep(sleepAfter + time.Second)
		if !awake() {
			t.Fatal("a slow game that couldn't be saved went to sleep")
		}
		st.setFail(false)
		time.Sleep(sleepAfter + time.Second)
		if awake() {
			t.Fatal("the slow game should sleep once it can be saved")
		}
		woken, err := r.Get(t.Context(), tb.Slug())
		if err != nil {
			t.Fatal(err)
		}
		if s := connect(t, woken, dan).expect("state"); s.V != first.V+1 || !slices.Equal(s.ToMove, []int{1}) {
			t.Fatalf("woken state %+v", s)
		}
	})
}

// TestMoveResentAfterRestart checks that a move sent again after a
// restart, because its ack never arrived, is not played twice: the ids
// of recent moves are saved with the game.
func TestMoveResentAfterRestart(t *testing.T) {
	for _, crash := range []bool{false, true} {
		name := "shutdown"
		if crash {
			name = "crash"
		}
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				st := newMemStore()
				r := newStoredRegistry(t, st)
				tb, c, _, first := startMembers(t, r, "count", Setup{})
				c.send(inMsg{Type: msgMove, V: first.V, Move: "2", MoveID: "m1"})
				c.expect("ack")
				if crash {
					// The server dies with nothing saved since the move.
					st = st.clone()
				} else {
					r.Shutdown(t.Context())
				}

				woken, err := newStoredRegistry(t, st).Get(t.Context(), tb.Slug())
				if err != nil {
					t.Fatal(err)
				}
				c2, d2 := connect(t, woken, cat), connect(t, woken, dan)
				c2.send(inMsg{Type: msgMove, V: first.V, Move: "2", MoveID: "m1"})
				if ack := c2.expect("ack"); ack.V != first.V+1 {
					t.Fatalf("the resent move should be acknowledged, not played: %+v", ack)
				}
				s := d2.latest("state")
				var view struct{ Total, Turn int }
				json.Unmarshal(s.View, &view)
				if s.V != first.V+1 || view.Total != 2 || view.Turn != 1 {
					t.Fatalf("the move was played twice: v%d %+v", s.V, view)
				}
			})
		})
	}
}

// TestPlaysCountedOnceAcrossRestarts checks a member game that the server
// restarts in the middle of, and again after it ends: each member's play
// is counted exactly once.
func TestPlaysCountedOnceAcrossRestarts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		tb, c, _, first := startMembers(t, r, "four-in-a-row", Setup{})
		c.move(first.V, "0")
		c.expect("ack")
		r.Shutdown(t.Context())

		r2 := newStoredRegistry(t, st)
		woken, err := r2.Get(t.Context(), tb.Slug())
		if err != nil {
			t.Fatal(err)
		}
		c2, d2 := connect(t, woken, cat), connect(t, woken, dan)
		d2.send(inMsg{Type: msgResign})
		c2.expect("game-over")
		r2.Shutdown(t.Context())

		woken, err = newStoredRegistry(t, st).Get(t.Context(), tb.Slug())
		if err != nil {
			t.Fatal(err)
		}
		if over := connect(t, woken, dan).expect("game-over"); over.Result.Reason != "resigned" {
			t.Fatalf("game over %+v", over.Result)
		}
		if st.played(cat.UserID) != 1 || st.played(dan.UserID) != 1 {
			t.Fatalf("plays: cat %d, dan %d", st.played(cat.UserID), st.played(dan.UserID))
		}
	})
}

// TestDroppedPlayerReturnsAfterRestart checks a player whose connection
// dropped just before a restart: their seat is held for a minute from
// when the table is back, not from when they dropped.
func TestDroppedPlayerReturnsAfterRestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		tb, _, d, first := startMembers(t, r, "four-in-a-row", Setup{})
		d.disconnect()
		time.Sleep(50 * time.Second) // ten seconds of Dan's minute left
		r.Shutdown(t.Context())
		time.Sleep(5 * time.Minute)

		woken, err := newStoredRegistry(t, st).Get(t.Context(), tb.Slug())
		if err != nil {
			t.Fatal(err)
		}
		c := connect(t, woken, cat)
		time.Sleep(50 * time.Second)
		c.expectNone("game-over")
		d = connect(t, woken, dan)
		c.move(first.V, "3")
		c.expect("ack")
		if s := d.latest("state"); s.Phase != PhasePlaying || !slices.Equal(s.ToMove, []int{1}) {
			t.Fatalf("the game goes on with Dan back: %+v", s)
		}
	})
}
