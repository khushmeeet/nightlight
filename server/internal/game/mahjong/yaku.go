package mahjong

import "slices"

// Scoring a winning hand: its yaku (scoring patterns) give han, its sets
// and wait give fu (minipoints), and the two give the hand's base points.

// Meld is a set shown on the table: called from a discard, or a kan.
type Meld struct {
	// Kind is chi (a called run), pon (a called triplet), kan (a called
	// quad), ankan (a concealed quad) or kakan (a quad added to a pon).
	Kind string `json:"kind"`
	// Tiles are the set's tiles, the called one first; a kakan adds its
	// fourth tile last.
	Tiles []Tile `json:"tiles"`
	// From is the seat the tile was called from, or -1 for a concealed
	// kan.
	From int `json:"from"`
}

func (m Meld) open() bool { return m.Kind != "ankan" }
func (m Meld) kan() bool  { return m.Kind == "kan" || m.Kind == "ankan" || m.Kind == "kakan" }
func (m Meld) run() bool  { return m.Kind == "chi" }
func (m Meld) low() Tile  { return slices.Min(m.Tiles) }

// Yaku is one scoring pattern a winning hand has, and its han.
type Yaku struct {
	Name string `json:"name"`
	Han  int    `json:"han"`
}

// Score is what a winning hand is worth.
type Score struct {
	Yaku []Yaku `json:"yaku"`
	Han  int    `json:"han"`
	Fu   int    `json:"fu"`
	// Yakuman counts limit hands; each is worth 8,000 base points.
	Yakuman int `json:"yakuman,omitempty"`
	// Base is the hand's base points, before they are multiplied out.
	Base int `json:"base"`
	// Limit names a limit hand, such as "Mangan".
	Limit string `json:"limit,omitempty"`
}

// win describes a winning hand and how it was won.
type win struct {
	hand    counts // the concealed tiles, the winning tile included
	melds   []Meld
	tile    Tile
	tsumo   bool
	riichi  bool
	ippatsu bool
	last    bool // won on the last tile of the wall, or its discard
	rinshan bool // won on the tile drawn after a kan
	chankan bool // won on a tile added to a pon to make a kan
	seat    Tile // the winner's seat wind
	round   Tile // the round wind
	dora    []Tile
	ura     []Tile // counted only with riichi
}

func (w *win) closed() bool {
	for _, m := range w.melds {
		if m.open() {
			return false
		}
	}
	return true
}

// all counts every tile in the hand, called ones included.
func (w *win) all() counts {
	c := w.hand
	for _, m := range w.melds {
		for _, t := range m.Tiles {
			c[t]++
		}
	}
	return c
}

// group is a set of a winning hand, concealed or called.
type group struct {
	run  bool
	kan  bool
	tile Tile
	// open is set for called sets, and for a triplet completed by a
	// discard: neither counts as concealed.
	open bool
}

func (g group) yaochu() bool {
	if g.run {
		return g.tile.num() == 1 || g.tile.num() == 7
	}
	return g.tile.yaochu()
}

// score finds the best way to read a winning hand. It reports false if
// the hand has no yaku: dora alone don't make a hand.
func (w *win) score() (Score, bool) {
	var best Score
	found := false
	consider := func(s Score) {
		if len(s.Yaku) == 0 {
			return
		}
		if !found || s.Base > best.Base || (s.Base == best.Base && (s.Han > best.Han || s.Han == best.Han && s.Fu > best.Fu)) {
			best, found = s, true
		}
	}
	if len(w.melds) == 0 && orphans(&w.hand) {
		consider(limit([]Yaku{{"Thirteen orphans", 13}}, 1))
	}
	if len(w.melds) == 0 && sevenPairs(&w.hand) {
		consider(w.sevenPairs())
	}
	for _, sp := range splits(w.hand) {
		base := make([]group, 0, 4)
		for _, m := range w.melds {
			base = append(base, group{run: m.run(), kan: m.kan(), tile: m.low(), open: m.open()})
		}
		concealed := func(ron int) []group {
			gs := slices.Clone(base)
			for i, s := range sp.sets {
				gs = append(gs, group{run: s.run, tile: s.tile, open: i == ron})
			}
			return gs
		}
		if sp.pair == w.tile {
			consider(w.regular(concealed(-1), sp.pair, "tanki"))
		}
		for i, s := range sp.sets {
			switch {
			case !s.run && s.tile == w.tile:
				ron := -1
				if !w.tsumo {
					ron = i
				}
				consider(w.regular(concealed(ron), sp.pair, "shanpon"))
			case s.run && w.tile >= s.tile && w.tile <= s.tile+2:
				wait := "ryanmen"
				switch pos := w.tile - s.tile; {
				case pos == 1:
					wait = "kanchan"
				case pos == 0 && s.tile.num() == 7, pos == 2 && s.tile.num() == 1:
					wait = "penchan"
				}
				consider(w.regular(concealed(-1), sp.pair, wait))
			}
		}
	}
	return best, found
}

// han is closed han for a closed hand, open han otherwise.
func (w *win) han(closed, open int) int {
	if w.closed() {
		return closed
	}
	return open
}

func (w *win) common(add func(string, int)) {
	if w.riichi {
		add("Riichi", 1)
		if w.ippatsu {
			add("Ippatsu", 1)
		}
	}
	if w.tsumo && w.closed() {
		add("Menzen tsumo", 1)
	}
	if w.last {
		if w.tsumo {
			add("Haitei", 1)
		} else {
			add("Houtei", 1)
		}
	}
	if w.rinshan {
		add("Rinshan kaihou", 1)
	}
	if w.chankan {
		add("Chankan", 1)
	}
}

// suits reports which suits the hand uses and whether it has honours.
func suits(c *counts) (used [3]bool, honours bool) {
	for t := range Tile(numKinds) {
		if c[t] == 0 {
			continue
		}
		if t.honour() {
			honours = true
		} else {
			used[t.suit()] = true
		}
	}
	return
}

func (w *win) flush(c *counts, add func(string, int)) {
	used, honours := suits(c)
	n := 0
	for _, u := range used {
		if u {
			n++
		}
	}
	switch {
	case n == 1 && honours:
		add("Honitsu", w.han(3, 2))
	case n == 1:
		add("Chinitsu", w.han(6, 5))
	}
}

// every reports whether every tile in c passes f.
func every(c *counts, f func(Tile) bool) bool {
	for t := range Tile(numKinds) {
		if c[t] > 0 && !f(t) {
			return false
		}
	}
	return true
}

func (w *win) sevenPairs() Score {
	c := w.all()
	if every(&c, Tile.honour) {
		return limit([]Yaku{{"Tsuuiisou", 13}}, 1)
	}
	var yaku []Yaku
	add := func(name string, han int) { yaku = append(yaku, Yaku{name, han}) }
	add("Chiitoitsu", 2)
	w.common(add)
	if every(&c, func(t Tile) bool { return !t.yaochu() }) {
		add("Tanyao", 1)
	}
	if every(&c, Tile.yaochu) {
		add("Honroutou", 2)
	}
	w.flush(&c, add)
	return w.finish(yaku, 25)
}

func (w *win) regular(gs []group, pair Tile, wait string) Score {
	c := w.all()
	closed := w.closed()
	isYakuhai := func(t Tile) bool { return t.dragon() || t == w.seat || t == w.round }

	runs, triplets, concealedTriplets, kans := 0, 0, 0, 0
	dragonSets, windSets := 0, 0
	for _, g := range gs {
		if g.run {
			runs++
			continue
		}
		triplets++
		if !g.open {
			concealedTriplets++
		}
		if g.kan {
			kans++
		}
		if g.tile.dragon() {
			dragonSets++
		}
		if g.tile.wind() {
			windSets++
		}
	}

	// Limit hands.
	var yakuman []Yaku
	addYakuman := func(name string) { yakuman = append(yakuman, Yaku{name, 13}) }
	if dragonSets == 3 {
		addYakuman("Daisangen")
	}
	switch {
	case windSets == 4:
		addYakuman("Daisuushii")
	case windSets == 3 && pair.wind():
		addYakuman("Shousuushii")
	}
	if concealedTriplets == 4 {
		addYakuman("Suuankou")
	}
	if kans == 4 {
		addYakuman("Suukantsu")
	}
	if every(&c, Tile.honour) {
		addYakuman("Tsuuiisou")
	}
	if every(&c, Tile.terminal) {
		addYakuman("Chinroutou")
	}
	green := []Tile{19, 20, 21, 23, 25, Hatsu} // s2 s3 s4 s6 s8 and the green dragon
	if every(&c, func(t Tile) bool { return slices.Contains(green, t) }) {
		addYakuman("Ryuuiisou")
	}
	if len(w.melds) == 0 && nineGates(&w.hand) {
		addYakuman("Chuuren poutou")
	}
	if len(yakuman) > 0 {
		return limit(yakuman, len(yakuman))
	}

	var yaku []Yaku
	add := func(name string, han int) { yaku = append(yaku, Yaku{name, han}) }
	w.common(add)
	pinfu := closed && runs == 4 && !isYakuhai(pair) && wait == "ryanmen"
	if pinfu {
		add("Pinfu", 1)
	}
	if every(&c, func(t Tile) bool { return !t.yaochu() }) {
		add("Tanyao", 1)
	}
	if closed {
		same := map[Tile]int{}
		for _, g := range gs {
			if g.run {
				same[g.tile]++
			}
		}
		pairs := 0
		for _, n := range same {
			pairs += n / 2
		}
		switch pairs {
		case 2:
			add("Ryanpeikou", 3)
		case 1:
			add("Iipeikou", 1)
		}
	}
	for _, g := range gs {
		if g.run {
			continue
		}
		switch {
		case g.tile == Haku:
			add("Haku", 1)
		case g.tile == Hatsu:
			add("Hatsu", 1)
		case g.tile == Chun:
			add("Chun", 1)
		}
		if g.tile == w.seat {
			add("Seat wind "+windName(g.tile), 1)
		}
		if g.tile == w.round {
			add("Round wind "+windName(g.tile), 1)
		}
	}
	has := func(run bool, t Tile) bool {
		return slices.ContainsFunc(gs, func(g group) bool { return g.run == run && g.tile == t })
	}
	for n := range Tile(9) {
		if has(true, n) && has(true, n+9) && has(true, n+18) {
			add("Sanshoku doujun", w.han(2, 1))
		}
		if has(false, n) && has(false, n+9) && has(false, n+18) {
			add("Sanshoku doukou", 2)
		}
	}
	for s := range Tile(3) {
		if has(true, 9*s) && has(true, 9*s+3) && has(true, 9*s+6) {
			add("Ittsu", w.han(2, 1))
		}
	}
	if triplets == 4 {
		add("Toitoi", 2)
	}
	if concealedTriplets == 3 {
		add("Sanankou", 2)
	}
	if kans == 3 {
		add("Sankantsu", 2)
	}
	if every(&c, Tile.yaochu) {
		add("Honroutou", 2)
	} else if runs > 0 && pair.yaochu() && !slices.ContainsFunc(gs, func(g group) bool { return !g.yaochu() }) {
		if every(&c, func(t Tile) bool { return !t.honour() }) {
			add("Junchan", w.han(3, 2))
		} else {
			add("Chanta", w.han(2, 1))
		}
	}
	if dragonSets == 2 && pair.dragon() {
		add("Shousangen", 2)
	}
	w.flush(&c, add)

	// Fu.
	fu := 20
	switch {
	case pinfu && w.tsumo:
		fu = 20
	case pinfu:
		fu = 30
	default:
		if closed && !w.tsumo {
			fu += 10
		}
		if w.tsumo {
			fu += 2
		}
		for _, g := range gs {
			if g.run {
				continue
			}
			f := 2
			if g.tile.yaochu() {
				f *= 2
			}
			if !g.open {
				f *= 2
			}
			if g.kan {
				f *= 4
			}
			fu += f
		}
		if pair.dragon() {
			fu += 2
		}
		if pair == w.seat {
			fu += 2
		}
		if pair == w.round {
			fu += 2
		}
		if wait == "tanki" || wait == "kanchan" || wait == "penchan" {
			fu += 2
		}
		fu = (fu + 9) / 10 * 10
		if !closed && fu == 20 {
			fu = 30
		}
	}
	return w.finish(yaku, fu)
}

// nineGates reports whether c is 1112345678999 in one suit plus one more
// of the same suit.
func nineGates(c *counts) bool {
	for s := range Tile(3) {
		in := 0
		for t := 9 * s; t < 9*s+9; t++ {
			in += int(c[t])
		}
		if in != 14 {
			continue
		}
		need := [9]int8{3, 1, 1, 1, 1, 1, 1, 1, 3}
		ok := true
		for i := range Tile(9) {
			if c[9*s+i] < need[i] {
				ok = false
			}
		}
		return ok
	}
	return false
}

// finish adds the dora to a hand that has yaku, and works out its base
// points.
func (w *win) finish(yaku []Yaku, fu int) Score {
	if len(yaku) == 0 {
		return Score{}
	}
	c := w.all()
	count := func(dora []Tile) int {
		n := 0
		for _, d := range dora {
			n += int(c[d])
		}
		return n
	}
	if n := count(w.dora); n > 0 {
		yaku = append(yaku, Yaku{"Dora", n})
	}
	if w.riichi {
		if n := count(w.ura); n > 0 {
			yaku = append(yaku, Yaku{"Ura dora", n})
		}
	}
	han := 0
	for _, y := range yaku {
		han += y.Han
	}
	s := Score{Yaku: yaku, Han: han, Fu: fu}
	switch {
	case han >= 13:
		s.Base, s.Limit = 8000, "Kazoe yakuman"
	case han >= 11:
		s.Base, s.Limit = 6000, "Sanbaiman"
	case han >= 8:
		s.Base, s.Limit = 4000, "Baiman"
	case han >= 6:
		s.Base, s.Limit = 3000, "Haneman"
	default:
		s.Base = fu << (han + 2)
		if han >= 5 || s.Base > 2000 {
			s.Base, s.Limit = 2000, "Mangan"
		}
	}
	return s
}

// limit is a score of n yakuman.
func limit(yaku []Yaku, n int) Score {
	s := Score{Yaku: yaku, Yakuman: n, Base: 8000 * n, Limit: "Yakuman"}
	if n > 1 {
		s.Limit = "Double yakuman"
	}
	for _, y := range yaku {
		s.Han += y.Han
	}
	return s
}

// roundUp rounds points up to the next hundred.
func roundUp(n int) int { return (n + 99) / 100 * 100 }
