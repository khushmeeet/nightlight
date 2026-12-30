package gin

import (
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/game/cards"
)

// Check says what is wrong with a state the rules can't lead to: a deck
// that isn't whole, hands of the wrong size, or play going on past the end
// of a hand or the game. See game.Checker.
func (g *Game) Check() error {
	if err := cards.CheckDeck(g.Hands[0], g.Hands[1], g.Stock, g.Discard); err != nil {
		return err
	}
	for i, h := range g.Hands {
		want := handSize
		if g.Phase == PhaseDiscard && i == g.Turn {
			want++
		}
		if len(h) != want {
			return fmt.Errorf("seat %d holds %d cards in phase %q on seat %d's turn", i, len(h), g.Phase, g.Turn)
		}
	}
	switch {
	case g.Over != (max(g.Scores[0], g.Scores[1]) >= g.Target):
		return fmt.Errorf("over is %v at %v, playing to %d", g.Over, g.Scores, g.Target)
	case g.Over:
		return nil
	case g.Turn&^1 != 0:
		return fmt.Errorf("seat %d is to move", g.Turn)
	case g.Taken != nil && (g.Phase != PhaseDiscard || !slices.Contains(g.Hands[g.Turn], *g.Taken)):
		return fmt.Errorf("%s was taken from the discards, but isn't in the hand", g.Taken)
	}
	switch g.Phase {
	case PhaseUpcard:
		if len(g.Discard) != 1 || g.Passed < 0 || g.Passed > 1 {
			return fmt.Errorf("the upcard is offered with %d discards after %d passes", len(g.Discard), g.Passed)
		}
	case PhaseDraw:
		if len(g.Discard) == 0 || len(g.Stock) <= deadStock {
			return fmt.Errorf("drawing with %d discards and a stock of %d", len(g.Discard), len(g.Stock))
		}
	case PhaseDiscard:
	default:
		return fmt.Errorf("phase %q", g.Phase)
	}
	return nil
}

// Reshuffle deals the other hand and the stock again. See game.Secrets.
func (g *Game) Reshuffle(seat int, rng *rand.Rand) {
	game.Mix(rng, g.Hands[1-seat], g.Stock)
}
