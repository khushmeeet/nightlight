package mahjong

import (
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

// BotMove plays a plain, sound game: it always takes a win, discards to
// get closer to ready and to keep the most tiles that would help,
// declares riichi when ready, calls pon only on dragon and value-wind
// pairs (which give a yaku), and against riichi folds a hand that is far
// from ready.
func (Engine) BotMove(gg game.Game, seat int, _ *rand.Rand) string {
	g := gg.(*Game)
	legal := g.Legal(seat)
	switch {
	case len(legal) == 0:
		return ""
	case slices.Contains(legal, "ron"):
		return "ron"
	case slices.Contains(legal, "tsumo"):
		return "tsumo"
	case g.Phase == PhaseShown:
		return "next"
	case g.Phase == PhaseCall:
		t := g.Call.Tile
		if slices.Contains(legal, "pon") && (t.dragon() || t == g.seatWind(seat) || t == g.roundWind()) {
			return "pon"
		}
		return "skip"
	}
	return g.botDiscard(seat, legal)
}

func (g *Game) botDiscard(seat int, legal []string) string {
	p := &g.Players[seat]
	var options []Tile
	for _, m := range legal {
		if t, ok := strings.CutPrefix(m, "d:"); ok {
			tile, _ := ParseTile(t)
			options = append(options, tile)
		}
	}
	if len(options) == 1 {
		return "d:" + options[0].String()
	}
	seen := g.seen(seat)
	c := p.counts()
	melds := len(p.Melds)

	type choice struct {
		tile    Tile
		shanten int
		ukeire  int
	}
	var choices []choice
	best := 99
	for _, t := range options {
		c[t]--
		s := shanten(c, melds)
		choices = append(choices, choice{tile: t, shanten: s})
		best = min(best, s)
		c[t]++
	}
	// Count the useful tiles only for the discards that keep the hand
	// closest to ready.
	for i := range choices {
		ch := &choices[i]
		if ch.shanten > best {
			continue
		}
		c[ch.tile]--
		for k := range Tile(numKinds) {
			left := 4 - int(seen[k]) - int(c[k])
			if left <= 0 || !near(&c, k) {
				continue
			}
			c[k]++
			if shanten(c, melds) < ch.shanten {
				ch.ukeire += left
			}
			c[k]--
		}
		c[ch.tile]++
	}

	if best >= 2 {
		if t, ok := g.safest(seat, options); ok {
			return "d:" + t.String()
		}
	}

	pick := choices[0]
	for _, ch := range choices[1:] {
		switch {
		case ch.shanten < pick.shanten,
			ch.shanten == pick.shanten && ch.ukeire > pick.ukeire,
			ch.shanten == pick.shanten && ch.ukeire == pick.ukeire && edge(ch.tile) > edge(pick.tile):
			pick = ch
		}
	}
	if r := "riichi:" + pick.tile.String(); slices.Contains(legal, r) && pick.ukeire > 0 {
		return r
	}
	return "d:" + pick.tile.String()
}

// near reports whether tile k could join something in hand c: a copy of
// it, or a tile up to two away in its suit.
func near(c *counts, k Tile) bool {
	if c[k] > 0 {
		return true
	}
	if k.honour() {
		return false
	}
	for d := -2; d <= 2; d++ {
		if t, ok := inSuit(k, d); ok && c[t] > 0 {
			return true
		}
	}
	return false
}

// edge ranks how little a tile is worth keeping, all else equal: honours,
// then terminals, then the rest.
func edge(t Tile) int {
	switch {
	case t.honour():
		return 2
	case t.terminal():
		return 1
	}
	return 0
}

// seen counts the tiles seat can see outside its own hand: every pond,
// every called set and the dora indicators.
func (g *Game) seen(seat int) counts {
	var c counts
	for _, p := range g.Players {
		for _, d := range p.Discards {
			if !d.Called {
				c[d.Tile]++
			}
		}
		for _, m := range p.Melds {
			for _, t := range m.Tiles {
				c[t]++
			}
		}
	}
	for _, t := range g.indicators() {
		c[t]++
	}
	return c
}

// safest is the discard least likely to deal in to a player in riichi:
// one they have discarded themselves, then honours that are mostly out,
// then terminals. It reports false when nobody else is in riichi.
func (g *Game) safest(seat int, options []Tile) (Tile, bool) {
	var threats []int
	for s, p := range g.Players {
		if s != seat && p.Riichi {
			threats = append(threats, s)
		}
	}
	if len(threats) == 0 {
		return 0, false
	}
	seen := g.seen(seat)
	danger := func(t Tile) int {
		safe := 0
		for _, s := range threats {
			if slices.ContainsFunc(g.Players[s].Discards, func(d Discard) bool { return d.Tile == t }) {
				safe++
			}
		}
		if safe == len(threats) {
			return 0
		}
		switch {
		case t.honour() && seen[t] >= 2:
			return 1
		case t.honour():
			return 2
		case t.terminal():
			return 3
		}
		return 4
	}
	best := options[0]
	for _, t := range options[1:] {
		if danger(t) < danger(best) {
			best = t
		}
	}
	return best, true
}
