package goban

import (
	"math/rand/v2"
	"slices"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

// BotMove plays a simple, steady game. It takes stones it can capture,
// rescues its own stones in atari, puts the other side's stones in atari,
// and keeps out of atari itself. Early on it prefers the third and fourth
// lines; it never fills its own eyes or plays inside territory that is
// already settled, and passes once nothing useful is left. While counting
// it accepts a marking that matches its own reading of the board, and
// otherwise corrects the first group it disagrees about.
func (Engine) BotMove(gg game.Game, seat int, rng *rand.Rand) string {
	g := gg.(*Game)
	if g.Phase == PhaseCount {
		return g.botCount()
	}
	me := g.Turn
	// Answer a pass with a pass when ahead, and stop a game that has gone
	// on far too long.
	if g.Moves > 3*g.Size*g.Size || (g.Last == "pass" && g.ahead(me)) {
		return "pass"
	}
	b := []byte(g.Board)
	// Small areas surrounded by one colour are settled; big ones are still
	// open to play in.
	settled := make([]bool, len(b))
	for _, r := range regions(b, g.Size) {
		if r.owner != 0 && len(r.points) <= max(6, g.Size*g.Size/10) {
			for _, p := range r.points {
				settled[p] = true
			}
		}
	}
	best, bestScore := -1, 0.5
	var nb []int
	for p := range b {
		if b[p] != Empty || g.ownEye(p, me) {
			continue
		}
		board, taken, ok := g.try(p)
		if !ok {
			continue
		}
		after := []byte(board)
		score := rng.Float64()
		score += 10 * float64(taken)
		// Stones of its own this saves from atari, and the other side's it
		// puts in atari.
		for _, n := range neighbours(g.Size, p, nb[:0]) {
			switch b[n] {
			case me:
				if stones, libs := group(b, g.Size, n); libs == 1 {
					if _, now := group(after, g.Size, p); now >= 2 {
						score += 8 * float64(len(stones))
					}
				}
			case other(me):
				if after[n] == other(me) {
					if stones, libs := group(after, g.Size, n); libs == 1 {
						score += 3 * float64(len(stones))
					}
				}
			}
		}
		// Self-atari, unless it took something.
		if stones, libs := group(after, g.Size, p); libs == 1 && taken == 0 {
			score -= 10*float64(len(stones)) + 5
		}
		if settled[p] && taken == 0 && score < 5 {
			continue // inside territory that is already decided
		}
		score += g.shape(p, b)
		if score > bestScore {
			best, bestScore = p, score
		}
	}
	if best < 0 {
		return "pass"
	}
	return g.Name(best)
}

// shape scores a point by where it is: the third and fourth lines early
// on, never the first line, and near other stones once play has begun.
func (g *Game) shape(p int, b []byte) float64 {
	r, c := p/g.Size, p%g.Size
	line := min(r, c, g.Size-1-r, g.Size-1-c) // 0 is the edge
	score := 0.0
	switch {
	case line == 0:
		score -= 3
	case line == 1:
		score -= 1
	case g.Moves < g.Size && (line == 2 || line == 3):
		score += 2
	}
	near := false
	for dr := -2; dr <= 2 && !near; dr++ {
		for dc := -2; dc <= 2; dc++ {
			rr, cc := r+dr, c+dc
			if rr >= 0 && rr < g.Size && cc >= 0 && cc < g.Size && b[rr*g.Size+cc] != Empty {
				near = true
				break
			}
		}
	}
	if near {
		score += 1
	}
	return score
}

// ownEye reports whether p is an eye of colour c: every neighbour is c's,
// and c holds enough of the diagonals that the eye can't be broken.
func (g *Game) ownEye(p int, c byte) bool {
	for _, n := range neighbours(g.Size, p, nil) {
		if g.Board[n] != c {
			return false
		}
	}
	r, col := p/g.Size, p%g.Size
	bad, edge := 0, false
	for _, d := range [][2]int{{-1, -1}, {-1, 1}, {1, -1}, {1, 1}} {
		rr, cc := r+d[0], col+d[1]
		if rr < 0 || rr >= g.Size || cc < 0 || cc >= g.Size {
			edge = true
			continue
		}
		if g.Board[rr*g.Size+cc] == other(c) {
			bad++
		}
	}
	if edge {
		return bad == 0
	}
	return bad <= 1
}

// ahead reports whether colour c leads on a count of the board as it is.
func (g *Game) ahead(c byte) bool {
	n := g.count(g.estimateDead())
	i := colourIndex(c)
	return n.Halves[i] > n.Halves[1-i]
}

// botCount accepts the marking if it matches its own estimate of the dead
// stones, and otherwise toggles the first group it reads differently. Its
// estimate is only a guess, so it disputes a group once: a group already
// marked twice (the other player's mark, the bot's answer, and the other
// player's again) is left as the other player has it.
func (g *Game) botCount() string {
	want := g.estimateDead()
	for p := range g.Board {
		if slices.Contains(want, p) == slices.Contains(g.Dead, p) {
			continue
		}
		stones, _ := group([]byte(g.Board), g.Size, p)
		marks := 0
		for _, m := range g.Marks {
			if slices.Contains(stones, m) {
				marks++
			}
		}
		if marks < 2 {
			return "mark:" + g.Name(p)
		}
	}
	return "accept"
}
