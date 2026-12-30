package dominoes

import (
	"cmp"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

func rng(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, 0)) }

func ts(t *testing.T, s string) []Tile {
	t.Helper()
	out := []Tile{}
	for _, f := range strings.Fields(s) {
		x, ok := parseTile(f)
		if !ok {
			t.Fatalf("bad tile %q", f)
		}
		out = append(out, x)
	}
	return out
}

func newGame(t *testing.T, players int, variant string, seed uint64) *Game {
	t.Helper()
	g, err := Engine{}.New(players, game.Options{"variant": variant, "points": "100"}, rng(seed))
	if err != nil {
		t.Fatal(err)
	}
	return g.(*Game)
}

// all is every tile in the game, which must be the whole set (less any
// left out of a block game).
func all(g *Game) []Tile {
	out := slices.Concat(g.Boneyard, g.Line)
	for _, h := range g.Hands {
		out = append(out, h...)
	}
	for i, t := range out {
		if t.A > t.B {
			out[i] = t.flip()
		}
	}
	slices.SortFunc(out, compareTiles)
	return out
}

func apply(t *testing.T, g *Game, seat int, move string) {
	t.Helper()
	if err := g.Apply(seat, move, rng(1)); err != nil {
		t.Fatalf("%s: %v; legal %v", move, err, g.Legal(seat))
	}
}

func TestDeal(t *testing.T) {
	for _, c := range []struct {
		players int
		variant string
		each    int
		bone    int
	}{{2, Draw, 7, 14}, {3, Draw, 5, 13}, {4, Draw, 5, 8}, {2, Block, 7, 0}, {4, Block, 7, 0}} {
		for seed := range uint64(20) {
			g := newGame(t, c.players, c.variant, seed)
			for _, h := range g.Hands {
				if len(h) != c.each {
					t.Fatalf("%+v: hand of %d", c, len(h))
				}
			}
			if len(g.Boneyard) != c.bone {
				t.Fatalf("%+v: boneyard %d", c, len(g.Boneyard))
			}
			if c.variant == Draw && !slices.Equal(all(g), set()) {
				t.Fatal("set isn't whole")
			}
			// The leader holds the lead tile, and nobody holds a higher double.
			if g.Lead == nil || !slices.Contains(g.Hands[g.Turn], *g.Lead) || !slices.Equal(g.Legal(g.Turn), []string{g.Lead.String()}) {
				t.Fatalf("lead %v by %d: %v", g.Lead, g.Turn, g.Hands)
			}
			for _, h := range g.Hands {
				for _, x := range h {
					if x.double() && (!g.Lead.double() || x.A > g.Lead.A) {
						t.Fatalf("%v leads but %v is out", g.Lead, x)
					}
				}
			}
		}
	}
}

// TestNobodyHoldsADouble deals until nobody has a double, about one game
// for two in 350: whoever has the heaviest tile leads with it.
func TestNobodyHoldsADouble(t *testing.T) {
	for _, variant := range []string{Draw, Block} {
		found := false
		for seed := uint64(0); !found && seed < 5000; seed++ {
			g := newGame(t, 2, variant, seed)
			tiles := slices.Concat(g.Hands...)
			if slices.ContainsFunc(tiles, Tile.double) {
				continue
			}
			found = true
			heaviest := slices.MaxFunc(tiles, func(a, b Tile) int {
				return cmp.Or(a.pips()-b.pips(), a.B-b.B)
			})
			if legal := g.Legal(g.Turn); !slices.Equal(legal, []string{heaviest.String()}) {
				t.Errorf("%s, seed %d: seat %d may play %v, want only %s", variant, seed, g.Turn, legal, heaviest)
			}
		}
		if !found {
			t.Fatal("no deal without a double")
		}
	}
}

func TestPlaying(t *testing.T) {
	g := &Game{Variant: Draw, Target: 100, Hands: [][]Tile{ts(t, "1-3 2-5 4-4"), ts(t, "0-1 6-6")}, Scores: []int{0, 0},
		Line: ts(t, "3-6 6-2"), Boneyard: ts(t, "0-0 5-5")}
	if got := g.Legal(0); !slices.Equal(got, []string{"1-3:L", "2-5:R"}) {
		t.Fatalf("%v", got)
	}
	apply(t, g, 0, "1-3:L")
	apply(t, g, 1, "0-1:L")
	if !reflect.DeepEqual(g.Line, ts(t, "0-1 1-3 3-6 6-2")) || g.Turn != 0 {
		t.Fatalf("line %v", g.Line)
	}
	apply(t, g, 0, "2-5:R")
	if !reflect.DeepEqual(g.Line[len(g.Line)-1], Tile{2, 5}) {
		t.Fatalf("line %v", g.Line)
	}
	// Seat 1 can't match 0 or 5, so draws: 5-5 first.
	if !slices.Equal(g.Legal(1), []string{"draw"}) {
		t.Fatalf("%v", g.Legal(1))
	}
	apply(t, g, 1, "draw")
	if !slices.Equal(g.Legal(1), []string{"5-5:R"}) || g.Turn != 1 {
		t.Fatalf("after drawing: %v", g.Legal(1))
	}
}

func TestBlockedHand(t *testing.T) {
	g := &Game{Variant: Block, Target: 100, Hands: [][]Tile{ts(t, "4-4"), ts(t, "5-6 2-3"), ts(t, "1-1")}, Scores: []int{0, 0, 0},
		Line: ts(t, "0-0"), Leader: 0}
	for seat := range 2 {
		if !slices.Equal(g.Legal(seat), []string{"pass"}) {
			t.Fatalf("%v", g.Legal(seat))
		}
		apply(t, g, seat, "pass")
	}
	apply(t, g, 2, "pass")
	// Seat 2 has the fewest pips, 2, and scores 8 + 16.
	if g.Last == nil || !g.Last.Blocked || g.Last.Winner != 2 || g.Last.Points != 24 || g.Scores[2] != 24 {
		t.Fatalf("%+v %v", g.Last, g.Scores)
	}
	if g.Turn != 2 || g.Round != 1 || len(g.Line) != 0 || g.Lead != nil {
		t.Fatalf("next hand: %+v", g)
	}
}

func TestBlockedTie(t *testing.T) {
	g := &Game{Variant: Block, Target: 100, Hands: [][]Tile{ts(t, "2-2"), ts(t, "1-3")}, Scores: []int{0, 0},
		Line: ts(t, "6-6"), Leader: 1}
	apply(t, g, 0, "pass")
	apply(t, g, 1, "pass")
	if g.Last.Winner != -1 || g.Scores[0]+g.Scores[1] != 0 || g.Leader != 0 {
		t.Fatalf("%+v", g.Last)
	}
}

func TestGoingOutAndWinning(t *testing.T) {
	g := &Game{Variant: Draw, Target: 50, Hands: [][]Tile{ts(t, "6-6"), ts(t, "5-6 4-6"), ts(t, "3-3")}, Scores: []int{40, 0, 10},
		Line: ts(t, "1-6"), Leader: 0}
	apply(t, g, 0, "6-6:R")
	if !g.Over || g.Scores[0] != 40+21+6 {
		t.Fatalf("%v", g.Scores)
	}
	if res := g.Result(); !slices.Equal(res.Winners, []int{0}) || !slices.Equal(res.Scores, g.Scores) {
		t.Fatalf("%+v", res)
	}
	if g.ToMove() != nil || g.Legal(1) != nil {
		t.Fatal("play goes on")
	}
}

func TestViewHidesHands(t *testing.T) {
	g := newGame(t, 3, Draw, 4)
	data, _ := json.Marshal(g.View(1))
	for s, h := range g.Hands {
		for _, x := range h {
			if strings.Contains(string(data), `"`+x.String()+`"`) != (s == 1) {
				t.Fatalf("seat 1 sees %v of seat %d? %s", x, s, data)
			}
		}
	}
}

func TestLoad(t *testing.T) {
	g := newGame(t, 4, Block, 9)
	data, _ := json.Marshal(g)
	back, err := Engine{}.Load(data)
	if err != nil || !reflect.DeepEqual(back, g) {
		t.Fatal(err)
	}
	if _, err := (Engine{}).Load([]byte(`{"hands":[[]]}`)); err == nil {
		t.Error("bad game loaded")
	}
	if err := g.Apply(g.Turn, "7-7", rng(1)); !errors.Is(err, game.ErrIllegal) {
		t.Error(err)
	}
}

func TestBot(t *testing.T) {
	g := &Game{Variant: Draw, Target: 100, Hands: [][]Tile{ts(t, "1-2 5-5 2-6 0-5"), ts(t, "0-0")}, Scores: []int{0, 0},
		Line: ts(t, "5-2")}
	if m := (Engine{}).BotMove(g, 0, nil); m != "5-5:L" {
		t.Errorf("didn't play the double: %s", m)
	}
}

func TestBotsPlayToTheEnd(t *testing.T) {
	for players := 2; players <= 4; players++ {
		for _, v := range []string{Draw, Block} {
			for seed := range uint64(5) {
				g := newGame(t, players, v, seed)
				r := rng(seed)
				for step := 0; g.Result() == nil; step++ {
					if step > 20000 {
						t.Fatal("no end")
					}
					seat := g.ToMove()[0]
					if err := g.Apply(seat, Engine{}.BotMove(g, seat, r), r); err != nil {
						t.Fatal(err)
					}
					if v == Draw && !slices.Equal(all(g), set()) {
						t.Fatal("set isn't whole")
					}
				}
			}
		}
	}
}
