package backgammon

import (
	"fmt"
	"slices"
)

// Check says what is wrong with a state the rules can't lead to: checkers
// gained or lost, a turn that doesn't follow from its roll, or a score that
// doesn't match the games. See game.Checker.
func (g *Game) Check() error {
	if err := g.Position.check(); err != nil {
		return err
	}
	if err := g.TurnStart.check(); err != nil {
		return fmt.Errorf("at the start of the turn: %w", err)
	}
	var score [2]int
	for _, r := range g.Games {
		score[r.Winner] += r.Points
	}
	ended := max(g.Score[0], g.Score[1]) >= g.Match
	switch {
	case score != g.Score:
		return fmt.Errorf("the score is %v, but the games add up to %v", g.Score, score)
	case g.Over != ended:
		return fmt.Errorf("over is %v at %v in a match to %d", g.Over, g.Score, g.Match)
	case g.Turn&^1 != 0:
		return fmt.Errorf("seat %d is to move", g.Turn)
	case g.CubeValue < 1 || g.CubeValue > maxCube || g.CubeValue&(g.CubeValue-1) != 0:
		return fmt.Errorf("the cube shows %d", g.CubeValue)
	case (g.CubeValue == 1) != (g.CubeOwner == -1), g.CubeOwner < -1 || g.CubeOwner > 1:
		return fmt.Errorf("seat %d owns the cube at %d", g.CubeOwner, g.CubeValue)
	case (!g.Cube || g.Crawford) && g.CubeValue != 1 && !g.Over:
		return fmt.Errorf("the cube shows %d in a game without it", g.CubeValue)
	case g.Crawford && !g.Over && max(g.Score[0], g.Score[1]) != g.Match-1:
		return fmt.Errorf("the Crawford game at %v in a match to %d", g.Score, g.Match)
	case g.Over:
		return nil
	case g.Off[0] == checkers || g.Off[1] == checkers:
		return fmt.Errorf("the game goes on with %v borne off", g.Off)
	}
	switch g.Phase {
	case PhaseRoll, PhaseDecide:
		if len(g.Dice) > 0 || len(g.Moves) > 0 {
			return fmt.Errorf("dice %v and moves %v before the roll", g.Dice, g.Moves)
		}
		if g.Phase == PhaseDecide && !g.canDouble() {
			return fmt.Errorf("seat %d doubled, but may not", g.Turn)
		}
	case PhaseMove:
		return g.checkTurn()
	default:
		return fmt.Errorf("phase %q", g.Phase)
	}
	return nil
}

// checkTurn plays the turn's moves again from its start: they must lead to
// the board and the dice as they are.
func (g *Game) checkTurn() error {
	pos := g.TurnStart
	dice := []int{g.Roll[0], g.Roll[1]}
	if g.Roll[0] == g.Roll[1] {
		dice = append(dice, dice...)
	}
	for _, m := range g.Moves {
		s, ok := parseStep(m)
		if !ok || !slices.Contains(dice, s.Die) || !pos.can(g.Turn, s) {
			return fmt.Errorf("the turn has the move %q, which a roll of %v doesn't allow", m, g.Roll)
		}
		pos.step(g.Turn, s)
		dice = without(dice, s.Die)
	}
	if pos != g.Position {
		return fmt.Errorf("the moves %v don't lead to the board", g.Moves)
	}
	if !slices.Equal(slices.Sorted(slices.Values(dice)), slices.Sorted(slices.Values(g.Dice))) {
		return fmt.Errorf("the dice left are %v, not %v", g.Dice, dice)
	}
	return nil
}

// check counts each side's checkers.
func (p *Position) check() error {
	for seat := range 2 {
		n := p.Bar[seat] + p.Off[seat]
		for r := range points {
			n += p.count(seat, r)
		}
		if n != checkers || p.Bar[seat] < 0 || p.Off[seat] < 0 {
			return fmt.Errorf("seat %d has %d checkers, %d of them on the bar and %d off", seat, n, p.Bar[seat], p.Off[seat])
		}
	}
	return nil
}
