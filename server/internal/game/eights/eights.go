// Package eights implements Eights, the shedding game also known as Crazy
// Eights: play a card that matches the top of the discard pile by suit or
// rank, or an eight to name a new suit, and be the first to run out of
// cards. A player who can't play draws until they can.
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

// eight is the wild rank.
const eight cards.Rank = 8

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
// turns up a starter that isn't an eight.
func (Engine) New(players int, _ game.Options, rng *rand.Rand) (game.Game, error) {
	if players < 2 || players > 6 {
		return nil, errors.New("eights: needs two to six players")
	}
	deal := 5
	if players == 2 {
		deal = 7
	}
	g := &Game{Stock: cards.Shuffled(rng), Hands: make([][]cards.Card, players)}
	for i := range g.Hands {
		g.Hands[i] = g.draw(deal)
		cards.Sort(g.Hands[i])
	}
	for {
		top := g.draw(1)[0]
		if top.Rank != eight {
			g.Discard, g.Suit = []cards.Card{top}, top.Suit
			break
		}
		// Bury an eight in the stock and turn up another card.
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
	// Passes counts passes in a row; when everyone has passed, nobody
	// can play and the game is blocked.
	Passes int  `json:"passes"`
	Over   bool `json:"over"`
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
		if len(g.Stock) == 0 {
			g.reshuffle(rng)
		}
		g.Hands[seat] = append(g.Hands[seat], g.draw(1)...)
		cards.Sort(g.Hands[seat])
		g.Passes = 0
		return nil // and draw again or play
	case "pass":
		g.Passes++
		g.Over = g.Passes == len(g.Hands)
	default:
		c, suit := parse(move)
		g.Hands[seat], _ = cards.Remove(g.Hands[seat], c)
		g.Discard = append(g.Discard, c)
		g.Suit, g.Passes = suit, 0
		g.Over = len(g.Hands[seat]) == 0
	}
	if !g.Over {
		g.Turn = (g.Turn + 1) % len(g.Hands)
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
// 10 for a picture card, 1 for an ace and the number for the rest.
func points(c cards.Card) int {
	switch {
	case c.Rank == eight:
		return 50
	case c.Rank == cards.Ace:
		return 1
	case c.Rank > cards.Ten:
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
	Hand   []cards.Card   `json:"hand"`
	Counts []int          `json:"counts"`
	Top    cards.Card     `json:"top"`
	Suit   cards.Suit     `json:"suit"`
	Stock  int            `json:"stock"`
	Turn   int            `json:"turn"`
	Hands  [][]cards.Card `json:"hands,omitempty"`
}

func (g *Game) View(seat int) any {
	v := View{
		Hand:   g.Hands[seat],
		Counts: make([]int, len(g.Hands)),
		Top:    g.top(),
		Suit:   g.Suit,
		Stock:  len(g.Stock),
		Turn:   g.Turn,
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
	least := slices.Min(scores)
	winners := []int{}
	for i, s := range scores {
		if s == least {
			winners = append(winners, i)
		}
	}
	return &game.Result{Winners: winners, Scores: scores, Reason: "finished"}
}

// BotMove plays a card if it can, keeping its eights until nothing else
// will do. It prefers to stay in the suit it holds most of and to shed
// costly cards, and names its longest suit with an eight.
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
	best, bestScore := "", -1
	for _, m := range legal {
		c, suit := parse(m)
		score := held[suit]
		if c.Rank != eight {
			score += 100 + 10*held[suit] + points(c)
		}
		if score > bestScore {
			best, bestScore = m, score
		}
	}
	return best
}
