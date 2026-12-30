package mahjong

import (
	"errors"
	"fmt"
	"math/rand/v2"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

// Check says what is wrong with a state the rules can't lead to: a set of
// tiles that isn't whole, points made or lost, or hands of the wrong size.
// See game.Checker.
func (g *Game) Check() error {
	// Each kan sets the last tile of the live wall aside, never to be seen,
	// and the game doesn't keep it.
	aside := 0
	for t, n := range g.tiles() {
		if n < 0 || n > 4 {
			return fmt.Errorf("%d tiles %s in play", n, Tile(t))
		}
		aside += 4 - int(n)
	}
	if aside != g.Kans {
		return fmt.Errorf("%d tiles missing after %d kans", aside, g.Kans)
	}
	points, kans := riichiCost*g.Sticks, 0
	for s := range g.Players {
		p := &g.Players[s]
		points += p.Points
		size := len(p.Hand) + 3*len(p.Melds)
		if p.Drawn != nil {
			size++
		}
		// The player to discard holds a tile more than the others.
		want := 13
		if g.Phase == PhaseDiscard && s == g.Turn {
			want = 14
		}
		if size != want && (g.Phase == PhaseDiscard || g.Phase == PhaseCall || size != 14) {
			return fmt.Errorf("seat %d holds %d tiles, not %d, in phase %s on seat %d's turn", s, size, want, g.Phase, g.Turn)
		}
		if p.Drawn != nil && s != g.Turn {
			return fmt.Errorf("seat %d drew a tile on seat %d's turn", s, g.Turn)
		}
		if p.Riichi && !p.closed() {
			return fmt.Errorf("seat %d is in riichi with an open hand", s)
		}
		for _, m := range p.Melds {
			if m.kan() {
				kans++
			}
		}
	}
	switch {
	case points != players*startPoints:
		return fmt.Errorf("%d points in all, not %d", points, players*startPoints)
	case kans != g.Kans || kans > 4:
		return fmt.Errorf("%d kans on the table, but %d counted", kans, g.Kans)
	case g.Sticks < 0 || g.Honba < 0 || g.Round < 0 || g.Round >= g.hands() || g.Turn < 0 || g.Turn >= players:
		return fmt.Errorf("round %d, turn %d, %d repeats and %d sticks", g.Round, g.Turn, g.Honba, g.Sticks)
	case g.Phase == PhaseShown && len(g.Ready) != players:
		return fmt.Errorf("waiting for %v to see the hand", g.Ready)
	case (g.Phase == PhaseShown || g.Phase == PhaseOver) && g.Last == nil:
		return errors.New("the hand is over, but there is no outcome")
	case (g.Phase == PhaseCall) != (g.Call != nil):
		return fmt.Errorf("a call %+v in phase %s", g.Call, g.Phase)
	case g.Call != nil && len(g.Call.Options[g.Call.From]) > 0:
		return fmt.Errorf("seat %d may call its own discard", g.Call.From)
	}
	return nil
}

// tiles counts every tile in the game, wherever it is.
func (g *Game) tiles() counts {
	var c counts
	for _, t := range g.Wall {
		c[t]++
	}
	for _, t := range g.Dead {
		c[t]++
	}
	// The replacement tiles drawn after a kan are still in the dead wall.
	for i := range g.Kans {
		c[g.Dead[i]]--
	}
	for _, p := range g.Players {
		for _, t := range p.Hand {
			c[t]++
		}
		if p.Drawn != nil {
			c[*p.Drawn]++
		}
		for _, m := range p.Melds {
			for i, t := range m.Tiles {
				// A called tile is counted in the pond it came from.
				if m.From >= 0 && i == 0 {
					continue
				}
				c[t]++
			}
		}
		for _, d := range p.Discards {
			c[d.Tile]++
		}
	}
	if g.Phase == PhaseCall && g.Call.Chankan {
		c[g.Call.Tile]++ // taken from the hand, not yet on the kan
	}
	return c
}

// Reshuffle deals the other hands, the wall and the face-down part of the
// dead wall again, and picks anew which of the others are asked about a
// discard. See game.Secrets.
func (g *Game) Reshuffle(seat int, rng *rand.Rand) {
	hidden := [][]Tile{g.Wall, g.Dead[g.Kans:4], g.Dead[5+g.Kans:]}
	for i := range g.Players {
		p := &g.Players[i]
		if i == seat {
			continue
		}
		hidden = append(hidden, p.Hand)
		if p.Drawn != nil {
			drawn := []Tile{*p.Drawn}
			p.Drawn = &drawn[0]
			hidden = append(hidden, drawn)
		}
	}
	game.Mix(rng, hidden...)
	if c := g.Call; c != nil {
		var others []int
		for s := range g.Players {
			if s != seat && s != c.From {
				others = append(others, s)
			}
		}
		rng.Shuffle(len(others), func(i, j int) {
			a, b := others[i], others[j]
			c.Options[a], c.Options[b] = c.Options[b], c.Options[a]
			c.Answers[a], c.Answers[b] = c.Answers[b], c.Answers[a]
		})
	}
}
