package chess

import (
	"fmt"
	"slices"
)

// Check says what is wrong with a state the rules can't lead to: missing
// kings, pawns on the last rank, a king left in check, or an end that
// doesn't match the board. See game.Checker.
func (g *Game) Check() error {
	var kings, pawns, pieces [2]int
	for sq, p := range g.pos.board {
		s := side(p)
		if s < 0 {
			continue
		}
		pieces[s]++
		switch p {
		case 'K', 'k':
			kings[s]++
		case 'P', 'p':
			pawns[s]++
			if sq < 8 || sq >= 56 {
				return fmt.Errorf("a pawn on %s", squareName(sq))
			}
		}
	}
	for s := range 2 {
		if kings[s] != 1 || pawns[s] > 8 || pieces[s] > 16 {
			return fmt.Errorf("side %d has %d pieces, %d kings and %d pawns", s, pieces[s], kings[s], pawns[s])
		}
	}
	legal := g.pos.legalMoves()
	switch {
	case g.pos.attacked(g.pos.king(1-g.pos.turn), g.pos.turn):
		return fmt.Errorf("the side that just moved is in check: %s", g.pos.fen())
	case len(g.history) != len(g.Moves):
		return fmt.Errorf("%d moves, but %d in the history", len(g.Moves), len(g.history))
	case !slices.Equal(g.legal, legal):
		return fmt.Errorf("the legal moves noted aren't those of %s", g.pos.fen())
	case (len(legal) == 0) != (g.end == EndCheckmate || g.end == EndStalemate):
		return fmt.Errorf("%d legal moves, but the end is %q", len(legal), g.end)
	case len(legal) == 0 && g.pos.inCheck() != (g.end == EndCheckmate):
		return fmt.Errorf("in check %v, but the end is %q", g.pos.inCheck(), g.end)
	case g.pos.halfmove >= fiftyMoveLimit && g.end == "":
		return fmt.Errorf("the game goes on after %d half-moves without progress", g.pos.halfmove)
	}
	return nil
}
