package dominoes

import (
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

// Check says what is wrong with a state the rules can't lead to: a tile in
// two places or none, ends of the line that don't match, or play going on
// past the end of a hand or the game. See game.Checker.
func (g *Game) Check() error {
	seen := map[Tile]bool{}
	for _, t := range slices.Concat(slices.Concat(g.Hands...), g.Boneyard, g.Line) {
		if t.A > t.B {
			t = t.flip()
		}
		if t.A < 0 || t.B > 6 {
			return fmt.Errorf("%s is no tile", t)
		}
		if seen[t] {
			return fmt.Errorf("%s is in play twice", t)
		}
		seen[t] = true
	}
	// In the block game, tiles nobody was dealt sit out the hand.
	if g.Variant == Draw && len(seen) != len(set()) {
		return fmt.Errorf("%d tiles in play, not %d", len(seen), len(set()))
	}
	for i := 1; i < len(g.Line); i++ {
		if g.Line[i-1].B != g.Line[i].A {
			return fmt.Errorf("%s doesn't match %s in the line", g.Line[i], g.Line[i-1])
		}
	}
	for i, h := range g.Hands {
		if g.gone(i) && len(h) > 0 {
			return fmt.Errorf("seat %d left, but holds %d tiles", i, len(h))
		}
		if !g.Over && !g.gone(i) && len(h) == 0 {
			return fmt.Errorf("the hand goes on, but seat %d has no tiles", i)
		}
	}
	in := func(s int) bool { return s >= 0 && s < g.players() && !g.gone(s) }
	switch {
	case g.Over != (g.high() >= g.Target || g.playing() == 1):
		return fmt.Errorf("over is %v at %v, playing to %d with %d players", g.Over, g.Scores, g.Target, g.playing())
	case g.Over:
		return nil
	case !in(g.Turn) || !in(g.Leader):
		return fmt.Errorf("seat %d is to move, and seat %d led", g.Turn, g.Leader)
	case g.Passes < 0 || g.Passes >= g.playing():
		return fmt.Errorf("%d passes by %d players", g.Passes, g.playing())
	case g.Lead != nil && (len(g.Line) > 0 || !slices.Contains(g.Hands[g.Leader], *g.Lead)):
		return fmt.Errorf("seat %d can't lead %s", g.Leader, g.Lead)
	}
	return nil
}

// Reshuffle deals the other hands and the boneyard again. See
// game.Secrets.
func (g *Game) Reshuffle(seat int, rng *rand.Rand) {
	hidden := slices.Clone(g.Hands)
	hidden[seat] = g.Boneyard
	game.Mix(rng, hidden...)
}
