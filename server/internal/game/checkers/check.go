package checkers

import (
	"errors"
	"fmt"
)

// Check says what is wrong with a state the rules can't lead to: extra
// pieces, a man on the far row that wasn't crowned, or an end that doesn't
// match the board. See game.Checker.
func (g *Game) Check() error {
	b := g.board()
	var pieces [2]int
	for i, p := range b {
		row, _ := coords(i)
		switch {
		case p == Empty:
			continue
		case owner(p) < 0:
			return fmt.Errorf("square %d holds %q", i+1, p)
		case p == DarkMan && row == 7, p == LightMan && row == 0:
			return fmt.Errorf("the man on square %d should be a king", i+1)
		}
		pieces[owner(p)]++
	}
	if pieces[0] > 12 || pieces[1] > 12 {
		return fmt.Errorf("%d pieces against %d", pieces[0], pieces[1])
	}
	if g.Turn&^1 != 0 {
		return fmt.Errorf("seat %d is to move", g.Turn)
	}
	stuck := len(b.moves(g.Turn)) == 0
	switch {
	case g.Quiet < 0 || g.Quiet > quietLimit:
		return fmt.Errorf("%d quiet moves", g.Quiet)
	case g.Over != (stuck || g.Quiet == quietLimit):
		return fmt.Errorf("over is %v with seat %d stuck %v after %d quiet moves", g.Over, g.Turn, stuck, g.Quiet)
	case stuck && g.Winner != 1-g.Turn:
		return fmt.Errorf("seat %d can't move, but the winner is %d", g.Turn, g.Winner)
	case !stuck && g.Winner != -1:
		return errors.New("there is a winner, but nobody is stuck")
	}
	return nil
}
