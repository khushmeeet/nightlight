package ludo

import (
	"fmt"
	"slices"
)

// Check says what is wrong with a state the rules can't lead to: tokens
// off the board, two players sharing a square that isn't safe, or an end
// that doesn't match the tokens. See game.Checker.
func (g *Game) Check() error {
	q := slices.Sorted(slices.Values(g.Quarters))
	if q[0] < 0 || q[len(q)-1] > 3 || len(slices.Compact(q)) != len(g.Quarters) {
		return fmt.Errorf("corners %v", g.Quarters)
	}
	on := map[int]int{} // who is on each square that isn't safe
	left := 0
	for s, ts := range g.Tokens {
		if !g.gone(s) {
			left++
		}
		for _, pos := range ts {
			if pos < Yard || pos > Home {
				return fmt.Errorf("seat %d has a token at %d", s, pos)
			}
			if g.gone(s) && pos != Yard {
				return fmt.Errorf("seat %d left, but has a token at %d", s, pos)
			}
			sq := g.Square(s, pos)
			if sq < 0 || Safe(sq) {
				continue
			}
			if other, ok := on[sq]; ok && other != s {
				return fmt.Errorf("seats %d and %d share square %d", other, s, sq)
			}
			on[sq] = s
		}
		if g.finished(s) && g.Winner != s+1 {
			return fmt.Errorf("seat %d is home, but the winner is %d", s, g.Winner-1)
		}
	}
	if g.over() {
		w := g.Winner - 1
		if w < 0 || w >= len(g.Tokens) || g.gone(w) || !g.finished(w) && left > 1 {
			return fmt.Errorf("seat %d won with tokens %v and %d players left", w, g.Tokens, left)
		}
		return nil
	}
	switch {
	case left < 2:
		return fmt.Errorf("the game goes on with %d players", left)
	case g.Turn < 0 || g.Turn >= len(g.Tokens) || g.gone(g.Turn):
		return fmt.Errorf("seat %d is to move", g.Turn)
	case g.Phase == PhaseMove && (g.Roll < 1 || g.Roll > 6):
		return fmt.Errorf("moving a roll of %d", g.Roll)
	case g.Phase != PhaseMove && g.Phase != PhaseRoll:
		return fmt.Errorf("phase %q", g.Phase)
	}
	return nil
}
