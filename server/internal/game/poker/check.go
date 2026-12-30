package poker

import (
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/game/cards"
)

// boardSize is how many cards are face up in each round.
var boardSize = map[string]int{Preflop: 0, Flop: 3, Turn: 4, River: 5}

// Check says what is wrong with a state the rules can't lead to: a deck
// that isn't whole, chips made or lost, or a turn for someone with nothing
// to decide. See game.Checker.
func (g *Game) Check() error {
	if err := cards.CheckDeck(append(slices.Clone(g.Hole), g.Deck, g.Board)...); err != nil {
		return err
	}
	total := g.pot() + g.Taken
	in := 0
	for i, stack := range g.Stacks {
		total += stack
		if !g.Out[i] {
			in++
		}
		switch {
		case stack < 0 || g.Bets[i] < 0 || g.Bets[i] > g.Contrib[i]:
			return fmt.Errorf("seat %d has %d chips and bet %d of its %d", i, stack, g.Bets[i], g.Contrib[i])
		case g.Out[i] && stack > 0:
			return fmt.Errorf("seat %d is out with %d chips", i, stack)
		case g.Over:
			continue
		case !g.Out[i] && len(g.Hole[i]) != 2:
			return fmt.Errorf("seat %d was dealt %d cards", i, len(g.Hole[i]))
		case g.AllIn[i] && stack > 0:
			return fmt.Errorf("seat %d is all in with %d chips left", i, stack)
		case g.inHand(i) && !g.AllIn[i] && stack == 0:
			return fmt.Errorf("seat %d has no chips, but isn't all in", i)
		case g.Bets[i] > g.Current:
			return fmt.Errorf("seat %d bet %d with %d to match", i, g.Bets[i], g.Current)
		}
	}
	size, playing := boardSize[g.Round]
	switch {
	case total != g.Chips*g.players():
		return fmt.Errorf("%d chips in all, not %d", total, g.Chips*g.players())
	case g.Over != (in == 1):
		return fmt.Errorf("over is %v with %d players left", g.Over, in)
	case g.Over:
		return nil
	case !playing || len(g.Board) != size:
		return fmt.Errorf("%d cards on the board in round %q", len(g.Board), g.Round)
	case g.Turn < 0 || g.Turn >= g.players() || !g.canAct(g.Turn):
		return fmt.Errorf("seat %d is to move, but has nothing to decide", g.Turn)
	case g.count(g.inHand) < 2:
		return fmt.Errorf("the hand goes on with %d players in it", g.count(g.inHand))
	}
	return nil
}

// Reshuffle deals the other players' hole cards and the deck again. The
// hands shown at the last showdown are no secret. See game.Secrets.
func (g *Game) Reshuffle(seat int, rng *rand.Rand) {
	hidden := slices.Clone(g.Hole)
	hidden[seat] = g.Deck
	game.Mix(rng, hidden...)
}
