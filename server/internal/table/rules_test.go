package table

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestSetupLimits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRegistry(t)
		const clockRange = "Give each player between 30 seconds and 3 hours."
		const incrementRange = "Add between 0 and 60 seconds a move."
		for _, c := range []struct {
			game  string
			setup Setup
			seat  int
			want  string // the error, or "" if the table opens
		}{
			{"four-in-a-row", Setup{Players: 3}, -1, "Four in a Row is for 2 players."},
			{"count", Setup{Players: 5}, -1, "Count to Ten is for 2 to 4 players."},
			{"count", Setup{Clock: &Clock{Initial: 29}}, -1, clockRange},
			{"count", Setup{Clock: &Clock{Initial: 30}}, -1, ""},
			{"count", Setup{Clock: &Clock{Initial: 3 * 60 * 60}}, -1, ""},
			{"count", Setup{Clock: &Clock{Initial: 3*60*60 + 1}}, -1, clockRange},
			{"count", Setup{Clock: &Clock{Initial: 60, Increment: -1}}, -1, incrementRange},
			{"count", Setup{Clock: &Clock{Initial: 60, Increment: 60}}, -1, ""},
			{"count", Setup{Clock: &Clock{Initial: 60, Increment: 61}}, -1, incrementRange},
			{"count", Setup{}, 2, "There is no seat 3."},
			{"count", Setup{Players: 3}, 2, ""},
		} {
			tb, err := r.Create(t.Context(), ann, c.game, c.setup, c.seat)
			if got := errText(err); got != c.want {
				t.Errorf("%s %+v, seat %d: got %q, want %q", c.game, c.setup, c.seat, got, c.want)
				continue
			}
			if err == nil && c.seat >= 0 {
				if sum, _ := tb.Summary(t.Context(), ann); *sum.YourSeat != c.seat {
					t.Errorf("host should sit at seat %d, not %d", c.seat, *sum.YourSeat)
				}
			}
		}
	})
}

func TestJoinSeats(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tb, _ := newRegistry(t).Create(t.Context(), ann, "count", Setup{Players: 3}, -1)
		if seat, err := tb.Join(t.Context(), ann, -1); err != nil || seat != 0 {
			t.Fatalf("joining again should keep ann's seat: %d, %v", seat, err)
		}
		if _, err := tb.Join(t.Context(), bob, 3); errText(err) != "There is no seat 4." {
			t.Fatalf("seat out of range: %v", err)
		}
		if seat, err := tb.Join(t.Context(), bob, 2); err != nil || seat != 2 {
			t.Fatalf("choosing a seat: %d, %v", seat, err)
		}
		if _, err := tb.Join(t.Context(), cat, 2); !errors.Is(err, ErrSeatTaken) {
			t.Fatalf("taken seat: %v", err)
		}
		if sum, _ := tb.Summary(t.Context(), ann); sum.OpenSeats != 1 {
			t.Fatalf("everyone sits once: %+v", sum.Seats)
		}
	})
}

// TestHostRemovesAPlayer takes a seat back from someone who isn't coming,
// so that the others can start without them.
func TestHostRemovesAPlayer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		tb, _ := r.Create(t.Context(), cat, "count", Setup{Players: 3, FillWithBots: true}, -1)
		tb.Join(t.Context(), dan, -1)
		tb.Join(t.Context(), ann, -1)
		c, d, a := connect(t, tb, cat), connect(t, tb, dan), connect(t, tb, ann)
		a.send(inMsg{Type: msgReady})
		synctest.Wait()

		for _, tt := range []struct {
			what string
			by   Player
			seat int
			name string
			want error
		}{
			{"by a guest", ann, 1, "Dan", ErrNotHost},
			{"by a player of themselves", dan, 1, "Dan", ErrNotHost},
			{"of the host", cat, 0, "Cat", ErrHostLeaving},
			{"of someone else by now", cat, 1, "Bob", ErrSeatChanged},
			{"of a seat that isn't there", cat, 3, "Dan", ErrSeatChanged},
			{"of a seat that isn't there", cat, -1, "Dan", ErrSeatChanged},
		} {
			if err := tb.Remove(t.Context(), tt.by, tt.seat, tt.name); !errors.Is(err, tt.want) {
				t.Errorf("removal %s: %v, not %v", tt.what, err, tt.want)
			}
		}
		c.send(inMsg{Type: msgStart})
		if rj := c.expect("reject"); rj.Reason != "not_ready" {
			t.Fatalf("starting without Dan: %+v", rj)
		}

		if err := tb.Remove(t.Context(), cat, 1, "Dan"); err != nil {
			t.Fatal(err)
		}
		if m := d.expect("closed"); m.Reason != "removed" {
			t.Errorf("Dan is told %q", m.Reason)
		}
		l := a.latest("lobby")
		if l.Seats[1].Kind != "open" || !l.Seats[2].Ready || !l.CanStart {
			t.Errorf("the others see %+v, can start: %v", l.Seats, l.CanStart)
		}
		if err := tb.Remove(t.Context(), cat, 1, "Dan"); !errors.Is(err, ErrSeatChanged) {
			t.Errorf("removing Dan twice: %v", err)
		}
		if slugs, _ := r.PlayerTables(t.Context(), dan); len(slugs) != 0 {
			t.Errorf("Dan still has the table among theirs: %+v", slugs)
		}

		c.send(inMsg{Type: msgStart})
		if s := a.expect("state"); s.Phase != PhasePlaying || s.Seats[1].Kind != "bot" {
			t.Fatalf("the game starts with a bot in Dan's seat: %+v", s)
		}
		if err := tb.Remove(t.Context(), cat, 2, "Ann"); !errors.Is(err, ErrStarted) {
			t.Errorf("removing a player during the game: %v", err)
		}
	})
}

// TestRematchWithoutSomeone removes a player who doesn't come to the
// rematch, which used to keep the others waiting for good. Someone who was
// removed can still join again, if there is room.
func TestRematchWithoutSomeone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newStoredRegistry(t, newMemStore())
		tb, c, d, _ := startMembers(t, r, "four-in-a-row", Setup{FillWithBots: true})
		d.send(inMsg{Type: msgResign})
		c.expect("game-over")
		d.disconnect()
		c.send(inMsg{Type: msgRematch})
		next, err := r.Get(t.Context(), c.expect("offer").Slug)
		if err != nil {
			t.Fatal(err)
		}
		if next == tb {
			t.Fatal("the rematch is the same table")
		}
		c2 := connect(t, next, cat)
		l := c2.expect("lobby")
		dans := slices.IndexFunc(l.Seats, func(s SeatInfo) bool { return s.Name == "Dan" })
		if l.CanStart || dans < 0 {
			t.Fatalf("the rematch waits for Dan: %+v", l)
		}
		if err := next.Remove(t.Context(), cat, dans, "Dan"); err != nil {
			t.Fatal(err)
		}
		if l := c2.latest("lobby"); !l.CanStart {
			t.Fatalf("the rematch still can't start: %+v", l)
		}
		if seat, err := next.Join(t.Context(), dan, -1); err != nil || seat != dans {
			t.Fatalf("Dan comes after all: %d, %v", seat, err)
		}
	})
}

func TestConfigureRules(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tb, _ := newRegistry(t).Create(t.Context(), cat, "count", Setup{Players: 3}, -1)
		tb.Join(t.Context(), ann, 2)
		c, a := connect(t, tb, cat), connect(t, tb, ann)
		a.send(inMsg{Type: msgReady})
		synctest.Wait()

		if err := tb.Configure(t.Context(), cat, Setup{Players: 2}); errText(err) != "Seat 3 is taken, so the table needs at least 3 seats." {
			t.Fatalf("shrinking past a taken seat: %v", err)
		}
		if err := tb.Configure(t.Context(), cat, Setup{Players: 3, Pace: PaceSlow}); !errors.Is(err, ErrMembersOnly) {
			t.Fatalf("slow with a guest seated: %v", err)
		}
		if err := tb.Configure(t.Context(), cat, Setup{Players: 4}); err != nil {
			t.Fatal(err)
		}
		l := c.latest("lobby")
		host, open, guest := l.Seats[0], l.Seats[1], l.Seats[2]
		if !host.Ready || guest.Ready {
			t.Errorf("a new setup needs everyone but the host to be ready again: %+v %+v", host, guest)
		}
		if !host.Host || open.Host || guest.Host {
			t.Errorf("only the host's seat is marked host: %+v", l.Seats)
		}
		if !host.Connected || !guest.Connected || open.Connected {
			t.Errorf("connected flags: %+v", l.Seats)
		}

		// Once the guest has gone, the table can turn slow.
		if err := tb.Leave(t.Context(), ann); err != nil {
			t.Fatal(err)
		}
		if err := tb.Configure(t.Context(), cat, Setup{Players: 2, Pace: PaceSlow}); err != nil {
			t.Fatalf("slow with members only: %v", err)
		}
	})
}

func TestDisconnects(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRegistry(t)
		tb, _ := r.Create(t.Context(), ann, "four-in-a-row", Setup{}, -1)
		tb.Join(t.Context(), bob, -1)
		a, b := connect(t, tb, ann), connect(t, tb, bob)

		// In a lobby, a guest who leaves is no longer ready.
		b.send(inMsg{Type: msgReady})
		b.disconnect()
		if l := a.latest("lobby"); l.Seats[1].Ready || l.CanStart {
			t.Fatalf("bob left, so bob is not ready: %+v", l.Seats[1])
		}
		// The host stays ready, and a lobby holds no seats.
		b = connect(t, tb, bob)
		b.send(inMsg{Type: msgReady})
		b.drain()
		b.queued = nil
		a.disconnect()
		if p := b.expect("presence"); p.Seat != 0 || p.Connected || p.HeldUntil != nil {
			t.Fatalf("host left the lobby: %+v", p)
		}
		b.expectNone("lobby")
		if sum, _ := tb.Summary(t.Context(), bob); !sum.Seats[0].Ready || !sum.Seats[1].Ready {
			t.Fatalf("readiness after the host left: %+v", sum.Seats)
		}

		// A slow game holds no seat either: there is no grace period.
		_, c, d, _ := startMembers(t, r, "four-in-a-row", Setup{Pace: PaceSlow})
		d.disconnect()
		if p := c.expect("presence"); p.Seat != 1 || p.HeldUntil != nil {
			t.Fatalf("slow game: %+v", p)
		}
	})
}

func TestHostStartsWhileAway(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tb, _ := newRegistry(t).Create(t.Context(), ann, "four-in-a-row", Setup{}, -1)
		tb.Join(t.Context(), bob, -1)
		b := connect(t, tb, bob)
		b.send(inMsg{Type: msgReady})
		synctest.Wait()
		// The host starts from the web page, without a live connection.
		if err := tb.Start(t.Context(), ann); err != nil {
			t.Fatal(err)
		}
		time.Sleep(gracePeriod + time.Second)
		over := b.expect("game-over")
		if over.Result.Reason != "left" || !slices.Equal(over.Result.Winners, []int{1}) {
			t.Fatalf("the host never came, so bob wins: %+v", over.Result)
		}
	})
}

func TestAbandonment(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRegistry(t)
		// Started with nobody watching: abandoned after abandonAfter, not
		// before, and nobody wins by the host's grace period ending.
		unwatched, _ := r.Create(t.Context(), ann, "four-in-a-row", Setup{FillWithBots: true}, -1)
		if err := unwatched.Start(t.Context(), ann); err != nil {
			t.Fatal(err)
		}
		// Watched by ann, playing a bot that waits for her: never
		// abandoned.
		watched, _ := r.Create(t.Context(), ann, "four-in-a-row", Setup{FillWithBots: true}, -1)
		a := connect(t, watched, ann)
		a.send(inMsg{Type: msgStart})

		time.Sleep(abandonAfter - time.Second)
		if _, err := r.Get(t.Context(), unwatched.Slug()); err != nil {
			t.Fatal("abandoned too early")
		}
		time.Sleep(2 * time.Second)
		if _, err := r.Get(t.Context(), unwatched.Slug()); !errors.Is(err, ErrNotFound) {
			t.Fatal("a game nobody watches is abandoned")
		}
		time.Sleep(time.Hour)
		a.expectNone("closed")
		if sum, err := watched.Summary(t.Context(), ann); err != nil || sum.Phase != PhasePlaying {
			t.Fatalf("a watched game stays: %+v, %v", sum.Phase, err)
		}
	})
}

func TestClockBeatsLaterDeadlines(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, a, b, _ := startTwo(t, newRegistry(t), "four-in-a-row", Setup{Clock: &Clock{Initial: 30}})
		b.disconnect() // bob's grace period ends long after ann's clock
		time.Sleep(31 * time.Second)
		over := a.expect("game-over")
		if over.Result.Reason != "timeout" || !slices.Equal(over.Result.Winners, []int{1}) {
			t.Fatalf("ann should lose on time at 30s: %+v", over.Result)
		}
	})
}

func TestTimeoutCanDraw(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRegistry(t)
		_, a, _, _ := startTwo(t, r, "count-draw", Setup{Clock: &Clock{Initial: 30}})
		time.Sleep(31 * time.Second)
		over := a.expect("game-over")
		if over.Result.Reason != "timeout" || len(over.Result.Winners) != 0 {
			t.Fatalf("running out of time should draw in this game: %+v", over.Result)
		}

		// Resigning still loses.
		_, a, _, _ = startTwo(t, r, "count-draw", Setup{Clock: &Clock{Initial: 30}})
		a.send(inMsg{Type: msgResign})
		over = a.expect("game-over")
		if over.Result.Reason != "resigned" || !slices.Equal(over.Result.Winners, []int{1}) {
			t.Fatalf("resigning: %+v", over.Result)
		}
	})
}

func TestDrawRules(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRegistry(t)
		_, a, _, _ := startTwo(t, r, "four-in-a-row", Setup{})
		a.send(inMsg{Type: msgOfferDraw})
		if rj := a.expect("reject"); rj.Reason != "not_allowed" {
			t.Fatalf("Four in a Row has no draw offers: %+v", rj)
		}

		tb, a, b, _ := startTwo(t, r, "count", Setup{})
		for _, accept := range []bool{true, false} {
			b.send(inMsg{Type: msgAnswerDraw, Accept: accept})
			if rj := b.expect("reject"); rj.Reason != "not_allowed" {
				t.Fatalf("answering when nothing is offered: %+v", rj)
			}
		}
		a.send(inMsg{Type: msgOfferDraw})
		a.expect("ack")
		a.send(inMsg{Type: msgOfferDraw})
		if rj := a.expect("reject"); rj.Reason != "not_allowed" {
			t.Fatalf("one offer at a time: %+v", rj)
		}
		// Someone who reconnects is shown the open offer.
		if o := connect(t, tb, bob).expect("offer"); o.Kind != "draw" || o.Status != "open" || o.From != 0 {
			t.Fatalf("offer after reconnecting: %+v", o)
		}
	})
}

func TestReconnectAfterGameOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tb, a, _, _ := startTwo(t, newRegistry(t), "count", Setup{})
		connect(t, tb, bob).expectNone("game-over")

		a.send(inMsg{Type: msgResign})
		a.expect("game-over")
		b := connect(t, tb, bob)
		b.expect("game-over")
		b.expectNone("offer") // nobody has asked for a rematch yet

		a.send(inMsg{Type: msgRematch})
		synctest.Wait()
		if o := connect(t, tb, bob).expect("offer"); o.Kind != "rematch" || o.Slug == "" {
			t.Fatalf("rematch offer after reconnecting: %+v", o)
		}
	})
}

func TestOnlyStaleRejectsResendState(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, a, b, st := startTwo(t, newRegistry(t), "count", Setup{})
		b.drain()
		b.queued = nil
		b.move(st.V, "1") // not bob's turn
		if rj := b.expect("reject"); rj.Reason == "stale" {
			t.Fatalf("reject %+v", rj)
		}
		b.expectNone("state")

		a.move(st.V-1, "1")
		if rj := a.expect("reject"); rj.Reason != "stale" {
			t.Fatalf("reject %+v", rj)
		}
		if s := a.expect("state"); s.V != st.V {
			t.Fatalf("a stale move gets the latest state: %+v", s)
		}
	})
}

func TestMoveIDs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tb, a, b, st := startTwo(t, newRegistry(t), "count", Setup{})
		move := func(p *player, v int64, id string) {
			p.send(inMsg{Type: msgMove, V: v, Move: "1", MoveID: id})
		}

		// A refused move's id is not remembered, so the retry is played.
		a.send(inMsg{Type: msgMove, V: st.V, Move: "5", MoveID: "a1"})
		if rj := a.expect("reject"); rj.Reason != "illegal" {
			t.Fatalf("reject %+v", rj)
		}
		move(a, st.V, "a1")
		a.expect("ack")
		s := b.latest("state")
		if s.LastMove == nil || s.LastMove.Seat != 0 {
			t.Fatalf("the retry should be played: %+v", s)
		}

		// The last 32 ids are remembered: fill up to 31, and one more move
		// makes 32, with a1 the oldest.
		tb.call(t.Context(), func() error {
			for i := range recentMoveIDs - 2 {
				tb.moveIDs = append(tb.moveIDs, fmt.Sprint("old", i))
			}
			return nil
		})
		move(b, s.V, "b1")
		b.expect("ack")
		s = a.latest("state")
		move(a, s.V, "a1")
		a.expect("ack")
		b.expectNone("state") // a1 is remembered, so sending it again does nothing

		// One more, and a1 is forgotten: a move with that id is a new move.
		move(a, s.V, "a2")
		a.expect("ack")
		s = b.latest("state")
		move(b, s.V, "a1")
		b.expect("ack")
		if s2 := a.latest("state"); s2.V != s.V+1 {
			t.Fatalf("a forgotten id is a new move: v%d after v%d", s2.V, s.V)
		}
	})
}

func TestSlugs(t *testing.T) {
	pattern := regexp.MustCompile(`^[a-z]+-[a-z]+-[1-9][0-9]{1,2}$`)
	for range 2000 {
		if s := newSlug(randomSeed()); !pattern.MatchString(s) {
			t.Fatalf("slug %q", s)
		}
	}
}

func TestMoveWithdrawsDrawOffer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, a, b, st := startTwo(t, newRegistry(t), "count", Setup{})
		a.send(inMsg{Type: msgOfferDraw})
		a.expect("ack")
		b.expect("offer")
		a.move(st.V, "1") // playing on takes the offer back
		a.expect("ack")
		b.send(inMsg{Type: msgAnswerDraw, Accept: true})
		if rj := b.expect("reject"); rj.Reason != "not_allowed" {
			t.Fatalf("accepting an offer made before a move: %+v", rj)
		}
		a.send(inMsg{Type: msgOfferDraw})
		a.expect("ack") // and a new one can be made
	})
}

func TestPlayersMovingAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, a, b, st := startTwo(t, newRegistry(t), "pick", Setup{})
		if !slices.Equal(st.ToMove, []int{0, 1}) {
			t.Fatalf("both should move: %v", st.ToMove)
		}

		// Ann's pick doesn't make Bob's view stale: his turn began at the
		// start, and nothing he can act on has changed since.
		a.send(inMsg{Type: msgMove, V: st.V, Move: "3", MoveID: "a1"})
		a.expect("ack")
		b.send(inMsg{Type: msgMove, V: st.V, Move: "2", MoveID: "b1"})
		b.expect("ack")

		// A second click from that same view is stale for Ann, though:
		// her own pick changed it.
		a.send(inMsg{Type: msgMove, V: st.V, Move: "3", MoveID: "a2"})
		if rj := a.expect("reject"); rj.Reason != "stale" {
			t.Fatalf("a repeat from an old view: %+v", rj)
		}
		s := a.latest("state")
		a.send(inMsg{Type: msgMove, V: s.V, Move: "3", MoveID: "a2"})
		a.expect("ack")

		// A version the table hasn't reached is stale too.
		s = b.latest("state")
		b.move(s.V+1, "1")
		if rj := b.expect("reject"); rj.Reason != "stale" {
			t.Fatalf("a version from the future: %+v", rj)
		}
		b.move(s.V, "1")
		b.expect("ack")
		if over := a.expect("game-over"); !slices.Equal(over.Result.Winners, []int{0}) {
			t.Fatalf("game over %+v", over.Result)
		}
	})
}

func TestSecretMoves(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, a, b, st := startTwo(t, newRegistry(t), "pick", Setup{})
		a.move(st.V, "3")
		if s := a.latest("state"); s.LastMove == nil || *s.LastMove != (LastMove{Seat: 0, Move: "3", V: st.V + 1}) {
			t.Fatalf("Ann sees her own pick: %+v", s.LastMove)
		}
		if s := b.latest("state"); s.LastMove == nil || *s.LastMove != (LastMove{Seat: 0, Move: "?", V: st.V + 1}) {
			t.Fatalf("Bob sees that Ann picked, not what: %+v", s.LastMove)
		}

		// Games without secrets show everyone the move.
		_, c, d, st := startTwo(t, newRegistry(t), "count", Setup{})
		c.move(st.V, "2")
		if s := d.latest("state"); s.LastMove == nil || *s.LastMove != (LastMove{Seat: 0, Move: "2", V: st.V + 1}) {
			t.Fatalf("count: %+v", s.LastMove)
		}
	})
}

func TestResigningDoesNotMakeOthersStale(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tb, _ := newRegistry(t).Create(t.Context(), ann, "count-on", Setup{Players: 3}, -1)
		tb.Join(t.Context(), bob, -1)
		tb.Join(t.Context(), cat, -1)
		a, b, c := connect(t, tb, ann), connect(t, tb, bob), connect(t, tb, cat)
		b.send(inMsg{Type: msgReady})
		c.send(inMsg{Type: msgReady})
		a.send(inMsg{Type: msgStart})
		a.move(a.expect("state").V, "1")
		turn := b.latest("state") // Bob's turn begins

		// Cat resigns and Cat's seat leaves play. Nothing Bob can act on
		// has changed, so Bob's move still counts.
		c.send(inMsg{Type: msgResign})
		c.expect("ack")
		if s := b.latest("state"); s.V == turn.V || !s.Seats[2].Out {
			t.Fatalf("after Cat resigns: %+v", s)
		}
		b.move(turn.V, "1")
		b.expect("ack")
	})
}

func TestClockRunsOutInThreePlayerGame(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRegistry(t)
		tb, err := r.Create(t.Context(), ann, "count-on", Setup{Players: 3, Clock: &Clock{Initial: 30}}, -1)
		if err != nil {
			t.Fatal(err)
		}
		tb.Join(t.Context(), bob, -1)
		tb.Join(t.Context(), cat, -1)
		a, b, c := connect(t, tb, ann), connect(t, tb, bob), connect(t, tb, cat)
		b.send(inMsg{Type: msgReady})
		c.send(inMsg{Type: msgReady})
		a.send(inMsg{Type: msgStart})
		first := a.expect("state")

		a.move(first.V, "1")
		time.Sleep(31 * time.Second) // bob's clock runs out
		st := c.latest("state")
		if !st.Seats[1].Out || st.Seats[1].BotPlaying || !slices.Equal(st.ToMove, []int{2}) {
			t.Fatalf("bob's seat should leave play, then cat moves: %+v", st)
		}
		// Ann's move and bob's timeout.
		if st.V != first.V+2 {
			t.Fatalf("version %d, want %d", st.V, first.V+2)
		}
		if st.Clock == nil || !slices.Equal(st.Clock.Running, []int{2}) {
			t.Fatalf("only cat's clock runs: %+v", st.Clock)
		}
		c.expectNone("game-over")
	})
}

// TestBotClockSkipsThePause checks that a bot pays only for its thinking,
// which takes no time here, and not for the pause that paces its moves.
func TestBotClockSkipsThePause(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tb, err := newRegistry(t).Create(t.Context(), ann, "four-in-a-row", Setup{FillWithBots: true, Clock: &Clock{Initial: 30}}, -1)
		if err != nil {
			t.Fatal(err)
		}
		a := connect(t, tb, ann)
		a.send(inMsg{Type: msgStart})
		st := a.expect("state")
		for range 3 {
			time.Sleep(time.Second)
			a.move(st.V, "3")
			if st = a.expect("state"); len(st.Clock.Running) != 0 {
				t.Fatalf("the bot's clock shouldn't run while it waits: %+v", st.Clock)
			}
			time.Sleep(botDelay)
			st = a.latest("state")
			if st.LastMove.Seat != 1 || st.Clock.Left[1] != 30_000 || !slices.Equal(st.Clock.Running, []int{0}) {
				t.Fatalf("after the bot's move: %+v, %+v", st.LastMove, st.Clock)
			}
		}
		if st.Clock.Left[0] != 27_000 {
			t.Fatalf("ann took three seconds: %+v", st.Clock)
		}
	})
}

// TestClockWhileAway checks that an absent player's clock keeps running,
// and that running out of time while away loses on time.
func TestClockWhileAway(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tb, a, b, st := startTwo(t, newRegistry(t), "four-in-a-row", Setup{Clock: &Clock{Initial: 300}})
		a.move(st.V, "0")
		b.disconnect()
		time.Sleep(30 * time.Second)
		b = connect(t, tb, bob)
		st = b.latest("state")
		b.move(st.V, "1")
		if st = a.latest("state"); st.Clock.Left[1] != 270_000 {
			t.Fatalf("bob's clock ran while he was away: %+v", st.Clock)
		}

		_, c, d, st := startTwo(t, newRegistry(t), "four-in-a-row", Setup{Clock: &Clock{Initial: 30}})
		c.move(st.V, "0")
		d.disconnect()
		time.Sleep(31 * time.Second)
		if over := c.expect("game-over"); over.Result.Reason != "timeout" {
			t.Fatalf("dan ran out of time before his minute was up: %+v", over.Result)
		}
	})
}

// TestBotPaysForThinking checks that a bot's thinking time comes off its
// clock, and that a bot can run out of time while it thinks.
func TestBotPaysForThinking(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const think = 2 * time.Second
		tb, err := registryOf(t, slowBot{think: think}).Create(t.Context(), ann, "slow-count", Setup{FillWithBots: true, Clock: &Clock{Initial: 30}}, -1)
		if err != nil {
			t.Fatal(err)
		}
		a := connect(t, tb, ann)
		a.send(inMsg{Type: msgStart})
		a.move(a.expect("state").V, "1")
		time.Sleep(botDelay + think)
		if st := a.latest("state"); st.LastMove.Seat != 1 || st.Clock.Left[1] != 28_000 {
			t.Fatalf("the bot should pay for its two seconds: %+v, %+v", st.LastMove, st.Clock)
		}
	})

	synctest.Test(t, func(t *testing.T) {
		const think = 30 * time.Second // all the bot has
		tb, err := registryOf(t, slowBot{think: think}).Create(t.Context(), ann, "slow-count", Setup{FillWithBots: true, Clock: &Clock{Initial: 30}}, -1)
		if err != nil {
			t.Fatal(err)
		}
		a := connect(t, tb, ann)
		a.send(inMsg{Type: msgStart})
		a.move(a.expect("state").V, "1")
		time.Sleep(botDelay + think)
		over := a.expect("game-over")
		if over.Result.Reason != "timeout" || !slices.Equal(over.Result.Winners, []int{0}) {
			t.Fatalf("the bot should lose on time: %+v", over.Result)
		}
	})
}

// TestHiddenTurns plays a game that keeps secret who is still to move.
// Each player is told only of their own turn, and nothing else they get
// gives the others' away: not the last move, not the time there is for it,
// not the list of their games, and not after a restart either.
func TestHiddenTurns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore()
		r := newStoredRegistry(t, st)
		tb, c, d, first := startMembers(t, r, "pick-quietly", Setup{Pace: PaceSlow})
		if !first.TurnsHidden || !slices.Equal(first.ToMove, []int{0}) || first.MoveBy == nil {
			t.Fatalf("Cat is told of her own turn: %+v", first)
		}
		c.move(first.V, "3")
		c.expect("ack")
		c.move(first.V+1, "2")
		c.expect("ack")

		cats := func(when string, s msg) {
			t.Helper()
			if !s.TurnsHidden || len(s.ToMove) != 0 || s.MoveBy != nil || s.LastMove == nil || *s.LastMove != (LastMove{Seat: 0, Move: "2", V: first.V + 2}) {
				t.Fatalf("%s, Cat has picked, and is told %+v, last move %+v", when, s, s.LastMove)
			}
		}
		dans := func(when string, s msg) {
			t.Helper()
			if !s.TurnsHidden || !slices.Equal(s.ToMove, []int{1}) || s.MoveBy == nil || s.LastMove == nil || *s.LastMove != (LastMove{Seat: -1, V: first.V + 2}) {
				t.Fatalf("%s, Dan is still to pick, and is told %+v, last move %+v", when, s, s.LastMove)
			}
		}
		cats("at once", c.latest("state"))
		dans("at once", d.latest("state"))
		for p, want := range map[Player][]int{cat: nil, dan: {1}} {
			mine, err := r.PlayerTables(t.Context(), p)
			if err != nil || len(mine) != 1 || !slices.Equal(mine[0].ToMove, want) || (mine[0].MoveBy != nil) != (want != nil) {
				t.Fatalf("%s's games say %+v, %v", p.Name, mine, err)
			}
		}

		r.Shutdown(t.Context())
		r = newStoredRegistry(t, st)
		tb, err := r.Get(t.Context(), tb.Slug())
		if err != nil {
			t.Fatal(err)
		}
		c, d = connect(t, tb, cat), connect(t, tb, dan)
		cats("after a restart", c.expect("state"))
		dans("after a restart", d.expect("state"))

		// It is over once everyone has picked, and nothing is hidden.
		d.move(first.V+2, "1")
		d.expect("ack")
		d.move(first.V+3, "1")
		if s := d.latest("state"); s.TurnsHidden || s.Phase != PhaseFinished || !slices.Equal(s.Result.Winners, []int{0}) {
			t.Fatalf("the game is over: %+v", s)
		}
	})
}

// TestHiddenTurnsOnAClock has a clock run while turns are hidden. Only its
// owner sees it run.
func TestHiddenTurnsOnAClock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, a, b, st := startTwo(t, newRegistry(t), "pick-quietly", Setup{Clock: &Clock{Initial: 300}})
		a.move(st.V, "3")
		a.expect("ack")
		a.move(st.V+1, "3")
		a.expect("ack")
		time.Sleep(time.Minute)
		full := (5 * time.Minute).Milliseconds()
		for _, tc := range []struct {
			p       *player
			left    int64 // Bob's, as p sees it
			running []int
		}{{a, full, []int{}}, {b, full - time.Minute.Milliseconds(), []int{1}}} {
			tc.p.send(inMsg{Type: msgSync})
			if cl := tc.p.latest("state").Clock; cl.Left[1] != tc.left || !slices.Equal(cl.Running, tc.running) {
				t.Errorf("a minute in, %s sees %+v", tc.p.c.player.Name, cl)
			}
		}
	})
}
