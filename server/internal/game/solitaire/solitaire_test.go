package solitaire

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

func newGame(t *testing.T, draw string, seed uint64) *Game {
	t.Helper()
	g, err := Engine{}.New(1, game.Options{"draw": draw}, rng(seed))
	if err != nil {
		t.Fatal(err)
	}
	return g.(*Game)
}

// whole lists every card in the layout, which must be the whole deck.
func whole(s *State) []cards.Card {
	all := slices.Concat(s.Stock, s.Waste)
	for _, f := range s.Foundations {
		all = append(all, f...)
	}
	for _, c := range s.Columns {
		all = append(all, c.Hidden...)
		all = append(all, c.Shown...)
	}
	cards.Sort(all)
	return all
}

func apply(t *testing.T, g *Game, move string) {
	t.Helper()
	if err := g.Apply(0, move, nil); err != nil {
		t.Fatalf("%s: %v; legal %v", move, err, g.Legal(0))
	}
}

func TestDeal(t *testing.T) {
	g := newGame(t, "3", 1)
	for i, c := range g.State.Columns {
		if len(c.Hidden) != i || len(c.Shown) != 1 {
			t.Fatalf("column %d: %d hidden, %d shown", i, len(c.Hidden), len(c.Shown))
		}
	}
	if len(g.State.Stock) != 24 || !slices.Equal(whole(&g.State), cards.Deck()) {
		t.Fatal("deck isn't whole")
	}
	if _, err := (Engine{}).New(2, game.Options{"draw": "3"}, rng(1)); err == nil {
		t.Error("two players allowed")
	}
	if _, err := (Engine{}).New(1, game.Options{"draw": "2"}, rng(1)); err == nil {
		t.Error("draw two allowed")
	}
}

// layout builds a game from columns written as "hidden | shown".
func layout(t *testing.T, draw int, stock, waste string, cols ...string) *Game {
	t.Helper()
	var s State
	s.Stock, s.Waste = cs(t, stock), cs(t, waste)
	for i, c := range cols {
		hidden, shown, _ := strings.Cut(c, "|")
		s.Columns[i] = Column{Hidden: cs(t, hidden), Shown: cs(t, shown)}
	}
	return &Game{Draw: draw, Start: s.clone(), State: s}
}

func TestDrawingAndRecycling(t *testing.T) {
	g := layout(t, 3, "2C 3C 4C 5C", "")
	apply(t, g, "draw")
	if !reflect.DeepEqual(g.State.Waste, cs(t, "5C 4C 3C")) || len(g.State.Stock) != 1 {
		t.Fatalf("after draw: waste %v stock %v", g.State.Waste, g.State.Stock)
	}
	apply(t, g, "draw")
	if !reflect.DeepEqual(g.State.Waste, cs(t, "5C 4C 3C 2C")) || len(g.State.Stock) != 0 {
		t.Fatalf("waste %v", g.State.Waste)
	}
	g.State.Score = 50
	apply(t, g, "draw") // turns the waste back over
	if !reflect.DeepEqual(g.State.Stock, cs(t, "2C 3C 4C 5C")) || len(g.State.Waste) != 0 || g.State.Passes != 1 || g.State.Score != 30 {
		t.Fatalf("recycled: %+v", g.State)
	}

	one := layout(t, 1, "2C 3C", "")
	apply(t, one, "draw")
	if !reflect.DeepEqual(one.State.Waste, cs(t, "3C")) {
		t.Fatalf("draw one: %v", one.State.Waste)
	}
}

func TestMoves(t *testing.T) {
	g := layout(t, 3, "", "AH 9S",
		"|KD",
		"5C|QS",
		"6C|TH",
		"",
	)
	legal := g.Legal(0)
	for _, want := range []string{"draw", "w-t2", "t1.0-t0", "end"} {
		if !slices.Contains(legal, want) {
			t.Errorf("%s missing from %v", want, legal)
		}
	}
	// No undo before a move; the nine isn't an ace; a king alone in its
	// column stays put; the ten has nowhere to go.
	for _, not := range []string{"undo", "w-f", "t0.0-t3", "t2-f", "t2.0-t0"} {
		if slices.Contains(legal, not) {
			t.Errorf("%s allowed: %v", not, legal)
		}
	}
	apply(t, g, "w-t2")
	if !reflect.DeepEqual(g.State.Columns[2].Shown, cs(t, "TH 9S")) || !reflect.DeepEqual(g.State.Waste, cs(t, "AH")) {
		t.Fatalf("%+v", g.State)
	}
	if g.State.Score != wasteToColumn || !g.State.Progress {
		t.Fatalf("score %d", g.State.Score)
	}
	apply(t, g, "w-f")
	if slices.Contains(g.Legal(0), "fH-t3") {
		t.Error("an ace starts an empty column")
	}
	if slices.Contains(g.Legal(0), "t1.0-t3") {
		t.Error("a queen starts an empty column")
	}
}

func TestBuildingRules(t *testing.T) {
	s := State{}
	s.Columns[0] = Column{Shown: cs(t, "9S")}
	s.Columns[1] = Column{}
	s.Columns[2] = Column{Hidden: cs(t, "2C")}
	for _, c := range []struct {
		col  int
		card string
		want bool
	}{
		{0, "8H", true}, {0, "8D", true}, {0, "8C", false}, {0, "7H", false}, {0, "TH", false},
		{1, "KS", true}, {1, "QH", false},
		{2, "KS", false}, // face-down cards are still there
	} {
		card, _ := cards.Parse(c.card)
		if got := s.takes(c.col, card); got != c.want {
			t.Errorf("column %d takes %s: %v", c.col, c.card, got)
		}
	}
	s.Foundations[cards.Spades] = cs(t, "AS 2S")
	for card, want := range map[string]bool{"3S": true, "4S": false, "3H": false, "AH": true, "2H": false} {
		c, _ := cards.Parse(card)
		if s.fits(c) != want {
			t.Errorf("foundation takes %s", card)
		}
	}
}

func TestPlayAndScore(t *testing.T) {
	g := layout(t, 3, "", "8H",
		"2D|9S 8D",
		"|AS",
		"3D|",
	)
	g.State.Columns[2] = Column{Hidden: cs(t, "3D"), Shown: cs(t, "TD")}
	apply(t, g, "t1-f") // AS home
	if len(g.State.Foundations[cards.Spades]) != 1 || g.State.Score != toFoundation {
		t.Fatalf("%+v", g.State)
	}
	apply(t, g, "t0.0-t2") // 9S 8D onto TD, turning 2D over
	if !reflect.DeepEqual(g.State.Columns[2].Shown, cs(t, "TD 9S 8D")) ||
		!reflect.DeepEqual(g.State.Columns[0].Shown, cs(t, "2D")) || len(g.State.Columns[0].Hidden) != 0 {
		t.Fatalf("%+v", g.State.Columns)
	}
	if g.State.Score != toFoundation+turnOver {
		t.Fatalf("score %d", g.State.Score)
	}
	// The ace may come back down onto the red two.
	apply(t, g, "fS-t0")
	if g.State.Score != toFoundation+turnOver+fromFoundation {
		t.Fatalf("score %d", g.State.Score)
	}
}

func TestUndo(t *testing.T) {
	g := newGame(t, "3", 7)
	start := g.State.clone()
	r := rng(3)
	for range 40 {
		legal := slices.DeleteFunc(g.Legal(0), func(m string) bool { return m == "end" || m == "undo" })
		apply(t, g, legal[r.IntN(len(legal))])
	}
	after := g.State.clone()
	apply(t, g, "draw")
	apply(t, g, "undo")
	if !reflect.DeepEqual(g.State, after) {
		t.Fatal("undo didn't restore the layout")
	}
	for len(g.Log) > 0 {
		apply(t, g, "undo")
	}
	if !reflect.DeepEqual(g.State, start) || slices.Contains(g.Legal(0), "undo") {
		t.Fatal("undoing everything isn't the deal")
	}
}

func TestGivingUpAndWinning(t *testing.T) {
	g := newGame(t, "1", 2)
	apply(t, g, "end")
	if g.ToMove() != nil || g.Legal(0) != nil {
		t.Fatal("still playing")
	}
	if res := g.Result(); res == nil || len(res.Winners) != 0 || len(res.Scores) != 1 {
		t.Fatalf("%+v", res)
	}

	// One card from home.
	var s State
	for _, suit := range cards.Suits {
		f := []cards.Card{{Rank: cards.Ace, Suit: suit}}
		for r := cards.Rank(2); r <= cards.King; r++ {
			f = append(f, cards.Card{Rank: r, Suit: suit})
		}
		s.Foundations[suit] = f
	}
	s.Foundations[cards.Hearts] = s.Foundations[cards.Hearts][:12]
	s.Columns[3].Shown = cs(t, "KH")
	w := &Game{Draw: 1, Start: s.clone(), State: s}
	apply(t, w, "t3-f")
	if res := w.Result(); res == nil || !slices.Equal(res.Winners, []int{0}) {
		t.Fatalf("%+v", res)
	}
}

func TestViewHidesFaceDownCards(t *testing.T) {
	g := newGame(t, "3", 4)
	data, _ := json.Marshal(g.View(0))
	var v View
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	if v.Stock != 24 || v.Columns[6].Hidden != 6 || len(v.Columns[6].Shown) != 1 {
		t.Fatalf("%+v", v)
	}
	for _, c := range g.State.Stock {
		if strings.Contains(string(data), `"`+c.String()+`"`) {
			t.Fatalf("stock card %s shows", c)
		}
	}
}

func TestLoad(t *testing.T) {
	g := newGame(t, "3", 5)
	apply(t, g, "draw")
	data, _ := json.Marshal(g)
	back, err := Engine{}.Load(data)
	if err != nil || !reflect.DeepEqual(back, g) {
		t.Fatalf("%v", err)
	}
	if _, err := (Engine{}).Load([]byte(`{"draw":2}`)); err == nil {
		t.Error("bad draw loaded")
	}
	if err := g.Apply(0, "t9-f", nil); !errors.Is(err, game.ErrIllegal) {
		t.Errorf("%v", err)
	}
}

func TestBotPlaysToTheEnd(t *testing.T) {
	won := 0
	for seed := range uint64(60) {
		g := newGame(t, []string{"1", "3"}[seed%2], seed)
		for step := 0; g.Result() == nil; step++ {
			if step > 5000 {
				t.Fatalf("seed %d: the bot goes on for ever", seed)
			}
			m := Engine{}.BotMove(g, 0, nil)
			apply(t, g, m)
			if !slices.Equal(whole(&g.State), cards.Deck()) {
				t.Fatalf("seed %d: deck isn't whole after %s", seed, m)
			}
		}
		if len(g.Result().Winners) == 1 {
			won++
		}
	}
	if won == 0 {
		t.Error("the bot never wins")
	}
	t.Logf("the bot won %d of 60", won)
}
