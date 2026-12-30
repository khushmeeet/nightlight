package eights

import (
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/game/cards"
)

// Check says what is wrong with a state the rules can't lead to: a deck
// that isn't whole, cards in the hand of a player who left, or a suit to
// play that the top card doesn't give. See game.Checker.
func (g *Game) Check() error {
	if err := cards.CheckDeck(append(slices.Clone(g.Hands), g.Stock, g.Discard)...); err != nil {
		return err
	}
	out := false // a player has run out of cards
	for i, h := range g.Hands {
		if g.gone(i) && len(h) > 0 {
			return fmt.Errorf("seat %d left, but holds %d cards", i, len(h))
		}
		out = out || !g.gone(i) && len(h) == 0
	}
	blocked := g.Passes == g.playing()
	switch {
	case g.Over != (out || blocked || g.playing() == 1):
		return fmt.Errorf("over is %v with a player out of cards %v, %d passes and %d players", g.Over, out, g.Passes, g.playing())
	case g.Passes < 0 || g.Passes > g.playing():
		return fmt.Errorf("%d passes by %d players", g.Passes, g.playing())
	case g.Dir != 1 && g.Dir != -1:
		return fmt.Errorf("direction %d", g.Dir)
	case g.Suit > cards.Hearts || g.top().Rank != eight && g.Suit != g.top().Suit:
		return fmt.Errorf("suit %d is to be played on %s", g.Suit, g.top())
	case g.Turn < 0 || g.Turn >= len(g.Hands) || !g.Over && g.gone(g.Turn):
		return fmt.Errorf("seat %d is to move", g.Turn)
	}
	return nil
}

// Reshuffle deals the other hands and the stock again. Once the game is
// over every hand is shown, so only the stock is secret. See game.Secrets.
func (g *Game) Reshuffle(seat int, rng *rand.Rand) {
	hidden := [][]cards.Card{g.Stock}
	for i, h := range g.Hands {
		if i != seat && !g.Over {
			hidden = append(hidden, h)
		}
	}
	game.Mix(rng, hidden...)
}
