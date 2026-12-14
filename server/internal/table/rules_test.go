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
		if st := b.latest("state"); !st.Seats[0].BotPlaying || st.Seats[1].BotPlaying {
			t.Fatalf("the absent host's seat goes to a bot after the grace period, bob's doesn't: %+v", st.Seats)
		}
	})
}

func TestAbandonment(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRegistry(t)
		// Started with nobody watching: abandoned after abandonAfter, not
		// before, even though the host's grace period ends sooner.
		unwatched, _ := r.Create(t.Context(), ann, "four-in-a-row", Setup{FillWithBots: true}, -1)
		if err := unwatched.Start(t.Context(), ann); err != nil {
			t.Fatal(err)
		}
		// Watched by ann after bob leaves: never abandoned.
		watched, a, b, _ := startTwo(t, r, "four-in-a-row", Setup{})
		b.disconnect()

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

func TestClaimNamesTheSeat(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tb, _ := newRegistry(t).Create(t.Context(), ann, "count", Setup{Players: 3, OnDisconnect: OnDisconnectClaim}, -1)
		tb.Join(t.Context(), bob, -1)
		tb.Join(t.Context(), cat, -1)
		a, b, c := connect(t, tb, ann), connect(t, tb, bob), connect(t, tb, cat)
		b.send(inMsg{Type: msgReady})
		c.send(inMsg{Type: msgReady})
		a.send(inMsg{Type: msgStart})
		a.expect("state")
		b.disconnect()
		time.Sleep(gracePeriod + time.Second)

		catSeat, bobSeat := 2, 1
		a.send(inMsg{Type: msgClaim, Seat: &catSeat})
		if rj := a.expect("reject"); rj.Reason != "not_allowed" {
			t.Fatalf("cat is still here, so cat's seat can't be claimed: %+v", rj)
		}
		a.send(inMsg{Type: msgClaim, Seat: &bobSeat})
		a.expect("ack")
		if st := c.latest("state"); !st.Seats[1].BotPlaying {
			t.Fatalf("bob's seat was claimed: %+v", st.Seats[1])
		}
	})
}

func TestSlugs(t *testing.T) {
	pattern := regexp.MustCompile(`^[a-z]+-[a-z]+-[1-9][0-9]{1,2}$`)
	for range 2000 {
		if s := newSlug(); !pattern.MatchString(s) {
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
		if s := a.latest("state"); s.LastMove == nil || *s.LastMove != (LastMove{Seat: 0, Move: "3"}) {
			t.Fatalf("Ann sees her own pick: %+v", s.LastMove)
		}
		if s := b.latest("state"); s.LastMove == nil || *s.LastMove != (LastMove{Seat: 0, Move: "?"}) {
			t.Fatalf("Bob sees that Ann picked, not what: %+v", s.LastMove)
		}

		// Games without secrets show everyone the move.
		_, c, d, st := startTwo(t, newRegistry(t), "count", Setup{})
		c.move(st.V, "2")
		if s := d.latest("state"); s.LastMove == nil || *s.LastMove != (LastMove{Seat: 0, Move: "2"}) {
			t.Fatalf("count: %+v", s.LastMove)
		}
	})
}

func TestResigningDoesNotMakeOthersStale(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tb, _ := newRegistry(t).Create(t.Context(), ann, "count", Setup{Players: 3}, -1)
		tb.Join(t.Context(), bob, -1)
		tb.Join(t.Context(), cat, -1)
		a, b, c := connect(t, tb, ann), connect(t, tb, bob), connect(t, tb, cat)
		b.send(inMsg{Type: msgReady})
		c.send(inMsg{Type: msgReady})
		a.send(inMsg{Type: msgStart})
		a.move(a.expect("state").V, "1")
		turn := b.latest("state") // Bob's turn begins

		// Cat resigns and a bot takes Cat's seat. Nothing Bob can act on
		// has changed, so Bob's move still counts.
		c.send(inMsg{Type: msgResign})
		c.expect("ack")
		if s := b.latest("state"); s.V == turn.V || !s.Seats[2].BotPlaying {
			t.Fatalf("after Cat resigns: %+v", s)
		}
		b.move(turn.V, "1")
		b.expect("ack")
	})
}

func TestClockRunsOutInThreePlayerGame(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRegistry(t)
		tb, err := r.Create(t.Context(), ann, "count", Setup{Players: 3, Clock: &Clock{Initial: 30}}, -1)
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
		if !st.Seats[1].BotPlaying || st.LastMove.Seat != 1 || !slices.Equal(st.ToMove, []int{2}) {
			t.Fatalf("a bot should play on for bob, then cat moves: %+v", st)
		}
		// Ann's move, bob's timeout and the bot's move.
		if st.V != first.V+3 {
			t.Fatalf("version %d, want %d", st.V, first.V+3)
		}
		if st.Clock == nil || !slices.Equal(st.Clock.Running, []int{2}) {
			t.Fatalf("only cat's clock runs: %+v", st.Clock)
		}
		c.expectNone("game-over")
	})
}

func TestClaimedSeatCantBeClaimedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRegistry(t)
		tb, err := r.Create(t.Context(), ann, "count", Setup{Players: 3, OnDisconnect: OnDisconnectClaim}, -1)
		if err != nil {
			t.Fatal(err)
		}
		tb.Join(t.Context(), bob, -1)
		tb.Join(t.Context(), cat, -1)
		a, b, c := connect(t, tb, ann), connect(t, tb, bob), connect(t, tb, cat)
		b.send(inMsg{Type: msgReady})
		c.send(inMsg{Type: msgReady})
		a.send(inMsg{Type: msgStart})
		a.expect("state")

		b.disconnect()
		time.Sleep(gracePeriod)
		a.send(inMsg{Type: msgClaim})
		st := c.latest("state")
		if s := st.Seats[1]; !s.BotPlaying || s.Claimable {
			t.Fatalf("a bot plays on for bob, whose seat can't be claimed again: %+v", s)
		}
		c.send(inMsg{Type: msgClaim})
		if rej := c.expect("reject"); rej.Reason != "not_allowed" {
			t.Fatalf("second claim: %+v", rej)
		}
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

// TestClockWhileABotStandsIn checks an absent player's clock: it runs
// through the grace period, stops while a bot plays for them, and starts
// again when they come back.
func TestClockWhileABotStandsIn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tb, a, b, st := startTwo(t, newRegistry(t), "four-in-a-row", Setup{Clock: &Clock{Initial: 300}})
		a.move(st.V, "0")
		b.disconnect()
		time.Sleep(gracePeriod + botDelay)
		st = a.latest("state")
		if !st.Seats[1].BotPlaying || st.LastMove.Seat != 1 || st.Clock.Left[1] != 180_000 {
			t.Fatalf("bob's clock should stop when the bot takes over: %+v, %+v", st.LastMove, st.Clock)
		}

		a.move(st.V, "0")
		time.Sleep(botDelay / 2)
		b = connect(t, tb, bob)
		time.Sleep(10 * time.Second)
		st = b.latest("state")
		b.move(st.V, "1")
		st = a.latest("state")
		if st.LastMove.Seat != 1 || st.Clock.Left[1] != 170_000 || st.Clock.Left[0] != 300_000 {
			t.Fatalf("bob's clock should run only from his return: %+v, %+v", st.LastMove, st.Clock)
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
