package mahjong

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// tiles reads the usual shorthand: digits then their suit, m p s for the
// suits and z for honours (1–4 the winds East to North, 5–7 white, green
// and red dragon). "123m55z" is m1 m2 m3 and two white dragons.
func tiles(s string) []Tile {
	var out []Tile
	var digits []int
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			digits = append(digits, int(r-'0'))
		default:
			base := map[rune]int{'m': 0, 'p': 9, 's': 18, 'z': 27}[r]
			for _, d := range digits {
				out = append(out, Tile(base+d-1))
			}
			digits = nil
		}
	}
	return out
}

func TestTiles(t *testing.T) {
	if got := tiles("19m5z"); !slices.Equal(got, []Tile{0, 8, Haku}) {
		t.Fatal(got)
	}
	for _, c := range []struct{ ind, dora Tile }{{8, 0}, {0, 1}, {North, East}, {Chun, Haku}, {Haku, Hatsu}} {
		if got := DoraAfter(c.ind); got != c.dora {
			t.Errorf("indicator %v shows %v, want %v", c.ind, got, c.dora)
		}
	}
	for i := range Tile(numKinds) {
		if p, ok := ParseTile(i.String()); !ok || p != i {
			t.Errorf("%v does not read back", i)
		}
	}
}

func TestShanten(t *testing.T) {
	for _, c := range []struct {
		hand string
		want int
	}{
		{"123m456p789s11555z", -1},
		{"123m456p789s1155z", 0}, // waits on 1z or 5z
		{"1199m1199p1199s1z", 0}, // seven pairs, one short
		{"19m19p19s1234567z", 0}, // thirteen orphans, thirteen-sided
		{"19m19p19s123456z9m", 0},
		{"147m258p369s1234z", 6}, // best as seven pairs
		{"123m456p789s1234z", 2},
	} {
		if got := shanten(countsOf(tiles(c.hand)), 0); got != c.want {
			t.Errorf("%s: shanten %d, want %d", c.hand, got, c.want)
		}
	}
}

func TestWaits(t *testing.T) {
	for _, c := range []struct{ hand, want string }{
		{"123m456p789s1155z", "15z"},
		{"2345m456p789s555z", "25m"},
		{"1112345678999m", "123456789m"},
		{"19m19p19s1234567z", "19m19p19s1234567z"},
		{"1122m3344p5566s7z", "7z"},
	} {
		h := tiles(c.hand)
		if got := waits(countsOf(h), 0); !slices.Equal(got, tiles(c.want)) {
			t.Errorf("%s waits on %v, want %v", c.hand, got, tiles(c.want))
		}
	}
}

func score(t *testing.T, w win) Score {
	t.Helper()
	s, ok := w.score()
	if !ok {
		t.Fatalf("no yaku")
	}
	return s
}

func names(s Score) []string {
	var out []string
	for _, y := range s.Yaku {
		out = append(out, y.Name)
	}
	return out
}

func TestScoring(t *testing.T) {
	east := Tile(East)
	for _, c := range []struct {
		name  string
		w     win
		yaku  []string
		han   int
		fu    int
		base  int
		limit string
	}{
		{
			name: "pinfu tsumo, riichi",
			w:    win{hand: countsOf(tiles("234567m234p234s55p")), tile: tiles("7m")[0], tsumo: true, riichi: true, seat: South, round: east},
			yaku: []string{"Riichi", "Menzen tsumo", "Pinfu", "Tanyao", "Sanshoku doujun"}, han: 6, fu: 20, base: 3000, limit: "Haneman",
		},
		{
			name: "closed ron on a kanchan with a dragon triplet",
			w:    win{hand: countsOf(tiles("135m456p789s555z22p")), tile: tiles("2p")[0], seat: West, round: east},
			// 20 + 10 closed ron + 8 concealed dragon triplet + 2 tanki = 40.
			yaku: nil, han: 0,
		},
		{
			name: "dragon triplet ron, tanki",
			w:    win{hand: countsOf(tiles("123m456p789s555z22p")), tile: tiles("2p")[0], seat: West, round: east},
			yaku: []string{"Haku"}, han: 1, fu: 40, base: 320,
		},
		{
			name: "seven pairs",
			w:    win{hand: countsOf(tiles("1122m3344p5566s77z")), tile: Chun, tsumo: true, seat: North, round: east},
			yaku: []string{"Chiitoitsu", "Menzen tsumo"}, han: 3, fu: 25, base: 800,
		},
		{
			name: "open half flush with east",
			w: win{
				hand: countsOf(tiles("123456m99m111z")), tile: tiles("9m")[0], seat: East, round: east,
				melds: []Meld{{Kind: "pon", Tiles: tiles("777m"), From: 1}},
			},
			// Ron on a pair wait, so the east triplet stays concealed: 20 + 8 + 2 open 7s + 2 tanki = 32 → 40.
			yaku: []string{"Seat wind East", "Round wind East", "Honitsu"}, han: 4, fu: 40, base: 2000, limit: "Mangan",
		},
		{
			name: "thirteen orphans",
			w:    win{hand: countsOf(tiles("19m19p19s12345677z")), tile: Chun, seat: South, round: east},
			yaku: []string{"Thirteen orphans"}, base: 8000, limit: "Yakuman",
		},
		{
			name: "four concealed triplets on a shanpon ron is only three",
			w:    win{hand: countsOf(tiles("111m222p333s44455z")), tile: tiles("4z")[0], seat: South, round: east},
			yaku: []string{"Toitoi", "Sanankou"}, han: 4,
		},
		{
			name: "dora count only with a yaku",
			w:    win{hand: countsOf(tiles("234567m234p234s55p")), tile: tiles("7m")[0], tsumo: true, seat: South, round: east, dora: tiles("5p")},
			yaku: []string{"Menzen tsumo", "Pinfu", "Tanyao", "Sanshoku doujun", "Dora"}, han: 7,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, ok := c.w.score()
			if c.yaku == nil {
				if ok {
					t.Fatalf("no yaku expected, got %v", names(s))
				}
				return
			}
			if !ok {
				t.Fatal("no yaku")
			}
			if !slices.Equal(names(s), c.yaku) {
				t.Errorf("yaku %v, want %v", names(s), c.yaku)
			}
			if c.han != 0 && s.Han != c.han {
				t.Errorf("han %d, want %d", s.Han, c.han)
			}
			if c.fu != 0 && s.Fu != c.fu {
				t.Errorf("fu %d, want %d", s.Fu, c.fu)
			}
			if c.base != 0 && s.Base != c.base {
				t.Errorf("base %d, want %d", s.Base, c.base)
			}
			if c.limit != "" && s.Limit != c.limit {
				t.Errorf("limit %q, want %q", s.Limit, c.limit)
			}
		})
	}
}

// TestShantenAgreesWithWaits checks shanten against the plain search on
// random hands: -1 exactly when complete, 0 exactly when some tile
// completes it, and never more than one apart after a draw.
func TestShantenAgreesWithWaits(t *testing.T) {
	rng := rand.New(rand.NewPCG(4, 4))
	for range 1000 {
		wall := shuffled(rng)
		// Bias towards one suit now and then, so ready hands turn up.
		if rng.IntN(2) == 0 {
			slices.SortStableFunc(wall, func(a, b Tile) int { return min(a.suit(), 1) - min(b.suit(), 1) })
			rng.Shuffle(20, func(i, j int) { wall[i], wall[j] = wall[j], wall[i] })
		}
		c := countsOf(wall[:13])
		s := shanten(c, 0)
		anyWait := false
		for k := range Tile(numKinds) {
			c[k]++
			if complete(c, 0) {
				anyWait = true
			}
			if d := shanten(c, 0); d < s-1 || d > s {
				t.Fatalf("%v + %v: shanten %d then %d", wall[:13], k, s, d)
			}
			c[k]--
		}
		if (s == 0) != anyWait {
			t.Fatalf("%v: shanten %d, waits %v", wall[:13], s, anyWait)
		}
		c[wall[13]]++
		if (shanten(c, 0) == -1) != complete(c, 0) {
			t.Fatalf("%v: shanten %d, complete %v", wall[:14], shanten(c, 0), complete(c, 0))
		}
	}
}
