package spades

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/game/cards"
)

// Check says what is wrong with a state the rules can't lead to: a card in
// two places, hands of the wrong size, bids out of turn, or a score that
// doesn't match the hands played. See game.Checker.
func (g *Game) Check() error {
	trick := make([]cards.Card, len(g.Trick))
	for i, p := range g.Trick {
		trick[i] = p.Card
		if p.Seat != (g.Trick[0].Seat+i)%players {
			return fmt.Errorf("seat %d played out of turn in the trick %v", p.Seat, g.Trick)
		}
	}
	if err := cards.CheckUnique(append(slices.Clone(g.Hands[:]), trick)...); err != nil {
		return err
	}
	taken := 0
	for i := range players {
		taken += g.Tricks[i]
		want := 13 - g.Played
		if slices.ContainsFunc(g.Trick, func(p Play) bool { return p.Seat == i }) {
			want--
		}
		if len(g.Hands[i]) != want {
			return fmt.Errorf("seat %d holds %d cards after %d tricks, not %d", i, len(g.Hands[i]), g.Played, want)
		}
	}
	if taken != g.Played {
		return fmt.Errorf("%v tricks taken of %d played", g.Tricks, g.Played)
	}
	// Every ten bags cost a hundred points and are then forgotten.
	var scores, bags [2]int
	for h, hs := range g.History {
		if hs != scoreHand(hs.Bids, hs.Tricks) {
			return fmt.Errorf("hand %d is scored as %+v", h+1, hs)
		}
		for t := range 2 {
			scores[t] += hs.Points[t]
			bags[t] += hs.Bags[t]
		}
	}
	for t := range 2 {
		scores[t] -= bags[t] / bagLimit * bagCost
		bags[t] %= bagLimit
	}
	a, b := g.Scores[0], g.Scores[1]
	switch {
	case scores != g.Scores || bags != g.Bags:
		return fmt.Errorf("the scores are %v with %v bags, but the hands add up to %v with %v", g.Scores, g.Bags, scores, bags)
	case g.Over != ((a != b && max(a, b) >= g.Target) || min(a, b) <= floor):
		return fmt.Errorf("over is %v at %v, playing to %d", g.Over, g.Scores, g.Target)
	case g.Over:
		return nil
	case g.Phase == PhaseBid:
		// Bids go round from the dealer's left.
		for i := range players {
			s := (g.Dealer + 1 + i) % players
			if bid := i < (g.Turn-g.Dealer-1+2*players)%players; bid != (g.Bids[s] >= 0) {
				return fmt.Errorf("bids %v with seat %d to bid and seat %d dealing", g.Bids, g.Turn, g.Dealer)
			}
		}
		if g.Played > 0 || len(trick) > 0 {
			return errors.New("bidding in a hand that has begun")
		}
	case g.Phase == PhasePlay:
		if slices.Min(g.Bids[:]) < 0 || slices.Max(g.Bids[:]) > 13 {
			return fmt.Errorf("playing with bids %v", g.Bids)
		}
		if len(trick) >= players {
			return fmt.Errorf("%d cards in a trick", len(trick))
		}
		if len(trick) > 0 && g.Turn != (g.Trick[0].Seat+len(trick))%players {
			return fmt.Errorf("seat %d is to play to the trick %v", g.Turn, g.Trick)
		}
	default:
		return fmt.Errorf("phase %q", g.Phase)
	}
	return nil
}

// Reshuffle deals the other players' cards again. See game.Secrets.
func (g *Game) Reshuffle(seat int, rng *rand.Rand) {
	hidden := slices.Clone(g.Hands[:])
	game.Mix(rng, slices.Delete(hidden, seat, seat+1)...)
}
