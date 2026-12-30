package goban

import (
	"errors"
	"fmt"
	"slices"
)

// Check says what is wrong with a state the rules can't lead to: stones
// without liberties, stones that came from nowhere, a repeated position,
// or a count that doesn't match the board. See game.Checker.
func (g *Game) Check() error {
	b := []byte(g.Board)
	seen := make([]bool, len(b))
	stones := 0
	for p, c := range b {
		if c == Empty {
			continue
		}
		if c != Black && c != White {
			return fmt.Errorf("%s holds %q", g.Name(p), c)
		}
		stones++
		if seen[p] {
			continue
		}
		grp, libs := group(b, g.Size, p)
		if libs == 0 {
			return fmt.Errorf("the group at %s has no liberties", g.Name(p))
		}
		dead := slices.Contains(g.Dead, p)
		for _, q := range grp {
			seen[q] = true
			if slices.Contains(g.Dead, q) != dead {
				return fmt.Errorf("the group at %s is only partly marked dead", g.Name(p))
			}
		}
	}
	for _, p := range g.Dead {
		if p < 0 || p >= len(b) || b[p] == Empty {
			return fmt.Errorf("point %d is marked dead, but holds no stone", p)
		}
	}
	// Every stone placed is on the board or a prisoner, and each made a
	// position of its own.
	played := len(g.History) - 1
	if stones+g.Prisoners[0]+g.Prisoners[1] != played {
		return fmt.Errorf("%d stones and %v prisoners after %d were played", stones, g.Prisoners, played)
	}
	if g.History[played] != hash(g.Board) {
		return errors.New("the last position noted isn't the one on the board")
	}
	if h := slices.Sorted(slices.Values(g.History)); len(slices.Compact(h)) != len(g.History) {
		return errors.New("a position was repeated")
	}
	switch {
	case g.Turn != Black && g.Turn != White:
		return fmt.Errorf("%q is to play", g.Turn)
	case g.Phase == PhasePlay && (g.Passes < 0 || g.Passes > 1 || len(g.Dead) > 0 || g.over()):
		return fmt.Errorf("still playing after %d passes, with %d stones dead", g.Passes, len(g.Dead))
	case g.Phase == PhaseCount && g.over() != (g.Accepted[0] && g.Accepted[1]):
		return fmt.Errorf("over is %v with the count accepted %v", g.over(), g.Accepted)
	case g.Phase != PhasePlay && g.Phase != PhaseCount:
		return fmt.Errorf("phase %q", g.Phase)
	case g.over() && *g.Final != g.count(g.Dead):
		return fmt.Errorf("the final count is %+v, but the board says %+v", *g.Final, g.count(g.Dead))
	}
	return nil
}
