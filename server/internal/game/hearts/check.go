package hearts

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/game/cards"
)

// Check says what is wrong with a state the rules can't lead to: a card in
// two places, hands of the wrong size, points that went missing, or a score
// that doesn't match the hands played. See game.Checker.
func (g *Game) Check() error {
	trick := make([]cards.Card, len(g.Trick))
	for i, p := range g.Trick {
		trick[i] = p.Card
		if p.Seat != (g.Trick[0].Seat+i)%players {
			return fmt.Errorf("seat %d played out of turn in the trick %v", p.Seat, g.Trick)
		}
	}
	if err := cards.CheckUnique(slices.Concat(g.Hands[:], g.Passing[:], [][]cards.Card{trick})...); err != nil {
		return err
	}
	// Points in play and points taken always make 26.
	total := 0
	for _, c := range slices.Concat(slices.Concat(g.Hands[:]...), slices.Concat(g.Passing[:]...), trick) {
		total += points(c)
	}
	for i := range players {
		total += g.Taken[i]
		want := 13 - g.Tricks
		if slices.ContainsFunc(g.Trick, func(p Play) bool { return p.Seat == i }) {
			want--
		}
		if n := len(g.Hands[i]) + len(g.Passing[i]); n != want {
			return fmt.Errorf("seat %d holds %d cards after %d tricks, not %d", i, n, g.Tricks, want)
		}
		if n := len(g.Passing[i]); n != 0 && n != passCount {
			return fmt.Errorf("seat %d is passing %d cards", i, n)
		}
	}
	if total != moonPoints {
		return fmt.Errorf("%d points in the hand, not %d", total, moonPoints)
	}
	var scores [players]int
	for h, cost := range g.History {
		sum := 0
		for i, c := range cost {
			scores[i] += c
			sum += c
		}
		if sum != moonPoints && sum != 3*moonPoints {
			return fmt.Errorf("hand %d cost %v", h+1, cost)
		}
	}
	switch {
	case scores != g.Scores:
		return fmt.Errorf("the scores are %v, but the hands add up to %v", g.Scores, scores)
	case g.Over != (slices.Max(g.Scores[:]) >= g.Target):
		return fmt.Errorf("over is %v at %v, playing to %d", g.Over, g.Scores, g.Target)
	case g.Over:
		return nil
	case g.Deal != len(g.History):
		return fmt.Errorf("deal %d after %d hands", g.Deal, len(g.History))
	case g.Phase == PhasePass && (g.passOffset() == 0 || g.Tricks > 0 || len(trick) > 0):
		return errors.New("passing in a hand that has begun, or that nobody passes in")
	case g.Phase == PhasePlay && len(slices.Concat(g.Passing[:]...)) > 0:
		return errors.New("cards are still being passed during play")
	case g.Phase != PhasePass && g.Phase != PhasePlay:
		return fmt.Errorf("phase %q", g.Phase)
	case g.Phase == PhasePlay && len(trick) > 0 && g.Turn != (g.Trick[0].Seat+len(trick))%players:
		return fmt.Errorf("seat %d is to play to the trick %v", g.Turn, g.Trick)
	case len(trick) >= players:
		return fmt.Errorf("%d cards in a trick", len(trick))
	}
	return nil
}

// Reshuffle deals the other players' cards again. See game.Secrets.
func (g *Game) Reshuffle(seat int, rng *rand.Rand) {
	var hidden [][]cards.Card
	for i := range players {
		if i != seat {
			hidden = append(hidden, g.Hands[i], g.Passing[i])
		}
	}
	game.Mix(rng, hidden...)
}
