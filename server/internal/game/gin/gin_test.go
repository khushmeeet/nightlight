package gin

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
	cards.Sort(out)
	return out
}

func newGame(t *testing.T, seed uint64) *Game {
	t.Helper()
	g, err := Engine{}.New(2, game.Options{"points": "100"}, rng(seed))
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

func whole(g *Game) bool {
	all := slices.Concat(g.Stock, g.Discard, g.Hands[0], g.Hands[1])
	cards.Sort(all)
	return slices.Equal(all, cards.Deck())
}

func TestDeal(t *testing.T) {
	g := newGame(t, 1)
	if len(g.Hands[0]) != 10 || len(g.Hands[1]) != 10 || len(g.Discard) != 1 || len(g.Stock) != 31 || !whole(g) {
		t.Fatal("deal")
	}
	if g.Dealer != 0 || g.Turn != 1 || g.Phase != PhaseUpcard {
		t.Fatalf("%+v", g)
	}
}

func TestBestArrangement(t *testing.T) {
	for _, c := range []struct {
		hand string
		want int
	}{
		{"AS 2S 3S 4S 7H 7D 7C KH QH JH", 0},
		{"AS 2S 3S 4S 7H 7D 7C KH QD JH", 30},
		// The seven of spades goes in the run, leaving the other three
		// sevens a set; putting it in the set would strand 5S 6S.
		{"5S 6S 7S 7H 7D 7C", 0},
		{"5S 6S 7S 7H 7D", 11},
		{"KS AS 2S", 13}, // the ace is low: no K-A-2 run
		{"QS KS AS", 21},
		{"2H 3H 4H 5H 6H 6S 6D", 0},
	} {
		if got := Best(cs(t, c.hand)).Points(); got != c.want {
			t.Errorf("%s: deadwood %d, want %d (%+v)", c.hand, got, c.want, Best(cs(t, c.hand)))
		}
	}
}

func TestUpcard(t *testing.T) {
	g := newGame(t, 2)
	if !slices.Equal(g.Legal(1), []string{"draw:discard", "pass"}) || g.Legal(0) != nil {
		t.Fatalf("%v", g.Legal(1))
	}
	apply(t, g, 1, "pass")
	if g.Turn != 0 || g.Phase != PhaseUpcard {
		t.Fatal("dealer's turn at the upcard")
	}
	apply(t, g, 0, "pass")
	if g.Turn != 1 || !slices.Equal(g.Legal(1), []string{"draw:stock"}) {
		t.Fatalf("%v", g.Legal(1))
	}

	g = newGame(t, 2)
	up := g.top()
	apply(t, g, 1, "draw:discard")
	legal := g.Legal(1)
	if slices.Contains(legal, "discard:"+up.String()) || len(g.Hands[1]) != 11 || g.Phase != PhaseDiscard {
		t.Fatalf("may discard the card just taken: %v", legal)
	}
	apply(t, g, 1, legal[0])
	if g.Turn != 0 || g.Phase != PhaseDraw || !slices.Equal(g.Legal(0), []string{"draw:stock", "draw:discard"}) || !whole(g) {
		t.Fatalf("%+v", g)
	}
}

// knockable sets seat to discard with a hand of eleven.
func knockable(t *testing.T, seat int, mine, theirs string) *Game {
	g := &Game{Target: 100, Turn: seat, Phase: PhaseDiscard, Dealer: 1 - seat}
	g.Hands[seat], g.Hands[1-seat] = cs(t, mine), cs(t, theirs)
	g.Discard = cs(t, "2C")
	g.Stock = cs(t, "3C 4C 5C 6C 7C 8C")
	return g
}

func TestKnocking(t *testing.T) {
	// Deadwood after discarding KD: 4C... the hand is AS 2S 3S, 7H 7D 7C,
	// 9H 9S? Keep it plain: three melds and a 5 of deadwood.
	g := knockable(t, 0, "AS 2S 3S 7H 7D 7C TH JH QH 5D KD", "4S 5S 6S 8H 8D 8C 2D 3D 9C 9D")
	legal := g.Legal(0)
	if !slices.Contains(legal, "knock:KD") || slices.Contains(legal, "knock:AS") {
		t.Fatalf("%v", legal)
	}
	apply(t, g, 0, "knock:KD")
	// The defender keeps 4-5-6S and the eights, and is left with
	// 2D 3D 9C 9D = 23.
	r := g.Last
	if r == nil || r.Kind != "knock" || r.Winner != 0 || r.Points != 23-5 {
		t.Fatalf("%+v", r)
	}
	if g.Scores[0] != 18 || g.Won[0] != 1 || g.Dealer != 0 || g.Phase != PhaseUpcard {
		t.Fatalf("%+v", g)
	}
}

func TestLayingOff(t *testing.T) {
	knocker := [][]cards.Card{cs(t, "AS 2S 3S"), cs(t, "7H 7D 7C"), cs(t, "TH JH QH")}
	// 4S then 5S extend the run in turn; 7S completes the set; 9H goes
	// below the hearts.
	a, off := layOff(cs(t, "4S 5S 7S 9H KC 2D"), knocker)
	if a.Points() != 12 || len(off) != 4 {
		t.Fatalf("%+v laid off %v", a, off)
	}
	// Keeping their own meld beats laying a card of it off.
	a, off = layOff(cs(t, "4S 4H 4D 2C"), knocker)
	if a.Points() != 2 || len(a.Melds) != 1 || len(off) != 0 {
		t.Fatalf("%+v laid off %v", a, off)
	}
}

func TestUndercutAndGin(t *testing.T) {
	g := knockable(t, 0, "AS 2S 3S 7H 7D 7C TH JH QH 9D KD", "4H 4D 4C 5S 5H 5D 6S 6H 6D 2C")
	apply(t, g, 0, "knock:KD")
	// Knocker 9, defender 2: an undercut worth 7 + 25.
	if r := g.Last; r.Kind != "undercut" || r.Winner != 1 || r.Points != 32 {
		t.Fatalf("%+v", r)
	}

	g = knockable(t, 1, "AS 2S 3S 7H 7D 7C TH JH QH KH 5D", "4S 5S 6S 8H 8D 8C 2D 3D 9C 9D")
	apply(t, g, 1, "knock:5D")
	// Gin: 25 and the defender's 23.
	if r := g.Last; r.Kind != "gin" || r.Winner != 1 || r.Points != 25+23 || len(r.LaidOff) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestDeadHand(t *testing.T) {
	g := knockable(t, 0, "AS 2S 4S 7H 8D 9C TH JH QH 5D KD", "4H 4D 4C 5S 5H 5D 6S 6H 6D 2C")
	g.Stock = cs(t, "3C 4C")
	dealer := g.Dealer
	apply(t, g, 0, "discard:KD")
	if g.Last == nil || g.Last.Kind != "dead" || g.Scores != [2]int{} || g.Dealer != dealer {
		t.Fatalf("%+v", g.Last)
	}
}

func TestGameEnd(t *testing.T) {
	g := knockable(t, 0, "AS 2S 3S 7H 7D 7C TH JH QH 5D KD", "4S 5S 6S 8H 8D 8C 2D 3D 9C 9D")
	g.Scores = [2]int{90, 40}
	g.Won = [2]int{3, 2}
	apply(t, g, 0, "knock:KD")
	if !g.Over || g.ToMove() != nil {
		t.Fatal("not over")
	}
	res := g.Result()
	if !slices.Equal(res.Winners, []int{0}) || !slices.Equal(res.Scores, []int{108 + 100 + 4*25, 40 + 2*25}) {
		t.Fatalf("%+v", res)
	}
}

func TestViewHidesTheOtherHand(t *testing.T) {
	g := newGame(t, 3)
	data, _ := json.Marshal(g.View(0))
	for _, c := range g.Hands[1] {
		if strings.Contains(string(data), `"`+c.String()+`"`) {
			t.Fatalf("seat 0 sees %v", c)
		}
	}
	for _, c := range g.Stock {
		if strings.Contains(string(data), `"`+c.String()+`"`) {
			t.Fatalf("seat 0 sees the stock's %v", c)
		}
	}
}

func TestLoad(t *testing.T) {
	g := newGame(t, 4)
	data, _ := json.Marshal(g)
	back, err := Engine{}.Load(data)
	if err != nil || !reflect.DeepEqual(back, g) {
		t.Fatal(err)
	}
	if _, err := (Engine{}).Load([]byte(`{}`)); err == nil {
		t.Error("bad game loaded")
	}
	if err := g.Apply(g.Turn, "knock:AS", rng(1)); !errors.Is(err, game.ErrIllegal) {
		t.Error(err)
	}
}

func TestBot(t *testing.T) {
	g := knockable(t, 0, "AS 2S 3S 7H 7D 7C TH JH QH 5D KD", "4S 5S 6S 8H 8D 8C 2D 3D 9C 9D")
	if m := (Engine{}).BotMove(g, 0, nil); m != "knock:KD" {
		t.Errorf("bot %s", m)
	}
	g.Phase = PhaseDraw
	g.Turn = 1
	g.Discard = cs(t, "7S")
	g.Hands[1] = cs(t, "8H 8D 8C 4S 5S 6S 2D 3D 9C 9D")
	if m := (Engine{}).BotMove(g, 1, nil); m != "draw:discard" {
		t.Errorf("didn't take the 7S for its run: %s", m)
	}
	g.Discard = cs(t, "KC")
	if m := (Engine{}).BotMove(g, 1, nil); m != "draw:stock" {
		t.Errorf("took a useless king: %s", m)
	}
}

func TestBotsPlayToTheEnd(t *testing.T) {
	for seed := range uint64(15) {
		g := newGame(t, seed)
		r := rng(seed)
		for step := 0; g.Result() == nil; step++ {
			if step > 20000 {
				t.Fatal("no end")
			}
			seat := g.ToMove()[0]
			m := Engine{}.BotMove(g, seat, r)
			if err := g.Apply(seat, m, r); err != nil {
				t.Fatalf("%s: %v", m, err)
			}
			if !whole(g) {
				t.Fatal("deck isn't whole")
			}
		}
	}
}
