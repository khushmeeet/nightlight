package mahjong

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
)

// Tile is one of the 34 kinds of tile: characters (m1–m9), dots (p1–p9)
// and bamboo (s1–s9), the four winds (wE wS wW wN) and the three dragons
// (dW white, dG green, dR red). There are four of each.
type Tile int8

const numKinds = 34

// The honour tiles.
const (
	East  Tile = 27
	South Tile = 28
	West  Tile = 29
	North Tile = 30
	Haku  Tile = 31 // white dragon
	Hatsu Tile = 32 // green dragon
	Chun  Tile = 33 // red dragon
)

var codes = func() [numKinds]string {
	var out [numKinds]string
	for i := range 27 {
		out[i] = fmt.Sprintf("%c%d", "mps"[i/9], i%9+1)
	}
	copy(out[27:], []string{"wE", "wS", "wW", "wN", "dW", "dG", "dR"})
	return out
}()

func (t Tile) String() string {
	if t < 0 || t >= numKinds {
		return "?"
	}
	return codes[t]
}

// ParseTile reads a tile's code, such as "p5" or "wE".
func ParseTile(s string) (Tile, bool) {
	i := slices.Index(codes[:], s)
	return Tile(i), i >= 0
}

func (t Tile) MarshalJSON() ([]byte, error) { return json.Marshal(t.String()) }

func (t *Tile) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	v, ok := ParseTile(s)
	if !ok {
		return fmt.Errorf("mahjong: no tile %q", s)
	}
	*t = v
	return nil
}

func (t Tile) honour() bool   { return t >= East }
func (t Tile) dragon() bool   { return t >= Haku }
func (t Tile) wind() bool     { return t >= East && t <= North }
func (t Tile) num() int       { return int(t)%9 + 1 } // 1–9, for suited tiles
func (t Tile) suit() int      { return int(t) / 9 }   // 0–2, or 3 for honours
func (t Tile) terminal() bool { return !t.honour() && (t.num() == 1 || t.num() == 9) }

// yaochu reports whether t is a terminal or an honour.
func (t Tile) yaochu() bool { return t.honour() || t.terminal() }

// DoraAfter is the dora that indicator t shows: the next tile in its suit,
// wind or dragon order, going round.
func DoraAfter(t Tile) Tile {
	switch {
	case t.honour() && t.wind():
		return East + (t-East+1)%4
	case t.honour():
		return Haku + (t-Haku+1)%3
	case t.num() == 9:
		return t - 8
	}
	return t + 1
}

// windName is a wind's English name.
func windName(t Tile) string {
	return [...]string{"East", "South", "West", "North"}[t-East]
}

// shuffled returns the 136 tiles in random order.
func shuffled(rng *rand.Rand) []Tile {
	out := make([]Tile, 0, 4*numKinds)
	for t := range Tile(numKinds) {
		out = append(out, t, t, t, t)
	}
	rng.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

// counts holds how many of each kind of tile.
type counts [numKinds]int8

func countsOf(tiles []Tile) counts {
	var c counts
	for _, t := range tiles {
		c[t]++
	}
	return c
}

func (c *counts) total() int {
	n := 0
	for _, k := range c {
		n += int(k)
	}
	return n
}

// sortTiles puts tiles in suit order.
func sortTiles(tiles []Tile) { slices.Sort(tiles) }
