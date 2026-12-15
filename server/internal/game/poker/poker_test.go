package poker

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

func newGame(t *testing.T, players int, seed uint64) *Game {
	t.Helper()
	g, err := Engine{}.New(players, game.Options{"chips": "1000", "blinds": "10"}, rng(seed))
	if err != nil {
		t.Fatal(err)
	}
	return g.(*Game)
}

func apply(t *testing.T, g *Game, seat int, move string) {
	t.Helper()
	if err := g.Apply(seat, move, rng(1)); err != nil {
		t.Fatalf("seat %d %s: %v; legal %v", seat, move, err, g.Legal(seat))
	}
}

func total(g *Game) int {
	n := 0
	for i := range g.Stacks {
		n += g.Stacks[i] + g.Contrib[i]
	}
	return n
}

func TestHands(t *testing.T) {
	for _, c := range []struct {
		hand string
		cat  int
		name string
	}{
		{"AS KS QS JS TS 2H 3D", StraightFlush, "Royal flush"},
		{"9H 8H 7H 6H 5H AC AD", StraightFlush, "Straight flush"},
		{"7C 7D 7H 7S KD 2C 3C", Quads, "Four of a kind"},
		{"7C 7D 7H KS KD 2C 3C", FullHouse, "Full house"},
		{"2H 9H JH QH KH 3C 4D", Flush, "Flush"},
		{"AC 2D 3H 4S 5C KD KH", Straight, "Straight"},
		{"9C 9D 9H 2S 5C KD JH", Trips, "Three of a kind"},
		{"9C 9D 5H 5S 2C KD JH", TwoPair, "Two pair"},
		{"9C 9D 5H 4S 2C KD JH", OnePair, "Pair"},
		{"9C TD 5H 4S 2C KD JH", HighCard, "High card"},
	} {
		s := Best(cs(t, c.hand))
		if s.Category() != c.cat || s.Name() != c.name {
			t.Errorf("%s: %d %s", c.hand, s.Category(), s.Name())
		}
	}
	for _, c := range []struct{ better, worse string }{
		{"2C 3D 4H 5S 6C", "AC 2D 3H 4S 5C"}, // a six-high straight beats the wheel
		{"AC AD KH 4S 2C", "AC AD QH JS TC"}, // kicker
		{"KC KD 2H 2S 3C", "QC QD JH JS AC"}, // two pair: the higher pair
		{"3C 3D 3H 2S 2C", "2C 2D 2H AS AC"}, // full house: the three
		{"2H 4H 6H 8H TH", "AC KD QH JS 9C"}, // flush beats high card
		{"AH KH QH JH 9H", "AS KS QS JS 8S"}, // flush kickers
		{"8C 8D 8H AS KD", "8C 8D 8H AS QD"}, // trips kicker
		{"5C 5D 5H 5S 2D", "4C 4D 4H 4S AD"}, // quads
	} {
		if b, w := Best(cs(t, c.better)), Best(cs(t, c.worse)); b <= w {
			t.Errorf("%s should beat %s", c.better, c.worse)
		}
	}
	if Best(cs(t, "AC KD QH JS 9C")) != Best(cs(t, "AD KH QS JC 9D")) {
		t.Error("same ranks should tie")
	}
}

func TestBlindsAndFirstToAct(t *testing.T) {
	g := newGame(t, 3, 1)
	// Hand 1: the button is seat 0, the blinds seats 1 and 2.
	if g.Dealer != 0 || g.Small != 1 || g.Big != 2 || g.Blind != 20 || g.Bets[1] != 10 || g.Bets[2] != 20 || g.Turn != 0 {
		t.Fatalf("%+v", g)
	}
	if got := g.Legal(0); !slices.Equal(got, []string{"fold", "call", "raise:40", "raise:45", "raise:70", "raise:1000"}) {
		t.Fatalf("%v", got)
	}
	if total(g) != 3000 {
		t.Fatal("chips")
	}

	h := newGame(t, 2, 1)
	// Heads up: the button is the small blind and acts first.
	if h.Small != h.Dealer || h.Turn != h.Dealer {
		t.Fatalf("%+v", h)
	}
}

func TestBettingRound(t *testing.T) {
	g := newGame(t, 3, 2)
	apply(t, g, 0, "call")
	apply(t, g, 1, "call")
	if g.Turn != 2 || !slices.Equal(g.Legal(2), []string{"check", "raise:40", "raise:50", "raise:80", "raise:1000"}) {
		t.Fatalf("big blind's option: %v", g.Legal(2))
	}
	apply(t, g, 2, "check")
	if g.Round != Flop || len(g.Board) != 3 || g.Current != 0 || g.Turn != 1 || g.pot() != 60 {
		t.Fatalf("flop: %+v", g)
	}
	apply(t, g, 1, "check")
	if got := g.Legal(2); !slices.Equal(got, []string{"check", "raise:20", "raise:30", "raise:60", "raise:980"}) {
		t.Fatalf("first to bet: %v", got)
	}
	apply(t, g, 2, "raise:30")
	if got := g.Legal(0); !slices.Equal(got, []string{"fold", "call", "raise:60", "raise:90", "raise:150", "raise:980"}) {
		t.Fatalf("facing a bet: %v", got)
	}
	apply(t, g, 0, "raise:60")
	apply(t, g, 1, "fold")
	if g.Turn != 2 {
		t.Fatal("bettor must answer the raise")
	}
	apply(t, g, 2, "call")
	if g.Round != Turn || len(g.Board) != 4 || g.Turn != 2 {
		t.Fatalf("turn: %+v", g)
	}
	apply(t, g, 2, "raise:20")
	apply(t, g, 0, "fold")
	// Seat 2 wins uncontested; hand 2 begins.
	if g.Last == nil || len(g.Last.Pots) != 1 || g.Last.Pots[0].Winners[0] != 2 || g.Last.Shown[2] != nil {
		t.Fatalf("%+v", g.Last)
	}
	if g.HandNo != 2 || g.Dealer != 1 || total(g) != 3000 {
		t.Fatalf("%+v", g)
	}
}

func TestSidePots(t *testing.T) {
	// Three players all in at the river for 100, 300 and 500; seat 0 has
	// the best hand, seat 2 the next.
	g := &Game{
		Stacks: []int{0, 0, 0, 1000}, Out: []bool{false, false, false, false},
		Contrib: []int{100, 300, 500, 50}, Folded: []bool{false, false, false, true}, Dealer: 3,
	}
	scores := []Score{900, 100, 500, 0}
	pots := g.sidePots(scores)
	want := []Pot{{Amount: 350, Winners: []int{0}}, {Amount: 400, Winners: []int{2}}, {Amount: 200, Winners: []int{2}}}
	if !reflect.DeepEqual(pots, want) {
		t.Fatalf("%+v", pots)
	}
	if !slices.Equal(g.Stacks, []int{350, 0, 600, 1000}) {
		t.Fatalf("%v", g.Stacks)
	}

	// A split pot of 103 has an odd chip: it goes to the first winner
	// after the button.
	g = &Game{Stacks: []int{0, 0, 0}, Out: make([]bool, 3), Contrib: []int{51, 51, 1}, Folded: []bool{false, false, true}, Dealer: 0}
	pots = g.sidePots([]Score{7, 7, 0})
	if g.Stacks[1] != 52 || g.Stacks[0] != 51 || len(pots) != 1 {
		t.Fatalf("%v %+v", g.Stacks, pots)
	}
}

func TestAllInRunsOut(t *testing.T) {
	g := newGame(t, 2, 5)
	first := g.Turn
	apply(t, g, first, "raise:1000")
	apply(t, g, 1-first, "call")
	// Both all in: the board is turned over and the hand settled.
	if g.Last == nil || len(g.Last.Board) != 5 {
		t.Fatalf("%+v", g.Last)
	}
	if !g.Over {
		if g.HandNo != 2 || total(g) != 2000 {
			t.Fatalf("a split, then hand 2: %+v", g)
		}
		return
	}
	res := g.Result()
	if len(res.Winners) != 1 || res.Scores[res.Winners[0]] != 2000 || g.ToMove() != nil {
		t.Fatalf("%+v", res)
	}
}

func TestBlindsRise(t *testing.T) {
	g := newGame(t, 2, 6)
	for g.HandNo < 11 && !g.Over {
		apply(t, g, g.Turn, g.Legal(g.Turn)[0]) // fold or check
	}
	if g.Blind != 40 {
		t.Fatalf("hand %d blind %d", g.HandNo, g.Blind)
	}
}

func TestViewHidesHoleCards(t *testing.T) {
	g := newGame(t, 4, 7)
	data, _ := json.Marshal(g.View(1))
	for s, h := range g.Hole {
		for _, c := range h {
			if strings.Contains(string(data), `"`+c.String()+`"`) != (s == 1) {
				t.Fatalf("seat 1 sees %v of seat %d", c, s)
			}
		}
	}
}

func TestLoad(t *testing.T) {
	g := newGame(t, 5, 8)
	data, _ := json.Marshal(g)
	back, err := Engine{}.Load(data)
	if err != nil || !reflect.DeepEqual(back, g) {
		t.Fatal(err)
	}
	if _, err := (Engine{}).Load([]byte(`{"stacks":[1]}`)); err == nil {
		t.Error("bad game loaded")
	}
	if err := g.Apply(g.Turn, "raise:7", rng(1)); !errors.Is(err, game.ErrIllegal) {
		t.Error(err)
	}
}

func TestBot(t *testing.T) {
	g := newGame(t, 2, 9)
	seat := g.Turn
	g.Hole[seat] = cs(t, "AS AH")
	g.Hole[1-seat] = cs(t, "2C 7D")
	if m := (Engine{}).BotMove(g, seat, rng(1)); !strings.HasPrefix(m, "raise:") {
		t.Errorf("aces: %s", m)
	}
	g.Hole[seat] = cs(t, "2C 7D")
	apply(t, g, seat, "call")
	apply(t, g, 1-seat, "raise:1000")
	if m := (Engine{}).BotMove(g, seat, rng(1)); m != "fold" {
		t.Errorf("7-2 calls an all in: %s", m)
	}
}

func TestBotsPlayToTheEnd(t *testing.T) {
	for _, players := range []int{2, 5, 8} {
		for seed := range uint64(3) {
			g := newGame(t, players, seed)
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
				if total(g) != players*1000 {
					t.Fatalf("chips: %d after %s", total(g), m)
				}
			}
			t.Logf("%d players: %d hands", players, g.HandNo)
		}
	}
}
