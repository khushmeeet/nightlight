package mahjong

// Hand shapes: splitting a hand into sets, how far it is from ready
// (shanten), and the tiles that would complete it.

// set is a group of three in a concealed hand: a run of three in one suit
// or three of a kind.
type set struct {
	run  bool
	tile Tile // the run's lowest tile, or the triplet's tile
}

// split is one way to read a complete hand: a pair and sets.
type split struct {
	pair Tile
	sets []set
}

// splits returns every way to read c, a hand of 3n+2 tiles, as a pair and
// n sets.
func splits(c counts) []split {
	var out []split
	for p := range Tile(numKinds) {
		if c[p] < 2 {
			continue
		}
		c[p] -= 2
		var acc []set
		var walk func(from Tile)
		walk = func(from Tile) {
			i := from
			for i < numKinds && c[i] == 0 {
				i++
			}
			if i == numKinds {
				out = append(out, split{pair: p, sets: append([]set(nil), acc...)})
				return
			}
			if c[i] >= 3 {
				c[i] -= 3
				acc = append(acc, set{tile: i})
				walk(i)
				acc = acc[:len(acc)-1]
				c[i] += 3
			}
			if !i.honour() && i.num() <= 7 && c[i+1] > 0 && c[i+2] > 0 {
				c[i]--
				c[i+1]--
				c[i+2]--
				acc = append(acc, set{run: true, tile: i})
				walk(i)
				acc = acc[:len(acc)-1]
				c[i]++
				c[i+1]++
				c[i+2]++
			}
		}
		walk(0)
		c[p] += 2
	}
	return out
}

// sevenPairs reports whether c is seven different pairs.
func sevenPairs(c *counts) bool {
	pairs := 0
	for _, k := range c {
		switch k {
		case 0:
		case 2:
			pairs++
		default:
			return false
		}
	}
	return pairs == 7
}

// orphans reports whether c is the thirteen orphans: one of every
// terminal and honour, and a second of one of them.
func orphans(c *counts) bool {
	pair := false
	for t := range Tile(numKinds) {
		switch {
		case !t.yaochu():
			if c[t] != 0 {
				return false
			}
		case c[t] == 0 || c[t] > 2:
			return false
		case c[t] == 2:
			if pair {
				return false
			}
			pair = true
		}
	}
	return pair
}

// complete reports whether c, a concealed hand beside the given number of
// called sets, makes a winning shape.
func complete(c counts, melds int) bool {
	if c.total() != 14-3*melds {
		return false
	}
	if melds == 0 && (sevenPairs(&c) || orphans(&c)) {
		return true
	}
	return len(splits(c)) > 0
}

// waits lists the tiles that would complete c, a concealed hand of 3n+1
// tiles beside the given number of called sets. A tile the hand already
// holds all four of can't come.
func waits(c counts, melds int) []Tile {
	var out []Tile
	for t := range Tile(numKinds) {
		if c[t] >= 4 {
			continue
		}
		c[t]++
		if complete(c, melds) {
			out = append(out, t)
		}
		c[t]--
	}
	return out
}

// shanten is how many tiles c, a concealed hand beside the given number of
// called sets, is from ready: 0 is ready (tenpai), -1 is complete.
func shanten(c counts, melds int) int {
	best := regularShanten(c, melds)
	if melds == 0 {
		best = min(best, pairsShanten(&c), orphansShanten(&c))
	}
	return best
}

func pairsShanten(c *counts) int {
	pairs, kinds := 0, 0
	for _, k := range c {
		if k > 0 {
			kinds++
		}
		if k >= 2 {
			pairs++
		}
	}
	return 6 - pairs + max(0, 7-kinds)
}

func orphansShanten(c *counts) int {
	kinds, pair := 0, 0
	for t := range Tile(numKinds) {
		if t.yaochu() && c[t] > 0 {
			kinds++
			if c[t] >= 2 {
				pair = 1
			}
		}
	}
	return 13 - kinds - pair
}

// regularShanten counts sets, partial sets and a pair: a hand needs four
// sets and a pair, and each set still to make takes a tile per missing
// piece. Sets can't cross suits, so each suit (and the honours) is read
// on its own and the readings are combined.
func regularShanten(c counts, melds int) int {
	var groups [4]readings
	for g := range 4 {
		lo := Tile(9 * g)
		hi := min(lo+9, numKinds)
		groups[g] = read(&c, lo, hi)
	}
	best := 8
	var combine func(g, sets, partials int, pair bool)
	combine = func(g, sets, partials int, pair bool) {
		if g == 4 {
			s := sets + melds
			n := 8 - 2*s - min(partials, 4-s)
			if pair {
				n--
			}
			best = min(best, n)
			return
		}
		for _, r := range groups[g] {
			if r.pair && pair {
				continue
			}
			combine(g+1, sets+r.sets, partials+r.partials, pair || r.pair)
		}
	}
	combine(0, 0, 0, false)
	return best
}

// reading is one way to read the tiles of a suit: so many sets, partial
// sets and perhaps a pair.
type reading struct {
	sets, partials int
	pair           bool
}

// readings is a list of readings.
type readings []reading

// read lists the ways to read the tiles of c from lo up to hi, one suit
// or the honours. A reading that another beats on every count is left
// out.
func read(c *counts, lo, hi Tile) readings {
	// seen marks readings found, by sets, partial sets (at most seven in
	// one suit) and pair.
	var seen [5][8][2]bool
	var walk func(i Tile, r reading)
	walk = func(i Tile, r reading) {
		for i < hi && c[i] == 0 {
			i++
		}
		if i == hi {
			p := 0
			if r.pair {
				p = 1
			}
			seen[r.sets][min(r.partials, 7)][p] = true
			return
		}
		suited := !i.honour()
		run := suited && i.num() <= 7
		if c[i] >= 3 {
			c[i] -= 3
			walk(i, reading{r.sets + 1, r.partials, r.pair})
			c[i] += 3
		}
		if run && c[i+1] > 0 && c[i+2] > 0 {
			c[i]--
			c[i+1]--
			c[i+2]--
			walk(i, reading{r.sets + 1, r.partials, r.pair})
			c[i]++
			c[i+1]++
			c[i+2]++
		}
		if c[i] >= 2 {
			c[i] -= 2
			if !r.pair {
				walk(i, reading{r.sets, r.partials, true})
			}
			walk(i, reading{r.sets, r.partials + 1, r.pair})
			c[i] += 2
		}
		if suited && i.num() <= 8 && c[i+1] > 0 {
			c[i]--
			c[i+1]--
			walk(i, reading{r.sets, r.partials + 1, r.pair})
			c[i]++
			c[i+1]++
		}
		if run && c[i+2] > 0 {
			c[i]--
			c[i+2]--
			walk(i, reading{r.sets, r.partials + 1, r.pair})
			c[i]++
			c[i+2]++
		}
		// Whatever is left of this tile stands alone.
		walk(i+1, r)
	}
	walk(lo, reading{})
	// Keep only readings no other reading beats: with or without a pair,
	// a reading is beaten by one with as many sets and partial sets or
	// more. Going down from the most sets, keep a reading only if it has
	// more partial sets than any reading kept so far.
	var out readings
	for p := range 2 {
		most := -1
		for sets := 4; sets >= 0; sets-- {
			for partials := 7; partials > most; partials-- {
				if seen[sets][partials][p] {
					out = append(out, reading{sets, partials, p == 1})
					most = partials
					break
				}
			}
		}
	}
	return out
}
