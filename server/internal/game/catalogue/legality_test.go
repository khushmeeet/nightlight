package catalogue

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/game/landlord"
)

// The server is the referee: a client picks from the moves it is sent,
// but nothing stops a broken or hostile client sending anything at all.
// These tests hold every engine to the contract in game.Game: a move not
// in Legal(seat) fails with ErrIllegal and leaves the game exactly as it
// was, every move in Legal(seat) can be played, and a seat that isn't to
// move has no legal moves.

// freeForm reports whether move belongs to a family the engine checks
// itself rather than listing in Legal, because there are too many to
// list. Landlord's trade offers are the only one: the view's canOffer
// says when one may be made. TestLandlordOffersAreChecked covers them.
func freeForm(gameID, move string) bool {
	return gameID == "landlord" && strings.HasPrefix(move, "offer:")
}

// fingerprint is everything a client could learn about a game, so that
// two equal fingerprints mean nothing a player can see has changed. The
// JSON alone is not enough: Chess keeps its position outside it.
func fingerprint(t testing.TB, g game.Game, players int) string {
	t.Helper()
	state, err := json.Marshal(g)
	if err != nil {
		t.Fatalf("encode game: %v", err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "state %s\nto move %v\nresult %+v\n", state, g.ToMove(), g.Result())
	for s := range players {
		view, err := json.Marshal(g.View(s))
		if err != nil {
			t.Fatalf("encode seat %d's view: %v", s, err)
		}
		fmt.Fprintf(&b, "seat %d legal %q\nseat %d view %s\n", s, g.Legal(s), s, view)
	}
	return b.String()
}

// copyOf returns a separate game in the same state, by saving and loading
// it as the table runtime does.
func copyOf(t testing.TB, e game.Engine, g game.Game) game.Game {
	t.Helper()
	data, err := json.Marshal(g)
	if err != nil {
		t.Fatalf("encode game: %v", err)
	}
	c, err := e.Load(data)
	if err != nil {
		t.Fatalf("load game: %v", err)
	}
	return c
}

// garbage is sent to every game: empty and blank strings, things a
// JavaScript client might send by mistake, control characters, very long
// strings, and the start of moves from every game in the catalogue.
var garbage = []string{
	"", " ", "\t", "\n", "null", "undefined", "NaN", "[object Object]", "{}", "[]", `"3"`,
	"-1", "-0", "0x1", "1e3", "999999999999999999999", "9223372036854775808",
	"\x00", "3\x00", "💥", "é", strings.Repeat("a", 5000), strings.Repeat("9", 400),
	"pass ", " pass", "PASS", "Pass", "draw ", "DRAW", "roll ", "ROLL",
	"move:", "move:-1", "move:99", "move:+1", "roll:", "roll:-1", "roll:99999",
	"keep:", "score:", "score:nope", "bid:", "bid:-1", "bid:14", "bid:+3",
	"raise:", "raise:0", "raise:-5", "raise:+5", "raise:99999999999",
	"call ", "fold ", "check ", "allin", "all-in",
	"8C:", "8C:X", "8C:HH", "8X:H", "XX", "QS,QS,QS", "2C,3C", "2C,3C,4C,5C",
	"mark:", "mark:Z99", "mark:A0", "accept ", "resume ",
	"buy:", "buy:-1", "build:", "build:99", "mortgage:", "pay:", "pay:-1",
	"a1a1", "e2e5", "e7e8", "e7e8k", "e2e4q", "e1g1 ", "0000",
	"ron ", "tsumo ", "riichi:", "discard:", "chi:", "pon:", "kan:",
	"take ", "double ", "drop ", "knock:", "gin ", "undo ", "end ",
	"offer:", "offer:::::", "offer:-1:0::0:", "offer:0:0::0:",
}

var digits = regexp.MustCompile(`\d+`)

// mutations are near misses of a legal move: other cases, extra or
// missing characters, and numbers written another way or changed.
func mutations(m string) []string {
	out := []string{
		strings.ToUpper(m), strings.ToLower(m), " " + m, m + " ", m + "\n", m + "x", m + m,
		m + ",", m + ":", "x" + m,
	}
	if len(m) > 1 {
		out = append(out, m[:len(m)-1], m[1:])
	}
	if a, b, ok := strings.Cut(m, ":"); ok {
		out = append(out, b+":"+a, a+"::"+b, a)
	}
	if a, b, ok := strings.Cut(m, ","); ok {
		out = append(out, b+","+a)
	}
	// Numbers: a leading zero or plus sign (the same number to Atoi but
	// not the same move), and numbers next to and far from the real one.
	for _, loc := range digits.FindAllStringIndex(m, -1) {
		n, _ := strconv.Atoi(m[loc[0]:loc[1]])
		for _, repl := range []string{
			"0" + m[loc[0]:loc[1]], "+" + m[loc[0]:loc[1]], "-" + m[loc[0]:loc[1]],
			strconv.Itoa(n + 1), strconv.Itoa(n - 1), strconv.Itoa(n + 100), " " + m[loc[0]:loc[1]],
		} {
			out = append(out, m[:loc[0]]+repl+m[loc[1]:])
		}
	}
	return out
}

// legalityRun plays games with random legal moves (and bot moves now and
// then, so play looks like a real game), checking the contract at every
// step.
type legalityRun struct {
	t       *testing.T
	e       game.Engine
	id      string
	players int
	rng     *rand.Rand
	// seen are moves that were legal for someone at some point; they are
	// the most realistic illegal moves later on.
	seen   []string
	seenAt map[string]bool
}

func (r *legalityRun) remember(moves []string) {
	for _, m := range moves {
		if !r.seenAt[m] {
			r.seenAt[m] = true
			r.seen = append(r.seen, m)
		}
	}
}

// sample returns up to n moves from ms, picked at random.
func (r *legalityRun) sample(ms []string, n int) []string {
	if len(ms) <= n {
		return ms
	}
	out := make([]string, 0, n)
	for _, i := range r.rng.Perm(len(ms))[:n] {
		out = append(out, ms[i])
	}
	return out
}

// check tests the contract at the position g is in.
func (r *legalityRun) check(g game.Game, step int) {
	t := r.t
	t.Helper()
	toMove := g.ToMove()
	before := fingerprint(t, g, r.players)
	legal := make([][]string, r.players)
	for s := range r.players {
		legal[s] = g.Legal(s)
		r.remember(legal[s])
		if len(legal[s]) > 0 && !slices.Contains(toMove, s) {
			t.Fatalf("step %d: seat %d isn't to move (%v) but may play %q", step, s, toMove, legal[s])
		}
		if len(legal[s]) != len(slices.Compact(slices.Sorted(slices.Values(legal[s])))) {
			t.Fatalf("step %d: seat %d's legal moves repeat: %q", step, s, legal[s])
		}
	}
	for _, s := range toMove {
		if s < 0 || s >= r.players {
			t.Fatalf("step %d: seat %d to move in a game of %d", step, s, r.players)
		}
		if len(legal[s]) == 0 {
			t.Fatalf("step %d: seat %d is to move but has no legal moves", step, s)
		}
	}

	for s := range r.players {
		// Every legal move can be played: all of them, unless there are
		// so many that a sample has to do.
		for _, m := range r.sample(legal[s], 24) {
			c := copyOf(t, r.e, g)
			if err := c.Apply(s, m, rand.New(rand.NewPCG(uint64(step), 7))); err != nil {
				t.Fatalf("step %d: seat %d's legal move %q failed: %v", step, s, m, err)
			}
		}

		// Nothing else can.
		var candidates []string
		for o := range r.players {
			if o != s {
				candidates = append(candidates, r.sample(legal[o], 8)...)
			}
		}
		candidates = append(candidates, r.sample(r.seen, 20)...)
		for _, m := range r.sample(legal[s], 2) {
			candidates = append(candidates, mutations(m)...)
		}
		candidates = append(candidates, r.sample(garbage, 20)...)

		// A refused move changes nothing, so every candidate can go to the
		// same copy: each is checked against the saved state at once, and
		// against everything players see once they have all been tried.
		c := copyOf(t, r.e, g)
		state, _ := json.Marshal(c)
		for _, m := range candidates {
			if slices.Contains(legal[s], m) || freeForm(r.id, m) {
				continue
			}
			err := r.apply(c, s, m, step)
			if !errors.Is(err, game.ErrIllegal) {
				t.Fatalf("step %d: seat %d played %q, which isn't among its %d legal moves %s: got %v, want ErrIllegal",
					step, s, m, len(legal[s]), brief(legal[s]), err)
			}
			if after, _ := json.Marshal(c); string(after) != string(state) {
				t.Fatalf("step %d: seat %d's refused move %q changed the game:\nbefore: %s\nafter:  %s", step, s, m, state, after)
			}
		}
		if after := fingerprint(t, c, r.players); after != before {
			t.Fatalf("step %d: seat %d's refused moves %q changed what players see:\nbefore:\n%s\nafter:\n%s", step, s, candidates, before, after)
		}
	}
}

// brief quotes a few moves of a list, which can run to hundreds.
func brief(moves []string) string {
	if len(moves) <= 12 {
		return fmt.Sprintf("%q", moves)
	}
	return fmt.Sprintf("%q…", moves[:12])
}

// apply plays a move, turning a panic into a test failure.
func (r *legalityRun) apply(g game.Game, seat int, move string, step int) (err error) {
	defer func() {
		if p := recover(); p != nil {
			r.t.Fatalf("step %d: seat %d's move %q panicked: %v", step, seat, move, p)
		}
	}()
	return g.Apply(seat, move, rand.New(rand.NewPCG(uint64(step), 9)))
}

// play plays one game for at most maxSteps moves and returns how many it
// took.
func (r *legalityRun) play(maxSteps int) int {
	t := r.t
	g, err := r.e.New(r.players, defaults(r.e.Info()), r.rng)
	if err != nil {
		t.Fatal(err)
	}
	for step := range maxSteps {
		r.check(g, step)
		movers := g.ToMove()
		if len(movers) == 0 {
			if g.Result() == nil {
				t.Fatalf("step %d: nobody is to move but there is no result", step)
			}
			return step + 1
		}
		s := movers[r.rng.IntN(len(movers))]
		var move string
		if r.e.Info().Bots && r.rng.IntN(5) == 0 {
			move = r.e.BotMove(g, s, r.rng)
		} else {
			legal := g.Legal(s)
			move = legal[r.rng.IntN(len(legal))]
		}
		if err := g.Apply(s, move, r.rng); err != nil {
			t.Fatalf("step %d: seat %d's move %q failed: %v", step, s, move, err)
		}
		// Every few moves, carry on from a saved and loaded copy, as a
		// table does after a restart.
		if step%7 == 0 {
			g = copyOf(t, r.e, g)
		}
	}
	return maxSteps
}

func TestOnlyLegalMovesArePlayed(t *testing.T) {
	steps := 160
	if testing.Short() || raceDetector {
		steps = 50
	}
	games := Games(nil)
	for _, info := range games.Infos() {
		e, _ := games.Lookup(info.ID)
		for _, players := range slices.Compact([]int{info.MinPlayers, info.MaxPlayers}) {
			for run := range 2 {
				t.Run(fmt.Sprintf("%s/%d/%d", info.ID, players, run), func(t *testing.T) {
					t.Parallel()
					r := &legalityRun{
						t: t, e: e, id: info.ID, players: players,
						rng:    rand.New(rand.NewPCG(uint64(run), uint64(players))),
						seenAt: map[string]bool{},
					}
					// A short game is played again until the steps are used,
					// so rarer positions, such as a full column, come up.
					for left := steps; left > 0; {
						left -= r.play(left)
					}
				})
			}
		}
	}
}

// TestLandlordOffersAreChecked covers Landlord's trade offers, which are
// not listed in Legal: an offer is only taken from the player whose turn
// it is, before they roll, and only for cash and unbuilt property each
// side really has. Anything else is refused and changes nothing.
func TestLandlordOffersAreChecked(t *testing.T) {
	e := landlord.Engine{}
	steps := 600
	if testing.Short() || raceDetector {
		steps = 150
	}
	for run := range 6 {
		t.Run(fmt.Sprint(run), func(t *testing.T) {
			t.Parallel()
			landlordOffers(t, e, run, steps)
		})
	}
}

func landlordOffers(t *testing.T, e landlord.Engine, run, steps int) {
	players := 2 + run%3
	rng := rand.New(rand.NewPCG(uint64(run), 11))
	g, err := e.New(players, defaults(e.Info()), rng)
	if err != nil {
		t.Fatal(err)
	}
	offers := 0
	for step := 0; step < steps && len(g.ToMove()) > 0; step++ {
		lg := g.(*landlord.Game)
		before := fingerprint(t, g, players)
		offer := func(f string, args ...any) string {
			return fmt.Sprintf("offer:"+f, args...)
		}
		for from := range players {
			var view struct{ CanOffer bool }
			data, _ := json.Marshal(g.View(from))
			json.Unmarshal(data, &view)

			var bad []string
			to := -1
			for o := range players {
				if o != from && !lg.Players[o].Bankrupt {
					to = o
					break
				}
			}
			cash := lg.Players[from].Cash
			bad = append(bad,
				offer("%d:1::0:", from),                  // to yourself
				offer("%d:1::0:", players),               // to nobody
				offer("%d:1::0:", -1),                    // to nobody
				offer("%d:0::0:", to),                    // nothing at all
				offer("%d:-1::0:", to),                   // negative cash
				offer("%d:0::-1:", to),                   // negative cash asked
				offer("%d:%d::0:", to, cash+1),           // more than you have
				offer("%d:1::0", to),                     // a field short
				offer("%d:1::0::", to),                   // a field too many
				offer("x:1::0:"),                         // not a seat
				offer("%d:1:40:0:", to),                  // no such square
				offer("%d:1:-1:0:", to),                  // no such square
				offer("%d:1:1,1:0:", to),                 // a square twice
				offer("%d:99999999999999999999::0:", to), // overflows
			)
			if to >= 0 {
				bad = append(bad, offer("%d:0::%d:", to, lg.Players[to].Cash+1)) // more than they have
			}
			// Property that isn't yours, or isn't theirs.
			for sq, o := range lg.Owner {
				if o != from {
					bad = append(bad, offer("%d:0:%d:0:", to, sq))
					break
				}
			}
			for sq, o := range lg.Owner {
				if to >= 0 && o != to {
					bad = append(bad, offer("%d:0::0:%d", to, sq))
					break
				}
			}
			for o := range players {
				if o != from && lg.Players[o].Bankrupt {
					bad = append(bad, offer("%d:1::0:", o)) // to someone out of the game
				}
			}

			// One unit of cash is always a fair offer to make.
			good := ""
			if to >= 0 && cash >= 1 {
				good = offer("%d:1::0:", to)
			}
			if !view.CanOffer && good != "" {
				// A well-formed offer is still refused when offers aren't open.
				bad = append(bad, good)
			}
			c := copyOf(t, e, g)
			state, _ := json.Marshal(c)
			for _, m := range bad {
				if err := c.Apply(from, m, rng); !errors.Is(err, game.ErrIllegal) {
					t.Fatalf("run %d step %d: seat %d's offer %q (canOffer %v) was taken: %v", run, step, from, m, view.CanOffer, err)
				}
				if after, _ := json.Marshal(c); string(after) != string(state) {
					t.Fatalf("run %d step %d: seat %d's refused offer %q changed the game", run, step, from, m)
				}
			}
			if after := fingerprint(t, c, players); after != before {
				t.Fatalf("run %d step %d: seat %d's refused offers changed what players see", run, step, from)
			}
			if view.CanOffer && good != "" {
				c := copyOf(t, e, g)
				if err := c.Apply(from, good, rng); err != nil {
					t.Fatalf("run %d step %d: seat %d's offer %q was refused: %v", run, step, from, good, err)
				}
				if c.(*landlord.Game).Offer == nil {
					t.Fatalf("run %d step %d: the offer %q is not on the table", run, step, good)
				}
				offers++
			}
		}
		movers := g.ToMove()
		s := movers[rng.IntN(len(movers))]
		legal := g.Legal(s)
		if err := g.Apply(s, legal[rng.IntN(len(legal))], rng); err != nil {
			t.Fatal(err)
		}
	}
	if offers == 0 {
		t.Fatalf("run %d: no position allowed an offer", run)
	}
}
