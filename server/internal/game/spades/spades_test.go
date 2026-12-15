package spades

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/game/cards"
)

func rng(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, 0)) }

func cs(t *testing.T, s string) []cards.Card {
	t.Helper()
	out := []cards.Card{}
	for _, f := range strings.Fields(s) {
		c, ok := cards.Parse(f)
		if !ok {
			t.Fatalf("bad card %q", f)
		}
		out = append(out, c)
	}
	return out
}

func newGame(t *testing.T, seed uint64) *Game {
	t.Helper()
	g, err := Engine{}.New(4, game.Options{"points": "500"}, rng(seed))
	if err != nil {
		t.Fatal(err)
	}
	return g.(*Game)
}

func apply(t *testing.T, g *Game, seat int, move string) {
	t.Helper()
	if err := g.Apply(seat, move, rng(1)); err != nil {
		t.Fatalf("%s: %v; legal %v", move, err, g.Legal(seat))
	}
}

// playing builds a hand in play with seat turn to lead.
func playing(t *testing.T, turn int, hands ...string) *Game {
	t.Helper()
	g := &Game{Target: 500, Phase: PhasePlay, Turn: turn, Bids: [4]int{3, 3, 3, 3}}
	for i, h := range hands {
		g.Hands[i] = cs(t, h)
	}
	return g
}

func TestDealAndBidding(t *testing.T) {
	g := newGame(t, 1)
	all := []cards.Card{}
	for _, h := range g.Hands {
		if len(h) != 13 {
			t.Fatal("hand size")
		}
		all = append(all, h...)
	}
	cards.Sort(all)
	if !slices.Equal(all, cards.Deck()) {
		t.Fatal("deck isn't whole")
	}
	if g.Dealer != 0 || g.Turn != 1 || g.Phase != PhaseBid || len(g.Legal(1)) != 14 || g.Legal(0) != nil {
		t.Fatalf("%+v", g)
	}
	for i, s := range []int{1, 2, 3, 0} {
		apply(t, g, s, []string{"bid:3", "bid:0", "bid:4", "bid:13"}[i])
	}
	if g.Bids != [4]int{13, 3, 0, 4} || g.Phase != PhasePlay || g.Turn != 1 {
		t.Fatalf("%+v", g)
	}
}

func TestLeadingSpades(t *testing.T) {
	g := playing(t, 0, "2S 3H", "4H", "5H", "6H")
	if got := g.Legal(0); !slices.Equal(got, []string{"3H"}) {
		t.Fatalf("led a spade before they broke: %v", got)
	}
	g.Hands[0] = cs(t, "2S 5S")
	if got := g.Legal(0); len(got) != 2 {
		t.Fatalf("only spades: %v", got)
	}
	g.Hands[0] = cs(t, "2S 3H")
	g.Broken = true
	if got := g.Legal(0); len(got) != 2 {
		t.Fatalf("broken: %v", got)
	}
}

func TestTricks(t *testing.T) {
	g := playing(t, 0, "KH 2C", "AH 3C", "2S 4C", "QH 5C")
	g.Played = 11
	apply(t, g, 0, "KH")
	if got := g.Legal(1); !slices.Equal(got, []string{"AH"}) {
		t.Fatalf("must follow: %v", got)
	}
	apply(t, g, 1, "AH")
	if got := g.Legal(2); len(got) != 2 {
		t.Fatalf("void, may trump: %v", got)
	}
	apply(t, g, 2, "2S")
	apply(t, g, 3, "QH")
	if g.Tricks[2] != 1 || g.Turn != 2 || !g.Broken {
		t.Fatalf("the spade didn't win: %+v", g)
	}
}

func TestScoring(t *testing.T) {
	for _, c := range []struct {
		bids, tricks [4]int
		points, bags [2]int
	}{
		// Made 5 of 5; the other team bid 6 and took 8: 60 + 2 bags.
		{[4]int{3, 2, 2, 4}, [4]int{3, 2, 2, 6}, [2]int{50, 62}, [2]int{0, 2}},
		// Set: bid 7, took 6.
		{[4]int{4, 3, 3, 3}, [4]int{3, 4, 3, 3}, [2]int{-70, 61}, [2]int{0, 1}},
		// Nil made, partner makes 4 of 4.
		{[4]int{0, 3, 4, 3}, [4]int{0, 4, 4, 5}, [2]int{140, 63}, [2]int{0, 3}},
		// Nil failed with 2 tricks: those are bags, not toward the 4.
		{[4]int{0, 3, 4, 3}, [4]int{2, 3, 4, 4}, [2]int{-60, 61}, [2]int{2, 1}},
	} {
		hs := scoreHand(c.bids, c.tricks)
		if hs.Points != c.points || hs.Bags != c.bags {
			t.Errorf("bids %v tricks %v: %v %v", c.bids, c.tricks, hs.Points, hs.Bags)
		}
	}
}

func TestBagsAndGameEnd(t *testing.T) {
	g := playing(t, 0, "AS", "2H", "3H", "4H")
	g.Bids = [4]int{1, 1, 1, 1}
	g.Tricks = [4]int{0, 1, 6, 5}
	g.Played = 12
	g.Bags = [2]int{9, 0}
	g.Scores = [2]int{100, 480}
	apply(t, g, 0, "AS")
	for s := 1; s < 4; s++ {
		apply(t, g, s, g.Legal(s)[0])
	}
	// Team 0: bid 2, took 7 = 20 + 5 bags; 14 bags costs 100.
	if g.Scores[0] != 100+25-100 || g.Bags[0] != 4 {
		t.Fatalf("%v %v", g.Scores, g.Bags)
	}
	// Team 1: bid 2, took 6: 24, to 504: game over.
	if !g.Over || g.Scores[1] != 504 {
		t.Fatalf("%+v", g)
	}
	if res := g.Result(); !slices.Equal(res.Winners, []int{1, 3}) || !slices.Equal(res.Scores, []int{25, 504, 25, 504}) {
		t.Fatalf("%+v", res)
	}
}

func TestFloorEndsGame(t *testing.T) {
	g := playing(t, 0, "AS", "2H", "3H", "4H")
	g.Bids = [4]int{1, 6, 1, 6}
	g.Played = 12
	g.Scores = [2]int{0, -100}
	apply(t, g, 0, "AS")
	for s := 1; s < 4; s++ {
		apply(t, g, s, g.Legal(s)[0])
	}
	if !g.Over || g.Result().Winners[0] != 0 {
		t.Fatalf("%v", g.Scores)
	}
}

func TestViewHidesHands(t *testing.T) {
	g := newGame(t, 3)
	data, _ := json.Marshal(g.View(2))
	for s, h := range g.Hands {
		for _, c := range h {
			if strings.Contains(string(data), `"`+c.String()+`"`) != (s == 2) {
				t.Fatalf("seat 2 sees %v of seat %d", c, s)
			}
		}
	}
}

func TestLoad(t *testing.T) {
	g := newGame(t, 5)
	data, _ := json.Marshal(g)
	back, err := Engine{}.Load(data)
	if err != nil || !reflect.DeepEqual(back, g) {
		t.Fatal(err)
	}
	if _, err := (Engine{}).Load([]byte(`{"target":0}`)); err == nil {
		t.Error("bad game loaded")
	}
	if err := g.Apply(g.Turn, "bid:14", rng(1)); !errors.Is(err, game.ErrIllegal) {
		t.Error(err)
	}
}

func TestBot(t *testing.T) {
	if b := estimate(cs(t, "AS KS QS JS TS AH KH AD KD AC KC 2H 3D")); b < 8 {
		t.Errorf("strong hand bids %d", b)
	}
	if b := estimate(cs(t, "2S 3S 2H 3H 4H 5H 2D 3D 4D 2C 3C 4C 5C")); b != 0 {
		t.Errorf("weak hand bids %d, not nil", b)
	}
	// Partner is winning with the ace: play low.
	g := playing(t, 0, "QH 2H", "", "", "")
	g.Trick = []Play{
		{1, cards.Card{Rank: 9, Suit: cards.Hearts}},
		{2, cards.Card{Rank: cards.Ace, Suit: cards.Hearts}},
		{3, cards.Card{Rank: 5, Suit: cards.Hearts}},
	}
	if c := g.botPlay(0); c.String() != "2H" {
		t.Errorf("wasted a card on partner's trick: %v", c)
	}
	// Bid nil: duck with the highest card under the nine.
	g.Bids[0] = 0
	g.Trick = g.Trick[:1]
	g.Hands[0] = cs(t, "QH 8H 2H")
	if c := g.botPlay(0); c.String() != "8H" {
		t.Errorf("nil bidder played %v, not the highest card under the nine", c)
	}
}

func TestBotsPlayToTheEnd(t *testing.T) {
	for seed := range uint64(20) {
		g := newGame(t, seed)
		r := rng(seed)
		for step := 0; g.Result() == nil; step++ {
			if step > 50000 {
				t.Fatal("no end")
			}
			seat := g.ToMove()[0]
			m := Engine{}.BotMove(g, seat, r)
			if err := g.Apply(seat, m, r); err != nil {
				t.Fatalf("%s: %v", m, err)
			}
		}
		t.Logf("seed %d: %v after %d hands", seed, g.Scores, len(g.History))
	}
}
