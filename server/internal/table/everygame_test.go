package table

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/khushmeeet/nightlight/server/internal/auth"
	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/game/catalogue"
)

// These tests drive every game in the catalogue through a real table, as
// two people with bots in the other seats would: they check what the
// runtime does with moves a client was never offered, and with a player
// who drops out and doesn't come back.

// human is one person at the table in a driven game.
type human struct {
	p      *player
	seat   int
	cur    msg  // the newest state
	fresh  bool // cur arrived since this player last acted
	played map[string]bool
	gone   bool
}

// drive plays a game at tb to the end. Ann and, if the game has room,
// Bob pick random legal moves, and before each one try a few moves they
// weren't offered, which must all be refused as illegal without anyone
// hearing of them. When it isn't their turn they now and then try to
// move anyway, which must be refused as not their turn.
//
// If leaveAfter is positive, Bob drops out after that many of his moves
// and never comes back; drive then checks the game goes on without him
// or ends with him not among the winners.
type driver struct {
	t          *testing.T
	tb         *Table
	engine     game.Engine
	info       game.Info
	rng        *rand.Rand
	humans     []*human
	leaveAfter int

	seen     []string // moves anyone has been offered
	seenAt   map[string]bool
	attacks  int // illegal moves refused
	outTurns int // moves out of turn refused
	bobLeft  bool
	bobOut   bool // the game went on without Bob
	// botForBob is set if a bot was ever seen playing Bob's seat.
	botForBob bool
}

// garbageMoves are moves no game offers.
var garbageMoves = []string{"", " ", "null", "-1", "99", "pass ", "PASS", "move:-1", "bid:-1", "raise:-5", "8C:X", "e7e8k", "mark:Z99", strings.Repeat("x", 3000), "💥"}

func (d *driver) remember(moves []string) {
	for _, m := range moves {
		if !d.seenAt[m] {
			d.seenAt[m] = true
			d.seen = append(d.seen, m)
		}
	}
}

// illegalFor lists a few moves h may not make now: other people's moves,
// moves offered earlier, near misses of its own and garbage.
func (d *driver) illegalFor(h *human) []string {
	var out []string
	add := func(m string) {
		if !slices.Contains(h.cur.Legal, m) && !strings.HasPrefix(m, "offer:") && !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	for _, o := range d.humans {
		if o != h && len(o.cur.Legal) > 0 {
			add(o.cur.Legal[d.rng.IntN(len(o.cur.Legal))])
		}
	}
	for range 2 {
		if len(d.seen) > 0 {
			add(d.seen[d.rng.IntN(len(d.seen))])
		}
	}
	m := h.cur.Legal[d.rng.IntN(len(h.cur.Legal))]
	add(m + " ")
	add(strings.ToUpper(m) + "x")
	add("0" + m)
	add(garbageMoves[d.rng.IntN(len(garbageMoves))])
	return out
}

// botMove is the move the game's bot would make for seat now.
func (d *driver) botMove(seat int) string {
	d.t.Helper()
	m, err := do(d.t.Context(), d.tb, func() (string, error) {
		return d.engine.BotMove(d.tb.game, seat, rand.New(rand.NewPCG(uint64(d.tb.version), 5))), nil
	})
	if err != nil {
		d.t.Fatal(err)
	}
	return m
}

// acked takes the ack for h's move out of its queue, leaving the state
// that came with it to be read.
func (d *driver) acked(h *human, move string) {
	d.t.Helper()
	q := h.p.drain()
	i := slices.IndexFunc(q, func(m msg) bool { return m.Ref == "ok" })
	if i < 0 || q[i].Type != "ack" {
		d.t.Fatalf("%s's move %q got %+v", h.p.c.player.Name, move, q)
	}
	h.p.queued = slices.Delete(q, i, i+1)
}

// only returns the one message p was sent since its queue was last
// cleared, failing if there were others.
func (d *driver) only(p *player, what string) msg {
	d.t.Helper()
	got := p.drain()
	p.queued = nil
	if len(got) != 1 {
		d.t.Fatalf("%s: %s got %v, want a single reply", what, p.c.player.Name, types(got))
	}
	return got[0]
}

// quiet fails if anyone but except was sent anything.
func (d *driver) quiet(except *human, what string) {
	d.t.Helper()
	for _, o := range d.humans {
		if o != except && !o.gone {
			if got := o.p.drain(); len(got) > 0 {
				d.t.Fatalf("%s: %s heard %v", what, o.p.c.player.Name, types(got))
			}
		}
	}
}

func (d *driver) run() *game.Result {
	t := d.t
	moves := 0
	for step := range 30_000 {
		// Take in what everyone has been sent.
		var over *game.Result
		for _, h := range d.humans {
			if h.gone {
				continue
			}
			for _, m := range h.p.drain() {
				switch m.Type {
				case "state":
					h.cur, h.fresh = m, true
					d.remember(m.Legal)
					if lm := m.LastMove; lm != nil && lm.Seat == h.seat && !h.played[lm.Move] {
						t.Fatalf("%s's last move is %q, which %s never played", h.p.c.player.Name, lm.Move, h.p.c.player.Name)
					}
					if d.bobLeft && m.Phase == PhasePlaying && slices.Contains(m.ToMove, 1) && m.Seats[1].Out {
						t.Fatalf("Bob left the game but is to move: %+v", m.ToMove)
					}
					if d.bobLeft && m.Seats[1].Out {
						d.bobOut = true
					}
					if len(m.Seats) > 1 && m.Seats[1].BotPlaying {
						d.botForBob = true
					}
				case "reject":
					t.Fatalf("%s's move was refused: %+v", h.p.c.player.Name, m)
				case "game-over":
					over = m.Result
				}
			}
			h.p.queued = nil
		}
		if over != nil {
			if moves == 0 {
				t.Fatal("nobody moved")
			}
			return over
		}

		// One person acts, then everyone hears about it.
		acted := false
		for _, h := range d.humans {
			if h.gone || !h.fresh || h.cur.Phase != PhasePlaying {
				continue
			}
			h.fresh = false
			if len(h.cur.Legal) == 0 {
				// Not h's turn: moving anyway is refused, and changes nothing.
				if len(d.seen) > 0 && d.rng.IntN(4) == 0 {
					m := d.seen[d.rng.IntN(len(d.seen))]
					h.p.send(inMsg{Type: msgMove, Ref: "out", V: h.cur.V, Move: m})
					if r := d.only(h.p, "a move out of turn"); r.Type != "reject" || r.Reason != "not_your_turn" {
						t.Fatalf("%s moved %q out of turn: %+v", h.p.c.player.Name, m, r)
					}
					d.quiet(h, "a move out of turn")
					d.outTurns++
				}
				continue
			}
			for i, m := range d.illegalFor(h) {
				ref := fmt.Sprint("bad", step, "-", i)
				h.p.send(inMsg{Type: msgMove, Ref: ref, V: h.cur.V, Move: m, MoveID: ref})
				r := d.only(h.p, fmt.Sprintf("illegal move %.20q", m))
				if r.Type != "reject" || r.Reason != "illegal" || r.Ref != ref || r.V != h.cur.V {
					t.Fatalf("%s's move %.40q, not among %v: %+v", h.p.c.player.Name, m, h.cur.Legal, r)
				}
				d.quiet(h, fmt.Sprintf("illegal move %.20q", m))
				d.attacks++
			}
			// The refused moves left the turn as it was: the real move,
			// made from the same view, is played. Half the time it is the
			// move a bot would make, so that games come to an end.
			m := h.cur.Legal[d.rng.IntN(len(h.cur.Legal))]
			if d.info.Bots && d.rng.IntN(2) == 0 {
				m = d.botMove(h.seat)
			}
			h.played[m] = true
			h.p.send(inMsg{Type: msgMove, Ref: "ok", V: h.cur.V, Move: m, MoveID: fmt.Sprint("ok", step)})
			d.acked(h, m)
			moves++
			acted = true

			if h.seat == 1 && d.leaveAfter > 0 && len(h.played) >= d.leaveAfter && !d.bobLeft {
				h.p.disconnect()
				h.gone, d.bobLeft = true, true
			}
			break
		}
		if !acted {
			time.Sleep(botDelay) // the bots' turn, or a held seat
		}
	}
	t.Fatalf("no game over after %d moves", moves)
	return nil
}

// driveGame opens a table of info's game for Ann and Bob (Ann alone in a
// one-player game), and Cat too when there are three people, with bots in
// any other seats, and drives it.
func driveGame(t *testing.T, games *game.Catalogue, info game.Info, players, people, leaveAfter int, seed uint64) *driver {
	r := NewRegistry(games, auth.NewSigner([]byte("0123456789abcdef0123456789abcdef")), Options{})
	t.Cleanup(func() { r.Shutdown(context.Background()) })
	tb, err := r.Create(t.Context(), ann, info.ID, Setup{Players: players, FillWithBots: players > people}, -1)
	if err != nil {
		t.Fatal(err)
	}
	engine, _ := games.Lookup(info.ID)
	d := &driver{t: t, tb: tb, engine: engine, info: info, rng: rand.New(rand.NewPCG(seed, uint64(players))), leaveAfter: leaveAfter, seenAt: map[string]bool{}}
	a := connect(t, tb, ann)
	d.humans = append(d.humans, &human{p: a, seat: 0, played: map[string]bool{}})
	if players > 1 {
		if _, err := tb.Join(t.Context(), bob, 1); err != nil {
			t.Fatal(err)
		}
		b := connect(t, tb, bob)
		b.send(inMsg{Type: msgReady})
		d.humans = append(d.humans, &human{p: b, seat: 1, played: map[string]bool{}})
	}
	if people > 2 {
		if _, err := tb.Join(t.Context(), cat, 2); err != nil {
			t.Fatal(err)
		}
		c := connect(t, tb, cat)
		c.send(inMsg{Type: msgReady})
		d.humans = append(d.humans, &human{p: c, seat: 2, played: map[string]bool{}})
	}
	a.send(inMsg{Type: msgStart})
	synctest.Wait()
	for _, h := range d.humans {
		h.p.queued = nil
		for _, m := range h.p.drain() {
			if m.Type == "state" {
				h.cur, h.fresh = m, true
			}
		}
		h.p.queued = nil
		if !h.fresh {
			t.Fatalf("%s got no state at the start", h.p.c.player.Name)
		}
	}
	return d
}

// playersFor is the table size the tests use: two people where the game
// allows, and as few bots as the game needs.
func playersFor(info game.Info) int {
	return min(max(info.MinPlayers, 2), info.MaxPlayers)
}

// TestEveryGameRefusesMovesItDidNotOffer plays each game at a table and,
// on every turn, sends moves that weren't offered first. Each must be
// refused as illegal, with nothing sent to anyone else, and leave the
// turn as it was; moves out of turn are refused too.
func TestEveryGameRefusesMovesItDidNotOffer(t *testing.T) {
	games := catalogue.Games(nil)
	for _, info := range games.Infos() {
		t.Run(info.ID, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d := driveGame(t, games, info, playersFor(info), 2, 0, 1)
				res := d.run()
				if d.attacks == 0 {
					t.Fatal("no illegal moves were tried")
				}
				if len(d.humans) > 1 && d.outTurns == 0 && info.ID != "hearts" && info.ID != "mahjong" {
					t.Log("no moves out of turn were tried")
				}
				t.Logf("%d illegal moves and %d out of turn refused; result %+v", d.attacks, d.outTurns, *res)
			})
		})
	}
}

// droppers are the games that play on without a player who left; the
// others end, won by whoever is ahead.
var droppers = []string{"ludo", "eights", "poker", "dominoes", "yacht", "landlord"}

// TestEveryGameSurvivesALeaver has Bob drop out of each game for good
// partway through. In a team game Bob's side loses and the other wins.
// Otherwise, with Ann the only person left, she wins on her own; with Cat
// there too, games that can go on without Bob do, and the others end with
// Ann or Cat, whoever is ahead, winning. Nobody ever plays Bob's seat for
// him, and he never wins.
func TestEveryGameSurvivesALeaver(t *testing.T) {
	games := catalogue.Games(nil)
	for _, info := range games.Infos() {
		if info.MaxPlayers < 2 {
			continue
		}
		for _, people := range []int{2, 3} {
			if people > info.MaxPlayers {
				continue
			}
			players := max(playersFor(info), people)
			t.Run(fmt.Sprintf("%s/%d people", info.ID, people), func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					d := driveGame(t, games, info, players, people, 1+int(info.ID[0])%4, 2)
					res := d.run()
					if !d.bobLeft {
						t.Fatal("the game ended before Bob could leave")
					}
					if info.Teams {
						// Bob is in seat 1, so the even seats are the other side.
						if res.Reason != "left" || !slices.Equal(res.Winners, []int{0, 2}) {
							t.Fatalf("Bob's side loses, and the other side wins: %+v", *res)
						}
						return
					}
					if people == 2 {
						// The game may also end on its own terms while
						// Bob's seat is still held, as poker can.
						if res.Reason == "left" && !slices.Equal(res.Winners, []int{0}) {
							t.Fatalf("Bob left, so Ann alone wins: %+v", *res)
						}
						return
					}
					if slices.Contains(res.Winners, 1) || d.botForBob {
						t.Fatalf("Bob left, but his seat played on or won: %+v", *res)
					}
					// A game that plays on may still end the moment Bob
					// is dropped, as poker does when that leaves one
					// player with chips, so it need not be seen going on.
					playsOn := slices.Contains(droppers, info.ID)
					switch {
					case playsOn && res.Reason == "left":
						t.Fatalf("Ann and Cat are still playing, so the game goes on: %+v", *res)
					case !playsOn && (res.Reason != "left" || len(res.Winners) == 0):
						t.Fatalf("the game can't go on without Bob, so whoever is ahead wins: %+v", *res)
					}
					t.Logf("Bob left; result %+v, played on %v", *res, d.bobOut)
				})
			})
		}
	}
}

// TestTeamGamesSaySo checks that a game says it is played in teams
// exactly when its rules have partnerships, which is what the client goes
// by.
func TestTeamGamesSaySo(t *testing.T) {
	games := catalogue.Games(nil)
	for _, info := range games.Infos() {
		e, _ := games.Lookup(info.ID)
		opts, err := info.CheckOptions(nil)
		if err != nil {
			t.Fatal(err)
		}
		g, err := e.New(info.MaxPlayers, opts, rand.New(rand.NewPCG(1, 2)))
		if err != nil {
			t.Fatal(err)
		}
		if _, teams := g.(game.Teams); teams != info.Teams {
			t.Errorf("%s has partnerships %v, but its info says %v", info.ID, teams, info.Teams)
		}
	}
}

// TestBotNamesFillEveryTable checks there is a bot name for every seat of
// the biggest game, so a full table of bots never has two of one name.
func TestBotNamesFillEveryTable(t *testing.T) {
	if len(slices.Compact(slices.Sorted(slices.Values(botNames)))) != len(botNames) {
		t.Fatalf("bot names repeat: %v", botNames)
	}
	for _, info := range catalogue.Games(nil).Infos() {
		if info.MaxPlayers > len(botNames) {
			t.Errorf("%s seats %d, but there are only %d bot names", info.ID, info.MaxPlayers, len(botNames))
		}
	}
}
