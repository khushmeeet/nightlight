package fourinarow

import "fmt"

// Check says what is wrong with a state the rules can't lead to: discs in
// mid-air, a player with too many turns, or an end that doesn't match the
// board. See game.Checker.
func (g *Game) Check() error {
	var discs [2]int
	line := -1 // whose line of four is on the board
	for r := range Rows {
		for c := range Cols {
			v := g.Cells[r][c]
			switch {
			case v == 0:
				continue
			case v < 0 || v > 2:
				return fmt.Errorf("cell %d,%d holds %d", r, c, v)
			case r > 0 && g.Cells[r-1][c] == 0:
				return fmt.Errorf("the disc at %d,%d has nothing under it", r, c)
			}
			discs[v-1]++
			if g.lineThrough(r, c) != nil {
				line = int(v) - 1
			}
		}
	}
	// Seat 0 goes first, so the counts say who moved last.
	last := 1
	switch discs[0] - discs[1] {
	case 0:
	case 1:
		last = 0
	default:
		return fmt.Errorf("%d discs against %d", discs[0], discs[1])
	}
	switch {
	case g.Over != (line >= 0 || g.full()):
		return fmt.Errorf("over is %v with a line by seat %d and full %v", g.Over, line, g.full())
	case g.Winner != line:
		return fmt.Errorf("the winner is %d, but the line is seat %d's", g.Winner, line)
	case !g.Over && g.Turn != 1-last:
		return fmt.Errorf("seat %d is to move after seat %d moved", g.Turn, last)
	}
	return nil
}
