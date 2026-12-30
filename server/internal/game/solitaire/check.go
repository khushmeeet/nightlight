package solitaire

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/game/cards"
)

// Check says what is wrong with a state the rules can't lead to: a deck
// that isn't whole, a pile out of order, or a layout the moves don't lead
// to. See game.Checker.
func (g *Game) Check() error {
	if err := g.State.check(); err != nil {
		return err
	}
	s := g.Start.clone()
	for _, m := range g.Log {
		s.apply(m, g.Draw)
	}
	if !s.equal(&g.State) {
		return fmt.Errorf("the %d moves made don't lead to the layout", len(g.Log))
	}
	return nil
}

func (s *State) check() error {
	piles := slices.Concat([][]cards.Card{s.Stock, s.Waste}, s.Foundations[:])
	for _, c := range s.Columns {
		piles = append(piles, c.Hidden, c.Shown)
	}
	if err := cards.CheckDeck(piles...); err != nil {
		return err
	}
	for i, f := range s.Foundations {
		for k, c := range f {
			if c.Suit != cards.Suits[i] || value(c) != k+1 {
				return fmt.Errorf("%s is card %d on foundation %d", c, k+1, i)
			}
		}
	}
	for i, c := range s.Columns {
		if len(c.Shown) == 0 && len(c.Hidden) > 0 {
			return fmt.Errorf("column %d has no card face up", i)
		}
		if !s.runFrom(i, 0) {
			return fmt.Errorf("column %d shows %v, which is no run", i, c.Shown)
		}
	}
	if s.Score < 0 || s.Moves < 0 || s.Passes < 0 {
		return errors.New("a count below zero")
	}
	return nil
}

// equal reports whether the two layouts are the same, whether an empty
// pile is nil or not.
func (s *State) equal(o *State) bool {
	for i := range s.Foundations {
		if !slices.Equal(s.Foundations[i], o.Foundations[i]) {
			return false
		}
	}
	for i := range s.Columns {
		if !slices.Equal(s.Columns[i].Hidden, o.Columns[i].Hidden) || !slices.Equal(s.Columns[i].Shown, o.Columns[i].Shown) {
			return false
		}
	}
	return slices.Equal(s.Stock, o.Stock) && slices.Equal(s.Waste, o.Waste) &&
		s.Moves == o.Moves && s.Score == o.Score && s.Passes == o.Passes && s.Progress == o.Progress
}

// Reshuffle deals the stock and the face-down cards again. See
// game.Secrets.
func (g *Game) Reshuffle(_ int, rng *rand.Rand) {
	hidden := [][]cards.Card{g.State.Stock}
	for _, c := range g.State.Columns {
		hidden = append(hidden, c.Hidden)
	}
	game.Mix(rng, hidden...)
}
