// Package eights implements Eights, the shedding game also known as Crazy
// Eights, with action cards: play a card that matches the top of the
// discard pile by suit or rank, or an eight to name a new suit, and be the
// first to run out of cards. A player who can't play draws until they can.
//
// Some cards act on the next player: a two makes them draw two and miss
// their turn, a queen skips them, and an ace reverses the direction of
// play, which between two players gives the turn straight back.
//
// Moves are a card such as "QS", an eight with the suit it names such as
// "8H:S", "draw", and "pass" once nothing is left to draw.
package eights

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/game/cards"
)

const (
	two   cards.Rank = 2 // the next player draws two and misses their turn
	eight cards.Rank = 8 // wild: names the suit to play
)

// special reports whether a card does more than match.
func special(c cards.Card) bool {
	switch c.Rank {
	case two, eight, cards.Queen, cards.Ace:
		return true
	}
	return false
}

// Engine is the Eights rules engine.
type Engine struct{}

func (Engine) Info() game.Info {
	return game.Info{
		ID:         "eights",
		Name:       "Eights",
		Kind:       "Cards",
		MinPlayers: 2,
		MaxPlayers: 6,
		Options:    []game.Option{},
		Bots:       true,
	}
}

// New deals seven cards each to two players and five each to more, and
// turns up a starter that is a plain card.
func (Engine) New(players int, _ game.Options, rng *rand.Rand) (game.Game, error) {
	if players < 2 || players > 6 {
		return nil, errors.New("eights: needs two to six players")
	}
	deal := 5
	if players == 2 {
		deal = 7
	}
	g := &Game{Stock: cards.Shuffled(rng), Hands: make([][]cards.Card, players), Dir: 1}
	for i := range g.Hands {
		g.Hands[i] = g.draw(deal)
		cards.Sort(g.Hands[i])
	}
	for {
		top := g.draw(1)[0]
		if !special(top) {
			g.Discard, g.Suit = []cards.Card{top}, top.Suit
			break
		}
		// Bury it in the stock and turn up another card.
		at := rng.IntN(len(g.Stock) + 1)
		g.Stock = slices.Insert(g.Stock, at, top)
	}
	return g, nil
}

func (Engine) Load(data []byte) (game.Game, error) {
	g := new(Game)
	if err := json.Unmarshal(data, g); err != nil {
		return nil, err
	}
	if len(g.Hands) < 2 || len(g.Discard) == 0 {
		return nil, errors.New("eights: bad game")
	}
	if g.Dir == 0 {
		g.Dir = 1 // saved before there were action cards
	}
	return g, nil
}

// Game is a game in progress, hands and all; players see only a View.
type Game struct {
	Hands   [][]cards.Card `json:"hands"`
	Stock   []cards.Card   `json:"stock"`   // drawn from the end
	Discard []cards.Card   `json:"discard"` // the top card is last
	// Suit is the suit to play: the top card's, or the one named with
	// the eight on top.
	Suit cards.Suit `json:"suit"`
	Turn int        `json:"turn"`
	// Dir is the direction of play: 1 in seat order, -1 against it.
	Dir int `json:"dir"`
	// Passes counts passes in a row; when everyone has passed, nobody
	// can play and the game is blocked.
	Passes int  `json:"passes"`
	Over   bool `json:"over"`
	// Gone marks players who left; their cards went under the stock.
	Gone []bool `json:"gone,omitempty"`
}

func (g *Game) gone(seat int) bool { return seat < len(g.Gone) && g.Gone[seat] }

// playing counts the players who haven't left.
func (g *Game) playing() int {
	n := 0
	for i := range g.Hands {
		if !g.gone(i) {
			n++
		}
	}
	return n
}

// Drop takes seat out: its cards go under the stock and its turns are
// skipped. The last player left wins.
func (g *Game) Drop(seat int, _ *rand.Rand) *game.Result {
	if g.Over || g.gone(seat) {
		return g.Result()
	}
	if g.Gone == nil {
		g.Gone = make([]bool, len(g.Hands))
	}
	g.Gone[seat] = true
	g.Stock = append(slices.Clone(g.Hands[seat]), g.Stock...)
	g.Hands[seat] = []cards.Card{}
	g.Passes = 0
	if g.playing() == 1 {
		g.Over = true
		return g.Result()
	}
	if g.Turn == seat {
		g.Turn = g.next(seat)
	}
	return nil
}

func (g *Game) top() cards.Card { return g.Discard[len(g.Discard)-1] }

// draw takes n cards off the stock.
func (g *Game) draw(n int) []cards.Card {
	at := len(g.Stock) - n
	drawn := slices.Clone(g.Stock[at:])
	g.Stock = g.Stock[:at]
	return drawn
}

// canDraw reports whether a card can be drawn, after shuffling the
// discards back into the stock if need be.
func (g *Game) canDraw() bool { return len(g.Stock) > 0 || len(g.Discard) > 1 }

// drawInto gives seat up to n cards, shuffling the discards into a new
// stock when it runs out, and reports how many there were.
func (g *Game) drawInto(seat, n int, rng *rand.Rand) int {
	drawn := 0
	for ; drawn < n && g.canDraw(); drawn++ {
		if len(g.Stock) == 0 {
			g.reshuffle(rng)
		}
		g.Hands[seat] = append(g.Hands[seat], g.draw(1)...)
	}
	cards.Sort(g.Hands[seat])
	return drawn
}

// next is the seat after seat in the direction of play, skipping
// players who left.
func (g *Game) next(seat int) int {
	n := len(g.Hands)
	for {
		seat = ((seat+g.Dir)%n + n) % n
		if !g.gone(seat) {
			return seat
		}
	}
}

func (g *Game) ToMove() []int {
	if g.Over {
		return nil
	}
	return []int{g.Turn}
}

// Legal lists the cards seat can play, each eight once for every suit it
// can name. A player with nothing to play must draw, or pass once there
// is nothing left to draw.
func (g *Game) Legal(seat int) []string {
	if g.Over || seat != g.Turn {
		return nil
	}
	var moves []string
	for _, c := range g.Hands[seat] {
		switch {
		case c.Rank == eight:
			for _, s := range cards.Suits {
				moves = append(moves, c.String()+":"+s.String())
			}
		case c.Suit == g.Suit || c.Rank == g.top().Rank:
			moves = append(moves, c.String())
		}
	}
	switch {
	case len(moves) > 0:
		return moves
	case g.canDraw():
		return []string{"draw"}
	default:
		return []string{"pass"}
	}
}

func (g *Game) Apply(seat int, move string, rng *rand.Rand) error {
	if !slices.Contains(g.Legal(seat), move) {
		return game.ErrIllegal
	}
	switch move {
	case "draw":
		g.drawInto(seat, 1, rng)
		g.Passes = 0
		return nil // and draw again or play
	case "pass":
		g.Passes++
		g.Over = g.Passes == g.playing()
		g.Turn = g.next(seat)
		return nil
	}

	c, suit := parse(move)
	g.Hands[seat], _ = cards.Remove(g.Hands[seat], c)
	g.Discard = append(g.Discard, c)
	g.Suit, g.Passes = suit, 0
	if len(g.Hands[seat]) == 0 {
		g.Over = true // going out ends the game; the card does nothing more
		return nil
	}
	skip := false
	switch c.Rank {
	case two:
		g.drawInto(g.next(seat), 2, rng)
		skip = true
	case cards.Queen:
		skip = true
	case cards.Ace:
		g.Dir = -g.Dir
		skip = g.playing() == 2 // between two, either way leads back
	}
	g.Turn = g.next(seat)
	if skip {
		g.Turn = g.next(g.Turn)
	}
	return nil
}

// reshuffle turns the discards under the top card into a new stock.
func (g *Game) reshuffle(rng *rand.Rand) {
	top := len(g.Discard) - 1
	g.Stock = slices.Clone(g.Discard[:top])
	rng.Shuffle(len(g.Stock), func(i, j int) { g.Stock[i], g.Stock[j] = g.Stock[j], g.Stock[i] })
	g.Discard = slices.Delete(g.Discard, 0, top)
}

// parse reads a legal card move: the card, and the suit to play next.
func parse(move string) (cards.Card, cards.Suit) {
	card, named, _ := strings.Cut(move, ":")
	c, _ := cards.Parse(card)
	if s, ok := cards.ParseSuit(named); ok {
		return c, s
	}
	return c, c.Suit
}

// points is what a card left in hand costs at the end: 50 for an eight,
// 20 for the other action cards, 10 for a jack or king and the number for
// the rest.
func points(c cards.Card) int {
	switch c.Rank {
	case eight:
		return 50
	case two, cards.Queen, cards.Ace:
		return 20
	case cards.Jack, cards.King:
		return 10
	default:
		return int(c.Rank)
	}
}

func (g *Game) penalties() []int {
	out := make([]int, len(g.Hands))
	for i, h := range g.Hands {
		for _, c := range h {
			out[i] += points(c)
		}
	}
	return out
}

// View is what one player sees: their own hand, and how many cards the
// others hold. Every hand is shown once the game is over.
type View struct {
	Hand   []cards.Card `json:"hand"`
	Counts []int        `json:"counts"`
	Top    cards.Card   `json:"top"`
	Suit   cards.Suit   `json:"suit"`
	Stock  int          `json:"stock"`
	Turn   int          `json:"turn"`
	// Direction is 1 while play goes in seat order and -1 after a reverse.
	Direction int            `json:"direction"`
	Hands     [][]cards.Card `json:"hands,omitempty"`
}

func (g *Game) View(seat int) any {
	v := View{
		Hand:      g.Hands[seat],
		Counts:    make([]int, len(g.Hands)),
		Top:       g.top(),
		Suit:      g.Suit,
		Stock:     len(g.Stock),
		Turn:      g.Turn,
		Direction: g.Dir,
	}
	for i, h := range g.Hands {
		v.Counts[i] = len(h)
	}
	if g.Over {
		v.Hands = g.Hands
	}
	return v
}

// Result names whoever ran out of cards, or if the game was blocked, the
// players left with the fewest points. Scores are the points left in
// each hand.
func (g *Game) Result() *game.Result {
	if !g.Over {
		return nil
	}
	scores := g.penalties()
	least := -1
	for i, s := range scores {
		if !g.gone(i) && (least < 0 || s < least) {
			least = s
		}
	}
	winners := []int{}
	for i, s := range scores {
		if !g.gone(i) && s == least {
			winners = append(winners, i)
		}
	}
	return &game.Result{Winners: winners, Scores: scores, Reason: "finished"}
}

// BotMove plays a card if it can, keeping its eights until nothing else
// will do. It prefers to stay in the suit it holds most of and to shed
// costly cards, holds the next player back with a two or a skip when
// they're close to going out, and names its longest suit with an eight.
func (Engine) BotMove(gg game.Game, seat int, _ *rand.Rand) string {
	g := gg.(*Game)
	legal := g.Legal(seat)
	if legal[0] == "draw" || legal[0] == "pass" {
		return legal[0]
	}
	var held [4]int
	for _, c := range g.Hands[seat] {
		if c.Rank != eight {
			held[c.Suit]++
		}
	}
	threat := len(g.Hands[g.next(seat)]) <= 2
	best, bestScore := "", -1
	for _, m := range legal {
		c, suit := parse(m)
		score := held[suit]
		if c.Rank != eight {
			score += 100 + 10*held[suit] + points(c)
			if threat && g.stops(seat, c) {
				score += 50
			}
		}
		if score > bestScore {
			best, bestScore = m, score
		}
	}
	return best
}

// stops reports whether playing c keeps the next player from moving: a
// two or a queen, or an ace between two players.
func (g *Game) stops(seat int, c cards.Card) bool {
	return c.Rank == two || c.Rank == cards.Queen || (c.Rank == cards.Ace && g.playing() == 2)
}
