// Package game defines what every game's rules engine provides, and the
// catalogue of games the server offers.
//
// Each game lives in its own package and holds only rules: no I/O, no
// clocks, and randomness only from the *rand.Rand it is handed. The table
// runtime owns everything else (seats, turns in time, connections), so an
// engine is easy to test in isolation.
package game

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
)

// ErrIllegal is returned by Apply for a move the rules do not allow.
var ErrIllegal = errors.New("game: illegal move")

// Engine is the rules of one game.
type Engine interface {
	// Info describes the game for the catalogue and setup checks.
	Info() Info
	// New deals or sets up a game for the given number of players.
	// Options have already been checked against Info().Options.
	New(players int, opts Options, rng *rand.Rand) (Game, error)
	// Load restores a game from the JSON encoding of a Game it returned.
	Load(data []byte) (Game, error)
	// BotMove picks a move for seat, which must be one of g.Legal(seat).
	// Engines whose Info has Bots false are never asked.
	BotMove(g Game, seat int, rng *rand.Rand) string
}

// Game is one game in progress. The runtime calls it from a single
// goroutine. A Game must encode to JSON, so a running game can be saved
// and later restored with Engine.Load.
type Game interface {
	// ToMove lists the seats that may move now: usually one, several in
	// phases where players act at once, none once the game is over.
	ToMove() []int
	// Legal lists the moves seat may make now, empty if it may not move.
	// Moves are short game-specific strings, such as "3" or "e2e4".
	Legal(seat int) []string
	// Apply plays a move for seat. A move not in Legal(seat) fails with
	// ErrIllegal and leaves the game unchanged.
	Apply(seat int, move string, rng *rand.Rand) error
	// View returns what seat is allowed to see, ready to encode as JSON.
	// Hidden information (other hands, the deck) must be left out.
	View(seat int) any
	// Result returns the outcome once the game is over, or nil.
	Result() *Result
}

// Forfeiter is implemented by games that decide themselves what happens
// when a player resigns or runs out of time, such as team games. Other
// games use the runtime's rule: in a two-player game the other player
// wins; with more players a bot takes the seat.
type Forfeiter interface {
	// Forfeit removes seat from contention and returns the result if
	// that ends the game, or nil if play goes on.
	Forfeit(seat int) *Result
}

// Dropper is implemented by games that can play on without a player who
// has left for good, such as Ludo or Poker. A live player who doesn't
// come back in time is dropped if the game can go on without them; in
// other games they forfeit and the game ends.
type Dropper interface {
	// Drop takes seat out of the game for good: it is skipped from now
	// on and whatever it held leaves play. It returns the result if that
	// ends the game, or nil if play goes on.
	Drop(seat int, rng *rand.Rand) *Result
}

// Standings is implemented by games that keep score as they go but can't
// play on without a player, such as Hearts. When a player leaves one of
// them for good, it ends there and whoever is ahead wins.
type Standings interface {
	// Standing says how well seat is doing so far, its team's score in
	// team games: the higher, the better.
	Standing(seat int) int
}

// Teams is implemented by games played in fixed partnerships, such as
// Spades, where a player who leaves loses for their partner too. Their
// Info has Teams set.
type Teams interface {
	// Team returns seat's team number.
	Team(seat int) int
}

// TimeoutDrawer is implemented by games where running out of time does
// not always lose, such as Chess, where it draws if the other player
// could never checkmate.
type TimeoutDrawer interface {
	// DrawsOnTimeout reports whether seat running out of time draws the
	// game instead of losing it.
	DrawsOnTimeout(seat int) bool
}

// MoveMasker is implemented by games where some moves are secret, such
// as the cards passed in Hearts. The player who made the move still sees
// it in full.
type MoveMasker interface {
	// PublicMove returns what the other seats may see of seat's move.
	PublicMove(seat int, move string) string
}

// TurnHider is implemented by games where being asked to move can itself
// give a player away, such as Mahjong, where the only players asked about a
// discard are those who hold what it takes to claim it.
type TurnHider interface {
	// HidesTurns reports whether, just now, players may know only if they
	// are to move themselves, not who else is. Who then moves, and how, is
	// kept from the others too.
	HidesTurns() bool
}

// HidesTurns reports whether g keeps secret who is to move, just now.
func HidesTurns(g Game) bool {
	h, ok := g.(TurnHider)
	return ok && h.HidesTurns()
}

// ToMoveFor lists the seats to move that seat may know of. Pass -1 for
// someone without a seat.
func ToMoveFor(g Game, seat int) []int {
	toMove := g.ToMove()
	if !HidesTurns(g) {
		return toMove
	}
	if slices.Contains(toMove, seat) {
		return []int{seat}
	}
	return nil
}

// Checker is implemented by every game, so that a judge watching a game
// (package judge) can tell a state the rules never lead to, such as a deck
// with two queens of spades, from one that is only unusual.
type Checker interface {
	// Check says what is wrong with the game's state, or returns nil. It
	// holds after New, Load, Apply and Drop, and changes nothing.
	Check() error
}

// Secrets is implemented by games that keep something from a player, such
// as the other hands or the order of the deck.
type Secrets interface {
	// Reshuffle deals again, at random, everything seat can't know, and
	// leaves the rest alone. What seat is shown must not change with it: if
	// it does, the view gives something away. The game may not be playable
	// afterwards, so call it on a copy.
	Reshuffle(seat int, rng *rand.Rand)
}

// Mix shuffles what lies in all the piles together, in place, leaving each
// pile as big as it was.
func Mix[T any](rng *rand.Rand, piles ...[]T) {
	all := slices.Concat(piles...)
	rng.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })
	for _, p := range piles {
		all = all[copy(p, all):]
	}
}

// Result is how a game ended.
type Result struct {
	// Winners lists the winning seats; it is empty for a draw.
	Winners []int `json:"winners"`
	// Scores holds each seat's final score, for games that keep one.
	Scores []int `json:"scores,omitempty"`
	// Reason says how the game ended: "finished" when played out, or one
	// of the runtime's reasons (resigned, timeout, draw, left).
	Reason string `json:"reason"`
}

// Info describes a game.
type Info struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Kind       string   `json:"kind"`
	MinPlayers int      `json:"minPlayers"`
	MaxPlayers int      `json:"maxPlayers"`
	Options    []Option `json:"options"`
	// Bots reports whether the engine can play a seat itself.
	Bots bool `json:"bots"`
	// Draws reports whether players may agree to a draw.
	Draws bool `json:"draws"`
	// Teams reports whether the game is played in partnerships, where a
	// player who leaves loses for their partner too.
	Teams bool `json:"teams,omitempty"`
}

// Option is a per-game setup choice, such as the match length in
// Backgammon.
type Option struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Choices []Choice `json:"choices"`
	Default string   `json:"default"`
}

// Choice is one allowed value of an Option.
type Choice struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Options are the values chosen for a game's Options, by key.
type Options map[string]string

// CheckOptions validates opts against the game's options and returns them
// with defaults filled in for any left out.
func (i Info) CheckOptions(opts Options) (Options, error) {
	out := make(Options, len(i.Options))
	for k := range opts {
		if !slices.ContainsFunc(i.Options, func(o Option) bool { return o.Key == k }) {
			return nil, fmt.Errorf("%s has no option %q", i.Name, k)
		}
	}
	for _, o := range i.Options {
		v, ok := opts[o.Key]
		if !ok {
			out[o.Key] = o.Default
			continue
		}
		if !slices.ContainsFunc(o.Choices, func(c Choice) bool { return c.Value == v }) {
			return nil, fmt.Errorf("%q is not a choice for %s", v, o.Label)
		}
		out[o.Key] = v
	}
	return out, nil
}

// Catalogue is the list of games the server offers, in display order.
type Catalogue struct {
	engines []Engine
	byID    map[string]Engine
}

// NewCatalogue returns a catalogue of the given engines.
func NewCatalogue(engines ...Engine) *Catalogue {
	c := &Catalogue{engines: engines, byID: make(map[string]Engine, len(engines))}
	for _, e := range engines {
		c.byID[e.Info().ID] = e
	}
	return c
}

// Lookup returns the engine for a game id.
func (c *Catalogue) Lookup(id string) (Engine, bool) {
	e, ok := c.byID[id]
	return e, ok
}

// Infos describes every game, in order.
func (c *Catalogue) Infos() []Info {
	out := make([]Info, len(c.engines))
	for i, e := range c.engines {
		out[i] = e.Info()
	}
	return out
}
