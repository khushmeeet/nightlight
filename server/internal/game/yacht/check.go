package yacht

import (
	"errors"
	"fmt"
)

// Check says what is wrong with a state the rules can't lead to: a score
// no dice give, a player with too many turns, or dice that don't match the
// rolls taken. See game.Checker.
func (g *Game) Check() error {
	if g.Turn < 0 || g.Turn >= len(g.Cards) {
		return fmt.Errorf("seat %d is to move", g.Turn)
	}
	left := 0
	for i := range g.Cards {
		c := &g.Cards[i]
		if err := c.check(); err != nil {
			return fmt.Errorf("seat %d: %w", i, err)
		}
		if g.gone(i) {
			continue
		}
		left++
		// Players take turns in seat order, a box a turn.
		want := g.Cards[g.Turn].filled()
		if i < g.Turn {
			want++
		}
		if n := c.filled(); !g.Over && n != want {
			return fmt.Errorf("seat %d has filled %d boxes on seat %d's turn, not %d", i, n, g.Turn, want)
		}
	}
	for _, d := range g.Dice {
		if d < 0 || d > 6 || (d == 0) != (g.Rolls == 0) {
			return fmt.Errorf("dice %v after %d rolls", g.Dice, g.Rolls)
		}
	}
	switch {
	case g.Rolls < 0 || g.Rolls > maxRolls:
		return fmt.Errorf("%d rolls in a turn", g.Rolls)
	case !g.Over && g.gone(g.Turn):
		return fmt.Errorf("seat %d left, but is to move", g.Turn)
	case g.Over != (g.done() || left == 1 && len(g.Cards) > 1):
		return fmt.Errorf("over is %v with %d players left and every card full %v", g.Over, left, g.done())
	case left == 0:
		return errors.New("nobody is left")
	}
	return nil
}

func (c *Card) filled() int {
	n := 0
	for b := range numBoxes {
		if !c.open(b) {
			n++
		}
	}
	return n
}

// check looks for scores the boxes can't hold.
func (c *Card) check() error {
	for b, s := range c.Boxes {
		ok := s == -1 || s == 0
		switch b := Box(b); b {
		case Ones, Twos, Threes, Fours, Fives, Sixes:
			n := int(b) + 1
			ok = ok || s > 0 && s <= numDice*n && s%n == 0
		case ThreeKind, FourKind, Chance:
			ok = ok || s >= numDice && s <= 6*numDice
		case FullHouse:
			ok = ok || s == 25
		case SmallStraight:
			ok = ok || s == 30
		case LargeStraight:
			ok = ok || s == 40
		case Yacht:
			ok = ok || s == 50
		}
		if !ok {
			return fmt.Errorf("%d in the %s box", s, Box(b))
		}
	}
	if c.Boxes[Chance] == 0 {
		return errors.New("no points for chance")
	}
	if c.Yachts < 0 || c.Yachts > 0 && c.Boxes[Yacht] != 50 {
		return fmt.Errorf("%d bonus yachts with %d in the yacht box", c.Yachts, c.Boxes[Yacht])
	}
	return nil
}
