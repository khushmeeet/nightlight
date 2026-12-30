package table

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/khushmeeet/nightlight/server/internal/auth"
	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/game/fourinarow"
)

// countTo is a tiny game for tests: players take turns adding 1 or 2 to a
// running total, and whoever reaches 10 wins. It allows draws, takes two
// to four players and has a bot.
type countTo struct{}

type countGame struct {
	Total, Turn, Players int
	Winner               int
}

func (countTo) Info() game.Info {
	return game.Info{ID: "count", Name: "Count to Ten", MinPlayers: 2, MaxPlayers: 4, Bots: true, Draws: true}
}
func (countTo) New(n int, _ game.Options, _ *rand.Rand) (game.Game, error) {
	return &countGame{Players: n, Winner: -1}, nil
}
func (countTo) Load(data []byte) (game.Game, error) {
	g := new(countGame)
	return g, json.Unmarshal(data, g)
}
func (countTo) BotMove(game.Game, int, *rand.Rand) string { return "1" }

func (g *countGame) ToMove() []int {
	if g.Winner >= 0 {
		return nil
	}
	return []int{g.Turn}
}
func (g *countGame) Legal(seat int) []string {
	if g.Winner >= 0 || seat != g.Turn {
		return nil
	}
	return []string{"1", "2"}
}
func (g *countGame) Apply(seat int, move string, _ *rand.Rand) error {
	n, _ := strconv.Atoi(move)
	if g.Winner >= 0 || seat != g.Turn || n < 1 || n > 2 {
		return game.ErrIllegal
	}
	if g.Total += n; g.Total >= 10 {
		g.Winner = seat
	} else {
		g.Turn = (g.Turn + 1) % g.Players
	}
	return nil
}
func (g *countGame) View(int) any { return g }
func (g *countGame) Result() *game.Result {
	if g.Winner < 0 {
		return nil
	}
	return &game.Result{Winners: []int{g.Winner}, Reason: "finished"}
}

// drawOnTime is Count to Ten, except that running out of time draws, as
// it can in Chess.
type drawOnTime struct{ countTo }

type drawOnTimeGame struct{ *countGame }

func (drawOnTime) Info() game.Info {
	i := countTo{}.Info()
	i.ID, i.Name = "count-draw", "Count to Ten, drawn on time"
	return i
}

func (drawOnTime) New(n int, opts game.Options, rng *rand.Rand) (game.Game, error) {
	g, err := countTo{}.New(n, opts, rng)
	return drawOnTimeGame{g.(*countGame)}, err
}

func (drawOnTimeGame) DrawsOnTimeout(int) bool { return true }

// countScore is Count to Ten, keeping score of what each player has added,
// as Hearts keeps points. It can't play on without a player, so a game
// someone leaves ends there with whoever is ahead winning.
type countScore struct{ countTo }

type countScoreGame struct {
	*countGame
	Added []int
}

func (countScore) Info() game.Info {
	i := countTo{}.Info()
	i.ID, i.Name = "count-score", "Count to Ten, scored"
	return i
}

func (countScore) New(n int, opts game.Options, rng *rand.Rand) (game.Game, error) {
	g, err := countTo{}.New(n, opts, rng)
	return &countScoreGame{countGame: g.(*countGame), Added: make([]int, n)}, err
}

func (countScore) Load(data []byte) (game.Game, error) {
	g := &countScoreGame{countGame: new(countGame)}
	return g, json.Unmarshal(data, g)
}

func (g *countScoreGame) Apply(seat int, move string, rng *rand.Rand) error {
	before := g.Total
	if err := g.countGame.Apply(seat, move, rng); err != nil {
		return err
	}
	g.Added[seat] += g.Total - before
	return nil
}

func (g *countScoreGame) Standing(seat int) int { return g.Added[seat] }

// countTeams is Count to Ten played in two partnerships, as Spades is:
// even seats against odd ones.
type countTeams struct{ countTo }

type countTeamsGame struct{ *countGame }

func (countTeams) Info() game.Info {
	i := countTo{}.Info()
	i.ID, i.Name, i.Teams = "count-teams", "Count to Ten, in teams", true
	return i
}

func (countTeams) New(n int, opts game.Options, rng *rand.Rand) (game.Game, error) {
	g, err := countTo{}.New(n, opts, rng)
	return countTeamsGame{g.(*countGame)}, err
}

func (countTeamsGame) Team(seat int) int { return seat % 2 }

// countOn is Count to Ten, except that it plays on without a player who
// leaves, as Ludo does. A player who leaves once the count reaches nine
// ends the game, which the next player in wins as if played out: think of
// Yacht, where a player who leaves can leave everyone else's cards full.
type countOn struct{ countTo }

type countOnGame struct {
	*countGame
	Gone []bool
}

func (countOn) Info() game.Info {
	i := countTo{}.Info()
	i.ID, i.Name = "count-on", "Count to Ten, played on"
	return i
}

func (countOn) New(n int, opts game.Options, rng *rand.Rand) (game.Game, error) {
	g, err := countTo{}.New(n, opts, rng)
	return &countOnGame{countGame: g.(*countGame), Gone: make([]bool, n)}, err
}

func (countOn) Load(data []byte) (game.Game, error) {
	g := &countOnGame{countGame: new(countGame)}
	return g, json.Unmarshal(data, g)
}

func (g *countOnGame) Apply(seat int, move string, rng *rand.Rand) error {
	if err := g.countGame.Apply(seat, move, rng); err != nil {
		return err
	}
	for g.Winner < 0 && g.Gone[g.Turn] {
		g.Turn = (g.Turn + 1) % g.Players
	}
	return nil
}

func (g *countOnGame) Drop(seat int, _ *rand.Rand) *game.Result {
	g.Gone[seat] = true
	var left []int
	for i, gone := range g.Gone {
		if !gone {
			left = append(left, i)
		}
	}
	if len(left) == 1 {
		g.Winner = left[0]
		return g.Result()
	}
	for g.Gone[g.Turn] {
		g.Turn = (g.Turn + 1) % g.Players
	}
	if g.Total >= 9 {
		g.Winner = g.Turn
		return g.Result()
	}
	return nil
}

// slowBot is Count to Ten with a bot that takes think to choose a move.
type slowBot struct {
	countTo
	think time.Duration
}

func (slowBot) Info() game.Info {
	i := countTo{}.Info()
	i.ID, i.Name = "slow-count", "Count to Ten, slowly"
	return i
}

func (b slowBot) BotMove(g game.Game, seat int, rng *rand.Rand) string {
	time.Sleep(b.think)
	return b.countTo.BotMove(g, seat, rng)
}

// pickTwo is a tiny game in which everyone moves at once: each player
// secretly picks two numbers from 1 to 3, and the highest total wins.
// Picks stay hidden from the other players.
type pickTwo struct{}

type pickGame struct{ Picks [][]int }

func (pickTwo) Info() game.Info {
	return game.Info{ID: "pick", Name: "Pick Two", MinPlayers: 2, MaxPlayers: 4, Bots: true}
}
func (pickTwo) New(n int, _ game.Options, _ *rand.Rand) (game.Game, error) {
	return &pickGame{Picks: make([][]int, n)}, nil
}
func (pickTwo) Load(data []byte) (game.Game, error) {
	g := new(pickGame)
	return g, json.Unmarshal(data, g)
}
func (pickTwo) BotMove(game.Game, int, *rand.Rand) string { return "1" }

func (g *pickGame) ToMove() []int {
	var out []int
	for i, p := range g.Picks {
		if len(p) < 2 {
			out = append(out, i)
		}
	}
	return out
}
func (g *pickGame) Legal(seat int) []string {
	if len(g.Picks[seat]) >= 2 {
		return nil
	}
	return []string{"1", "2", "3"}
}
func (g *pickGame) Apply(seat int, move string, _ *rand.Rand) error {
	if !slices.Contains(g.Legal(seat), move) {
		return game.ErrIllegal
	}
	n, _ := strconv.Atoi(move)
	g.Picks[seat] = append(g.Picks[seat], n)
	return nil
}
func (g *pickGame) View(seat int) any { return g.Picks[seat] }
func (g *pickGame) Result() *game.Result {
	if len(g.ToMove()) > 0 {
		return nil
	}
	best, winners := 0, []int{}
	for i, p := range g.Picks {
		switch total := p[0] + p[1]; {
		case total > best:
			best, winners = total, []int{i}
		case total == best:
			winners = append(winners, i)
		}
	}
	return &game.Result{Winners: winners, Reason: "finished"}
}
func (g *pickGame) PublicMove(int, string) string { return "?" }

// pickQuietly is Pick Two where nobody may know who has yet to pick.
type pickQuietly struct{ pickTwo }

type quietGame struct{ *pickGame }

func (quietGame) HidesTurns() bool { return true }

func (pickQuietly) Info() game.Info {
	return game.Info{ID: "pick-quietly", Name: "Pick Quietly", MinPlayers: 2, MaxPlayers: 4, Bots: true}
}
func (e pickQuietly) New(n int, o game.Options, rng *rand.Rand) (game.Game, error) {
	g, err := e.pickTwo.New(n, o, rng)
	return quietGame{g.(*pickGame)}, err
}
func (e pickQuietly) Load(data []byte) (game.Game, error) {
	g := quietGame{new(pickGame)}
	return g, json.Unmarshal(data, g.pickGame)
}

var (
	ann = Player{GuestID: "ann", Name: "Ann"}
	bob = Player{GuestID: "bob", Name: "Bob"}
	cat = Player{UserID: 3, Name: "Cat", Handle: "cat"}
)

func newRegistry(t *testing.T) *Registry {
	t.Helper()
	return registryOf(t, fourinarow.Engine{}, countTo{}, pickTwo{}, pickQuietly{}, drawOnTime{}, countOn{}, countScore{}, countTeams{})
}

// registryOf returns a registry offering the given games.
func registryOf(t *testing.T, engines ...game.Engine) *Registry {
	t.Helper()
	r := NewRegistry(game.NewCatalogue(engines...), auth.NewSigner([]byte("0123456789abcdef0123456789abcdef")), Options{})
	// The test's context is cancelled before cleanups run.
	t.Cleanup(func() { r.Shutdown(context.Background()) })
	return r
}

// msg holds the fields of any server message the tests look at.
type msg struct {
	Type      string
	Ref       string
	V         int64
	Reason    string
	Phase     Phase
	Seat      int
	Seats     []SeatInfo
	CanStart  bool
	Legal     []string
	ToMove    []int
	Result    *game.Result
	Connected bool
	HeldUntil *time.Time
	Kind      string
	Status    string
	From      int
	Slug      string
	Token     string
	Clock     *clockMsg
	MoveBy    *time.Time

	TurnsHidden bool
	LastMove    *LastMove
	View        json.RawMessage
}

// player is a connected test client.
type player struct {
	t      *testing.T
	tb     *Table
	c      *client
	queued []msg
	lastV  int64 // the newest version this connection has been sent
}

// versioned are the messages that carry the table's version.
var versioned = map[string]bool{"welcome": true, "lobby": true, "state": true, "ack": true, "reject": true, "game-over": true}

func connect(t *testing.T, tb *Table, p Player) *player {
	t.Helper()
	c := &client{player: p, seat: -1, out: make(chan []byte, 256)}
	if err := tb.call(t.Context(), func() error { return tb.attach(c, "") }); err != nil {
		t.Fatalf("attach %s: %v", p.Name, err)
	}
	return &player{t: t, tb: tb, c: c}
}

func (p *player) send(m inMsg) {
	p.tb.post(func() { p.tb.handle(p.c, m) })
}

func (p *player) move(v int64, move string) {
	p.send(inMsg{Type: msgMove, V: v, Move: move})
}

func (p *player) disconnect() {
	p.tb.post(func() { p.tb.detach(p.c) })
}

// drain collects every message delivered so far, once the table is idle.
func (p *player) drain() []msg {
	synctest.Wait()
	for {
		select {
		case b, ok := <-p.c.out:
			if !ok {
				return p.queued
			}
			var m msg
			if err := json.Unmarshal(b, &m); err != nil {
				p.t.Fatal(err)
			}
			// Versions only go up: a client drops anything older than what it has.
			if versioned[m.Type] {
				if m.V < p.lastV {
					p.t.Fatalf("%s: %s message has version %d after %d", p.c.player.Name, m.Type, m.V, p.lastV)
				}
				p.lastV = m.V
			}
			p.queued = append(p.queued, m)
		default:
			return p.queued
		}
	}
}

// expect returns the next message of type typ, dropping those before it.
func (p *player) expect(typ string) msg {
	p.t.Helper()
	p.drain()
	for i, m := range p.queued {
		if m.Type == typ {
			p.queued = p.queued[i+1:]
			return m
		}
	}
	p.t.Fatalf("%s: no %q message among %v", p.c.player.Name, typ, types(p.queued))
	return msg{}
}

// latest returns the newest message of type typ and clears the queue.
func (p *player) latest(typ string) msg {
	p.t.Helper()
	p.drain()
	for i := len(p.queued) - 1; i >= 0; i-- {
		if m := p.queued[i]; m.Type == typ {
			p.queued = nil
			return m
		}
	}
	p.t.Fatalf("%s: no %q message among %v", p.c.player.Name, typ, types(p.queued))
	return msg{}
}

// expectNone fails if a message of type typ is waiting.
func (p *player) expectNone(typ string) {
	p.t.Helper()
	for _, m := range p.drain() {
		if m.Type == typ {
			p.t.Fatalf("%s: unexpected %q message", p.c.player.Name, typ)
		}
	}
}

func types(ms []msg) []string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = m.Type
	}
	return out
}

// startTwo opens a table of game for ann (host, seat 0) and bob, both
// connected, starts it and returns ann's first state.
func startTwo(t *testing.T, r *Registry, gameID string, setup Setup) (*Table, *player, *player, msg) {
	t.Helper()
	tb, err := r.Create(t.Context(), ann, gameID, setup, -1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tb.Join(t.Context(), bob, -1); err != nil {
		t.Fatal(err)
	}
	a, b := connect(t, tb, ann), connect(t, tb, bob)
	b.send(inMsg{Type: msgReady})
	if l := a.latest("lobby"); !l.CanStart {
		t.Fatal("host should be able to start once bob is ready")
	}
	a.send(inMsg{Type: msgStart})
	st := a.expect("state")
	b.expect("state")
	return tb, a, b, st
}

func TestLobbyToGameOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRegistry(t)
		tb, err := r.Create(t.Context(), ann, "four-in-a-row", Setup{}, -1)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tb.Join(t.Context(), bob, 0); !errors.Is(err, ErrSeatTaken) {
			t.Fatalf("join a taken seat: %v", err)
		}
		if seat, err := tb.Join(t.Context(), bob, -1); err != nil || seat != 1 {
			t.Fatalf("join: seat %d, %v", seat, err)
		}
		if _, err := tb.Join(t.Context(), cat, -1); !errors.Is(err, ErrFull) {
			t.Fatalf("join a full table: %v", err)
		}

		a, b := connect(t, tb, ann), connect(t, tb, bob)
		if w := a.expect("welcome"); w.Seat != 0 || w.Phase != PhaseLobby {
			t.Fatalf("welcome %+v", w)
		}
		if l := a.expect("lobby"); l.CanStart {
			t.Fatal("bob is not ready yet")
		}
		if err := tb.Start(t.Context(), ann); !errors.Is(err, ErrNotReady) {
			t.Fatalf("start before ready: %v", err)
		}
		b.send(inMsg{Type: msgStart, Ref: "s1"})
		if r := b.expect("reject"); r.Reason != "not_host" || r.Ref != "s1" {
			t.Fatalf("non-host start: %+v", r)
		}
		b.send(inMsg{Type: msgReady})
		a.send(inMsg{Type: msgStart})

		st := a.expect("state")
		if st.Phase != PhasePlaying || !slices.Equal(st.ToMove, []int{0}) || len(st.Legal) != 7 {
			t.Fatalf("ann's first state %+v", st)
		}
		if st := b.expect("state"); len(st.Legal) != 0 {
			t.Fatalf("bob may not move yet: %+v", st.Legal)
		}

		// Ann stacks column 3 while Bob plays column 4.
		v := st.V
		for i := range 7 {
			p, col := a, "3"
			if i%2 == 1 {
				p, col = b, "4"
			}
			p.move(v, col)
			p.expect("ack")
			v++
		}
		if st := b.expect("state"); st.Phase != PhaseFinished || len(st.Legal) != 0 {
			t.Fatalf("final state %+v", st)
		}
		over := b.expect("game-over")
		if over.Result == nil || !slices.Equal(over.Result.Winners, []int{0}) || over.Result.Reason != "finished" {
			t.Fatalf("game over %+v", over)
		}

		// The finished table goes away after the rematch window.
		time.Sleep(rematchWindow + time.Second)
		a.expect("closed")
		if _, err := r.Get(t.Context(), tb.Slug()); !errors.Is(err, ErrNotFound) {
			t.Fatalf("table should be gone: %v", err)
		}
	})
}

func TestMoveChecks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, a, b, st := startTwo(t, newRegistry(t), "four-in-a-row", Setup{})
		v := st.V

		b.send(inMsg{Type: msgMove, Ref: "r1", V: v, Move: "0"})
		if r := b.expect("reject"); r.Reason != "not_your_turn" || r.Ref != "r1" {
			t.Fatalf("out of turn: %+v", r)
		}
		a.send(inMsg{Type: msgMove, V: v, Move: "9"})
		if r := a.expect("reject"); r.Reason != "illegal" {
			t.Fatalf("illegal: %+v", r)
		}
		a.send(inMsg{Type: msgMove, V: v - 1, Move: "0"})
		if r := a.expect("reject"); r.Reason != "stale" {
			t.Fatalf("stale: %+v", r)
		}
		a.expect("state") // a stale move is answered with the latest state

		// A move resent after a reconnect is acknowledged, not replayed.
		a.send(inMsg{Type: msgMove, V: v, Move: "0", MoveID: "m1"})
		a.expect("ack")
		a.send(inMsg{Type: msgMove, V: v, Move: "0", MoveID: "m1"})
		if ack := a.expect("ack"); ack.V != v+1 {
			t.Fatalf("duplicate should not bump the version: %+v", ack)
		}
		a.expectNone("reject")
	})
}

func TestBotsFillEmptySeats(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRegistry(t)
		tb, err := r.Create(t.Context(), ann, "four-in-a-row", Setup{FillWithBots: true}, -1)
		if err != nil {
			t.Fatal(err)
		}
		a := connect(t, tb, ann)
		a.send(inMsg{Type: msgStart})
		st := a.expect("state")
		if st.Seats[1].Kind != "bot" || st.Seats[1].Name == "" || !st.Seats[1].Connected {
			t.Fatalf("seat 1 should hold a bot: %+v", st.Seats[1])
		}
		a.move(st.V, "3")
		a.expect("ack")
		time.Sleep(botDelay)
		st = a.latest("state")
		if st.LastMove == nil || st.LastMove.Seat != 1 || !slices.Equal(st.ToMove, []int{0}) {
			t.Fatalf("bot should have replied: %+v", st)
		}
	})
}

// TestLeaverForfeits checks a two-player game, which can't go on without
// either player: one who isn't back within the minute loses.
func TestLeaverForfeits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, a, b, _ := startTwo(t, newRegistry(t), "four-in-a-row", Setup{})
		start := time.Now()
		b.disconnect()
		p := a.expect("presence")
		if p.Seat != 1 || p.Connected || p.HeldUntil == nil || !p.HeldUntil.Equal(start.Add(time.Minute)) {
			t.Fatalf("bob's seat should be held for a minute: %+v", p)
		}
		time.Sleep(gracePeriod - time.Second)
		a.expectNone("game-over")
		time.Sleep(time.Second)
		over := a.expect("game-over")
		if over.Result.Reason != "left" || !slices.Equal(over.Result.Winners, []int{0}) {
			t.Fatalf("bob left, so ann wins: %+v", over.Result)
		}
	})
}

func TestReconnectWithinGrace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tb, a, b, st := startTwo(t, newRegistry(t), "four-in-a-row", Setup{})
		b.disconnect()
		time.Sleep(gracePeriod / 2)
		b = connect(t, tb, bob)
		if p := a.latest("presence"); !p.Connected || p.Seat != 1 {
			t.Fatalf("presence %+v", p)
		}
		time.Sleep(2 * gracePeriod)
		a.expectNone("game-over")
		a.move(st.V, "0")
		a.expect("ack")
	})
}

// TestLeaverIsDropped checks a game that can go on without a player who
// left: it does, and their turns are skipped.
func TestLeaverIsDropped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tb, _ := newRegistry(t).Create(t.Context(), ann, "count-on", Setup{Players: 3}, -1)
		tb.Join(t.Context(), bob, -1)
		tb.Join(t.Context(), cat, -1)
		a, b, c := connect(t, tb, ann), connect(t, tb, bob), connect(t, tb, cat)
		b.send(inMsg{Type: msgReady})
		c.send(inMsg{Type: msgReady})
		a.send(inMsg{Type: msgStart})
		a.move(a.expect("state").V, "1")

		b.disconnect() // on bob's turn
		time.Sleep(gracePeriod)
		st := c.latest("state")
		if s := st.Seats[1]; !s.Out || s.BotPlaying || !slices.Equal(st.ToMove, []int{2}) {
			t.Fatalf("bob is out and it's cat's turn: %+v, to move %v", s, st.ToMove)
		}
		c.move(st.V, "1")
		if st = a.latest("state"); !slices.Equal(st.ToMove, []int{0}) {
			t.Fatalf("bob's turn is skipped: %v", st.ToMove)
		}

		// Bob comes back to watch, but is out for good.
		b = connect(t, tb, bob)
		if st = b.latest("state"); !st.Seats[1].Out || len(st.Legal) != 0 {
			t.Fatalf("bob is still out: %+v", st)
		}

		// When cat leaves too, ann is the last one in and wins.
		c.disconnect()
		time.Sleep(gracePeriod)
		over := a.expect("game-over")
		if over.Result.Reason != "left" || !slices.Equal(over.Result.Winners, []int{0}) {
			t.Fatalf("ann is the last one in: %+v", over.Result)
		}
	})
}

// startThree starts a three-player game of id for Ann, Bob and Cat.
func startThree(t *testing.T, id string) (*Table, *player, *player, *player) {
	t.Helper()
	tb, _ := newRegistry(t).Create(t.Context(), ann, id, Setup{Players: 3}, -1)
	tb.Join(t.Context(), bob, -1)
	tb.Join(t.Context(), cat, -1)
	a, b, c := connect(t, tb, ann), connect(t, tb, bob), connect(t, tb, cat)
	b.send(inMsg{Type: msgReady})
	c.send(inMsg{Type: msgReady})
	a.send(inMsg{Type: msgStart})
	synctest.Wait() // everyone's first state is waiting for them
	return tb, a, b, c
}

// TestLeaverOfABiggerGame checks that when one of three players doesn't
// come back, the game goes on without their seat: no bot plays it, and
// their turns are skipped.
func TestLeaverOfABiggerGame(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, a, b, c := startThree(t, "count-on")
		st := a.latest("state")
		a.move(st.V, "1")
		a.expect("ack")
		b.disconnect()
		time.Sleep(gracePeriod)
		c.expectNone("game-over")
		st = c.latest("state")
		if s := st.Seats[1]; !s.Out || s.BotPlaying || s.Resigned {
			t.Fatalf("bob's seat leaves play, with no bot in it: %+v", s)
		}
		if !slices.Equal(st.ToMove, []int{2}) {
			t.Fatalf("bob's turn passes to cat: %v", st.ToMove)
		}
	})
}

// TestNobodyTakesALeftSeat checks that once a game has started, a seat
// whose player left stays out of play: nobody new can join, at that seat
// or any other, and no bot takes it.
func TestNobodyTakesALeftSeat(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tb, a, b, c := startThree(t, "count-on")
		if _, err := tb.Join(t.Context(), dan, -1); !errors.Is(err, ErrStarted) {
			t.Fatalf("dan joins a game in progress: %v", err)
		}
		b.disconnect()
		time.Sleep(gracePeriod)
		for _, want := range []int{-1, 1} {
			if _, err := tb.Join(t.Context(), dan, want); !errors.Is(err, ErrStarted) {
				t.Fatalf("dan takes a seat (asked for %d) after bob left: %v", want, err)
			}
		}
		st := a.latest("state")
		if s := st.Seats[1]; s.Name != "Bob" || s.Kind != "guest" || !s.Out || s.BotPlaying {
			t.Fatalf("bob's seat stays his, out of play: %+v", s)
		}
		// Play goes on between Ann and Cat, and nobody moves for Bob.
		if !slices.Equal(st.ToMove, []int{0}) {
			t.Fatalf("ann is to move: %v", st.ToMove)
		}
		a.move(st.V, "1")
		a.expect("ack")
		if st = c.latest("state"); !slices.Equal(st.ToMove, []int{2}) {
			t.Fatalf("bob's turn passes to cat: %v", st.ToMove)
		}
		c.move(st.V, "1")
		c.expect("ack")
		if st = a.latest("state"); !slices.Equal(st.ToMove, []int{0}) || !st.Seats[1].Out || st.Seats[1].BotPlaying {
			t.Fatalf("back to ann, with bob's seat still out of play: %+v", st)
		}
	})
}

// TestLeaverOfAGameThatCantGoOn checks that a game that can't play on
// without a player ends when one leaves, won by whoever is ahead among
// the people still playing, never by the leaver.
func TestLeaverOfAGameThatCantGoOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, a, b, c := startThree(t, "count-score")
		st := a.latest("state")
		a.move(st.V, "1") // ann 1
		a.expect("ack")
		b.move(b.latest("state").V, "2") // bob 2, ahead of everyone
		b.expect("ack")
		c.move(c.latest("state").V, "2") // cat 2
		c.expect("ack")
		b.disconnect()
		time.Sleep(gracePeriod)
		over := a.expect("game-over")
		if over.Result.Reason != "left" || !slices.Equal(over.Result.Winners, []int{2}) {
			t.Fatalf("cat is ahead of ann, and bob left, so cat alone wins: %+v", over.Result)
		}
	})
}

// TestLeadersTie checks that people level on points when a game must end
// early share the win.
func TestLeadersTie(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, a, b, _ := startThree(t, "count-score")
		b.disconnect() // before anyone has scored
		time.Sleep(gracePeriod)
		over := a.expect("game-over")
		if over.Result.Reason != "left" || !slices.Equal(over.Result.Winners, []int{0, 2}) {
			t.Fatalf("ann and cat are level, so both win: %+v", over.Result)
		}
	})
}

// TestGraceRunsOutForTwoAtOnce checks that when two players' minutes run
// out together, neither can win the game the first one's leaving ends.
func TestGraceRunsOutForTwoAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, a, b, c := startThree(t, "count-score")
		a.move(a.latest("state").V, "1")
		a.expect("ack")
		b.move(b.latest("state").V, "1")
		b.expect("ack")
		c.move(c.latest("state").V, "2") // cat ahead of everyone
		c.expect("ack")
		b.disconnect()
		c.disconnect()
		time.Sleep(gracePeriod)
		over := a.expect("game-over")
		if over.Result.Reason != "left" || !slices.Equal(over.Result.Winners, []int{0}) {
			t.Fatalf("bob and cat are both gone, so ann alone wins: %+v", over.Result)
		}
	})
}

// TestLeaverLosesForTheirPartner checks that in a team game a player who
// resigns loses for their partner too, though the partner is still
// playing, and the other side wins.
func TestLeaverLosesForTheirPartner(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tb, _ := newRegistry(t).Create(t.Context(), ann, "count-teams", Setup{Players: 4}, -1)
		for _, p := range []Player{bob, cat, dan} {
			if _, err := tb.Join(t.Context(), p, -1); err != nil {
				t.Fatal(err)
			}
		}
		a := connect(t, tb, ann)
		for _, p := range []Player{bob, cat, dan} {
			connect(t, tb, p).send(inMsg{Type: msgReady})
		}
		a.send(inMsg{Type: msgStart})
		a.expect("state")
		a.send(inMsg{Type: msgResign})
		over := a.expect("game-over")
		if over.Result.Reason != "resigned" || !slices.Equal(over.Result.Winners, []int{1, 3}) {
			t.Fatalf("ann resigned, so cat loses with her and bob and dan win: %+v", over.Result)
		}
	})
}

// TestLastPersonStandingWins checks that when two of three players leave,
// the game goes on until the second one's minute runs out, and then the
// one person left wins on their own.
func TestLastPersonStandingWins(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, a, b, c := startThree(t, "count-on")
		b.disconnect()
		time.Sleep(10 * time.Second)
		c.disconnect()
		time.Sleep(gracePeriod - 10*time.Second)
		a.expectNone("game-over") // cat's seat is still held
		time.Sleep(10 * time.Second)
		over := a.expect("game-over")
		if over.Result.Reason != "left" || !slices.Equal(over.Result.Winners, []int{0}) {
			t.Fatalf("ann is the only one left, so she alone wins: %+v", over.Result)
		}
	})
}

// TestNoGameGoesOnWithOnlyBots checks that a player left with only bots
// wins rather than play on against them.
func TestNoGameGoesOnWithOnlyBots(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tb, _ := newRegistry(t).Create(t.Context(), ann, "count-on", Setup{Players: 4, FillWithBots: true}, -1)
		tb.Join(t.Context(), bob, -1)
		a, b := connect(t, tb, ann), connect(t, tb, bob)
		b.send(inMsg{Type: msgReady})
		a.send(inMsg{Type: msgStart})
		a.expect("state")
		b.disconnect()
		time.Sleep(gracePeriod)
		over := a.expect("game-over")
		if over.Result.Reason != "left" || !slices.Equal(over.Result.Winners, []int{0}) {
			t.Fatalf("only bots were left with ann: %+v", over.Result)
		}
	})
}

// TestEveryoneAway checks that when every player is gone, nobody wins by
// leaving last: the table waits to be abandoned.
func TestEveryoneAway(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tb, a, b, _ := startTwo(t, newRegistry(t), "four-in-a-row", Setup{})
		b.disconnect()
		time.Sleep(time.Second)
		a.disconnect()
		time.Sleep(2 * gracePeriod)
		a = connect(t, tb, ann)
		a.expect("welcome")
		if st := a.expect("state"); st.Phase != PhasePlaying {
			t.Fatalf("nobody was there to win: %+v", st)
		}
		// Bob's minute stopped while nobody was there, with a second of it
		// gone, and goes on from ann's return.
		back := time.Now()
		left := gracePeriod - time.Second
		if p := a.latest("presence"); p.Seat != 1 || p.HeldUntil == nil || !p.HeldUntil.Equal(back.Add(left)) {
			t.Fatalf("bob's seat should be held for the rest of his minute: %+v", p)
		}
		time.Sleep(left - time.Second)
		a.expectNone("game-over")
		time.Sleep(time.Second)
		over := a.expect("game-over")
		if over.Result.Reason != "left" || !slices.Equal(over.Result.Winners, []int{0}) {
			t.Fatalf("game over %+v", over.Result)
		}
	})
}

// TestGraceGoesOnAfterALeave checks that a player who leaves a table and
// comes back finds a dropped player's seat held for what was left of their
// minute, not a fresh one.
func TestGraceGoesOnAfterALeave(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tb, a, b, _ := startTwo(t, newRegistry(t), "four-in-a-row", Setup{})
		b.disconnect()
		time.Sleep(20 * time.Second)
		a.disconnect()
		time.Sleep(30 * time.Second)
		a = connect(t, tb, ann)
		back := time.Now()
		left := gracePeriod - 20*time.Second
		if p := a.latest("presence"); p.Seat != 1 || p.HeldUntil == nil || !p.HeldUntil.Equal(back.Add(left)) {
			t.Fatalf("bob's seat should be held for the %v he had left: %+v", left, p)
		}
		time.Sleep(left - time.Second)
		a.expectNone("game-over")
		time.Sleep(time.Second)
		if over := a.expect("game-over"); over.Result.Reason != "left" {
			t.Fatalf("game over %+v", over.Result)
		}
	})
}

// TestRejoinSeesHeldSeats checks that a player who reconnects while others
// are still at the table is told how long a dropped player's seat is held.
func TestRejoinSeesHeldSeats(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tb, _ := newRegistry(t).Create(t.Context(), ann, "count", Setup{Players: 3}, -1)
		tb.Join(t.Context(), bob, -1)
		tb.Join(t.Context(), cat, -1)
		a, b, c := connect(t, tb, ann), connect(t, tb, bob), connect(t, tb, cat)
		b.send(inMsg{Type: msgReady})
		c.send(inMsg{Type: msgReady})
		a.send(inMsg{Type: msgStart})
		a.expect("state")
		b.disconnect()
		dropped := time.Now()
		time.Sleep(10 * time.Second)
		c.disconnect()
		time.Sleep(5 * time.Second)
		c = connect(t, tb, cat)
		held := map[int]time.Time{}
		for _, m := range c.drain() {
			if m.Type == "presence" && m.HeldUntil != nil {
				held[m.Seat] = *m.HeldUntil
			}
		}
		if len(held) != 1 || !held[1].Equal(dropped.Add(gracePeriod)) {
			t.Fatalf("cat should see bob's seat held a minute from when he dropped: %v", held)
		}
	})
}

// TestBothBackAfterEveryoneAway checks that players who all dropped at
// once, say in a network blip, can all come back: the first one back
// doesn't win straight away.
func TestBothBackAfterEveryoneAway(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tb, a, b, st := startTwo(t, newRegistry(t), "four-in-a-row", Setup{})
		a.disconnect()
		b.disconnect()
		time.Sleep(90 * time.Second)
		a = connect(t, tb, ann)
		time.Sleep(time.Second)
		a.expectNone("game-over")
		b = connect(t, tb, bob)
		a.move(st.V, "3")
		a.expect("ack")
		if st := b.latest("state"); st.Phase != PhasePlaying {
			t.Fatalf("the game goes on: %+v", st)
		}
	})
}

// TestGameThatEndsAsAPlayerLeaves checks that a game that ends on its own
// terms when a player leaves isn't reported as ended because they left.
func TestGameThatEndsAsAPlayerLeaves(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tb, _ := newRegistry(t).Create(t.Context(), ann, "count-on", Setup{Players: 3}, -1)
		tb.Join(t.Context(), bob, -1)
		tb.Join(t.Context(), cat, -1)
		a, b, c := connect(t, tb, ann), connect(t, tb, bob), connect(t, tb, cat)
		b.send(inMsg{Type: msgReady})
		c.send(inMsg{Type: msgReady})
		a.send(inMsg{Type: msgStart})
		// 2 + 2 + 2 + 2 + 1 brings the count to nine on cat's turn.
		for i, p := range []*player{a, b, c, a, b} {
			n := "2"
			if i == 4 {
				n = "1"
			}
			p.move(p.latest("state").V, n)
			p.expect("ack")
		}
		c.disconnect()
		time.Sleep(gracePeriod)
		over := a.expect("game-over")
		if over.Result.Reason != "finished" || !slices.Equal(over.Result.Winners, []int{0}) {
			t.Fatalf("the game played out: %+v", over.Result)
		}
	})
}

// TestLeftPlayerCantResign checks that a player who has left a game that
// went on without them can't then end it by resigning.
func TestLeftPlayerCantResign(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tb, _ := newRegistry(t).Create(t.Context(), ann, "count-on", Setup{Players: 3}, -1)
		tb.Join(t.Context(), bob, -1)
		tb.Join(t.Context(), cat, -1)
		a, b, c := connect(t, tb, ann), connect(t, tb, bob), connect(t, tb, cat)
		b.send(inMsg{Type: msgReady})
		c.send(inMsg{Type: msgReady})
		a.send(inMsg{Type: msgStart})
		a.expect("state")
		b.disconnect()
		time.Sleep(gracePeriod)
		st := a.latest("state")
		if !st.Seats[1].Out {
			t.Fatalf("bob is out: %+v", st.Seats[1])
		}
		b = connect(t, tb, bob)
		b.send(inMsg{Type: msgResign})
		if rj := b.expect("reject"); rj.Reason != "not_allowed" {
			t.Fatalf("resign after leaving: %+v", rj)
		}
		a.expectNone("game-over")
		a.move(st.V, "1") // the game goes on without bob
		a.expect("ack")
		if st := c.latest("state"); !slices.Equal(st.ToMove, []int{2}) {
			t.Fatalf("bob's turn is skipped: %v", st.ToMove)
		}
	})
}

// TestResignedPlayerDoesntWin checks that a player who resigned is out
// of the game for good: when another leaves, the one person left wins.
func TestResignedPlayerDoesntWin(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, a, b, c := startThree(t, "count-on")
		a.send(inMsg{Type: msgResign})
		if s := c.latest("state").Seats[0]; !s.Out || !s.Resigned || s.BotPlaying {
			t.Fatalf("ann's seat leaves play, with no bot in it: %+v", s)
		}
		b.disconnect()
		time.Sleep(gracePeriod)
		over := c.expect("game-over")
		if over.Result.Reason != "left" || !slices.Equal(over.Result.Winners, []int{2}) {
			t.Fatalf("bob left and ann resigned, so cat wins: %+v", over.Result)
		}
	})
}

// TestResignInAGameThatCantGoOn checks that resigning from a game that
// can't play on without a player ends it, won by whoever is ahead of the
// rest.
func TestResignInAGameThatCantGoOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, a, b, c := startThree(t, "count-score")
		a.move(a.latest("state").V, "2") // ann 2, ahead
		a.expect("ack")
		b.move(b.latest("state").V, "1")
		b.expect("ack")
		a.send(inMsg{Type: msgResign})
		over := c.expect("game-over")
		if over.Result.Reason != "resigned" || !slices.Equal(over.Result.Winners, []int{1}) {
			t.Fatalf("ann resigned, so bob, ahead of cat, wins: %+v", over.Result)
		}
	})
}

func TestClockRunsOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, a, b, st := startTwo(t, newRegistry(t), "four-in-a-row", Setup{Clock: &Clock{Initial: 60, Increment: 5}})
		if st.Clock == nil || st.Clock.Left[0] != 60_000 || !slices.Equal(st.Clock.Running, []int{0}) {
			t.Fatalf("clock %+v", st.Clock)
		}
		time.Sleep(10 * time.Second)
		a.move(st.V, "3")
		st = b.expect("state")
		if st.Clock.Left[0] != 55_000 || st.Clock.Left[1] != 60_000 {
			t.Fatalf("after ann's move: %+v", st.Clock)
		}
		time.Sleep(60 * time.Second)
		over := a.expect("game-over")
		if over.Result.Reason != "timeout" || !slices.Equal(over.Result.Winners, []int{0}) {
			t.Fatalf("bob should lose on time: %+v", over.Result)
		}
	})
}

func TestResignAndRematch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRegistry(t)
		_, a, b, _ := startTwo(t, r, "four-in-a-row", Setup{})
		a.send(inMsg{Type: msgRematch})
		if rj := a.expect("reject"); rj.Reason != "wrong_phase" {
			t.Fatalf("rematch mid-game: %+v", rj)
		}
		b.send(inMsg{Type: msgResign})
		if over := a.expect("game-over"); over.Result.Reason != "resigned" || over.Result.Winners[0] != 0 {
			t.Fatalf("resign %+v", over.Result)
		}

		b.send(inMsg{Type: msgRematch})
		offerA, offerB := a.expect("offer"), b.expect("offer")
		if offerA.Kind != "rematch" || offerA.Slug == "" || offerA.Slug != offerB.Slug || offerA.From != 1 {
			t.Fatalf("offers %+v %+v", offerA, offerB)
		}
		g, err := auth.NewSigner([]byte("0123456789abcdef0123456789abcdef")).ParseGuest(offerA.Token, time.Now())
		if err != nil || g.Table != offerA.Slug || g.ID != ann.GuestID {
			t.Fatalf("ann's guest token for the rematch: %+v %v", g, err)
		}

		nt, err := r.Get(t.Context(), offerA.Slug)
		if err != nil {
			t.Fatal(err)
		}
		sum, err := nt.Summary(t.Context(), bob)
		if err != nil {
			t.Fatal(err)
		}
		// Seats move round by one, and the one who asked hosts.
		if sum.Phase != PhaseLobby || sum.Seats[0].Name != "Bob" || sum.Seats[1].Name != "Ann" || !sum.Seats[0].Host {
			t.Fatalf("rematch seats %+v", sum.Seats)
		}
	})
}

func TestDrawOffers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, a, b, _ := startTwo(t, newRegistry(t), "count", Setup{})
		a.send(inMsg{Type: msgOfferDraw})
		if o := b.expect("offer"); o.Kind != "draw" || o.Status != "open" || o.From != 0 {
			t.Fatalf("offer %+v", o)
		}
		a.send(inMsg{Type: msgAnswerDraw, Accept: true})
		if rj := a.expect("reject"); rj.Reason != "not_allowed" {
			t.Fatal("you can't accept your own offer")
		}
		b.send(inMsg{Type: msgAnswerDraw, Accept: false})
		if o := a.expect("offer"); o.Status != "declined" {
			t.Fatalf("decline %+v", o)
		}

		b.send(inMsg{Type: msgOfferDraw})
		a.send(inMsg{Type: msgAnswerDraw, Accept: true})
		if over := b.expect("game-over"); over.Result.Reason != "draw" || len(over.Result.Winners) != 0 {
			t.Fatalf("draw %+v", over.Result)
		}
	})
}

func TestResignInThreePlayerGame(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, a, b, c := startThree(t, "count-on")
		a.move(a.latest("state").V, "1")
		a.expect("ack")
		b.send(inMsg{Type: msgResign})
		st := c.latest("state")
		if s := st.Seats[1]; !s.Out || !s.Resigned || s.BotPlaying {
			t.Fatalf("bob's seat leaves play, with no bot in it: %+v", s)
		}
		if !slices.Equal(st.ToMove, []int{2}) {
			t.Fatalf("bob's turn passes to cat: %v", st.ToMove)
		}
		time.Sleep(botDelay)
		c.expectNone("state") // nobody moves for bob
		c.expectNone("game-over")
	})
}

func TestReplacedConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRegistry(t)
		tb, _ := r.Create(t.Context(), ann, "four-in-a-row", Setup{}, -1)
		first := connect(t, tb, ann)
		connect(t, tb, ann)
		if e := first.expect("error"); e.Type != "error" {
			t.Fatal("the old connection should be told")
		}
		if !first.c.closed {
			t.Fatal("the old connection should be closed")
		}
	})
}

func TestLobbyRules(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRegistry(t)
		if _, err := r.Create(t.Context(), ann, "nope", Setup{}, -1); err == nil {
			t.Fatal("unknown game")
		}
		if _, err := r.Create(t.Context(), ann, "four-in-a-row", Setup{Players: 3}, -1); err == nil {
			t.Fatal("too many players")
		}
		if _, err := r.Create(t.Context(), ann, "four-in-a-row", Setup{Pace: PaceSlow}, -1); !errors.Is(err, ErrMembersOnly) {
			t.Fatalf("guests can't host slow games: %v", err)
		}

		tb, _ := r.Create(t.Context(), cat, "count", Setup{Players: 2, Pace: PaceSlow}, -1)
		if _, err := tb.Join(t.Context(), ann, -1); !errors.Is(err, ErrMembersOnly) {
			t.Fatalf("guests can't join slow games: %v", err)
		}
		if err := tb.Configure(t.Context(), ann, Setup{Players: 4}); !errors.Is(err, ErrNotHost) {
			t.Fatalf("configure by non-host: %v", err)
		}
		if err := tb.Configure(t.Context(), cat, Setup{Players: 4}); err != nil {
			t.Fatal(err)
		}
		sum, _ := tb.Summary(t.Context(), cat)
		if len(sum.Seats) != 4 || sum.OpenSeats != 3 || *sum.YourSeat != 0 {
			t.Fatalf("summary after configure %+v", sum)
		}
		if err := tb.Leave(t.Context(), cat); !errors.Is(err, ErrHostLeaving) {
			t.Fatalf("host leaving: %v", err)
		}
		if err := tb.Cancel(t.Context(), cat); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if _, err := r.Get(t.Context(), tb.Slug()); !errors.Is(err, ErrNotFound) {
			t.Fatal("a cancelled table should be gone")
		}
	})
}

func TestIdleLobbyExpires(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRegistry(t)
		tb, _ := r.Create(t.Context(), ann, "four-in-a-row", Setup{}, -1)
		a := connect(t, tb, ann)
		time.Sleep(lobbyIdle + time.Second)
		if c := a.expect("closed"); c.Reason != "expired" {
			t.Fatalf("closed %+v", c)
		}
		if _, err := r.Get(t.Context(), tb.Slug()); !errors.Is(err, ErrNotFound) {
			t.Fatal("an expired table should be gone")
		}
	})
}
