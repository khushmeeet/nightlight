package eights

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

// cs reads a list of cards such as "QS 2C".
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

// table builds a game with discard pile, stock and hands; the suit to
// play is the top card's.
func table(t *testing.T, discard, stock string, hands ...string) *Game {
	t.Helper()
	g := &Game{Discard: cs(t, discard), Stock: cs(t, stock)}
	for _, h := range hands {
		g.Hands = append(g.Hands, cs(t, h))
	}
	g.Suit = g.top().Suit
	return g
}

func rng(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, 0)) }

// count is every card in the game, which must always be the whole deck.
func count(g *Game) []cards.Card {
	all := slices.Concat(g.Stock, g.Discard)
	for _, h := range g.Hands {
		all = append(all, h...)
	}
	cards.Sort(all)
	return all
}

func TestDeal(t *testing.T) {
	for seed := range uint64(300) {
		players := 2 + int(seed%5)
		gg, err := Engine{}.New(players, nil, rng(seed))
		if err != nil {
			t.Fatal(err)
		}
		g := gg.(*Game)
		want := 5
		if players == 2 {
			want = 7
		}
		for i, h := range g.Hands {
			if len(h) != want || !slices.IsSortedFunc(h, cards.Compare) {
				t.Fatalf("%d players: hand %d is %v", players, i, h)
			}
		}
		if len(g.Discard) != 1 || g.top().Rank == eight || g.Suit != g.top().Suit {
			t.Fatalf("starter %v, suit %v", g.Discard, g.Suit)
		}
		if !slices.Equal(count(g), cards.Deck()) {
			t.Fatalf("seed %d: the deck isn't whole", seed)
		}
		if g.Turn != 0 || g.Over {
			t.Fatalf("start %+v", g)
		}
	}
	for _, n := range []int{1, 7} {
		if _, err := (Engine{}).New(n, nil, rng(1)); err == nil {
			t.Fatalf("%d players", n)
		}
	}
}

func TestStarterIsNeverAnEight(t *testing.T) {
	// The seeds whose shuffled deck ends in an eight would turn one up.
	buried := 0
	for seed := range uint64(300) {
		deck := cards.Shuffled(rng(seed))
		if deck[len(deck)-1-7*2].Rank != eight {
			continue
		}
		buried++
		g, _ := Engine{}.New(2, nil, rng(seed))
		if top := g.(*Game).top(); top.Rank == eight {
			t.Fatalf("seed %d: starter %v", seed, top)
		}
		if !slices.Equal(count(g.(*Game)), cards.Deck()) {
			t.Fatalf("seed %d: the buried eight went missing", seed)
		}
	}
	if buried == 0 {
		t.Fatal("no seed turned up an eight")
	}
}

func TestPlaying(t *testing.T) {
	g := table(t, "9H", "2C 3C", "4H 9S 8D KC", "5C 6C")
	want := []string{"8D:C", "8D:D", "8D:S", "8D:H", "4H", "9S"}
	if got := slices.Sorted(slices.Values(g.Legal(0))); !slices.Equal(got, slices.Sorted(slices.Values(want))) {
		t.Fatalf("legal %v", got)
	}
	if g.Legal(1) != nil {
		t.Fatal("only the player to move")
	}
	for _, bad := range []string{"KC", "5C", "8D", "8D:X", "draw", "pass", "9S:H"} {
		if err := g.Apply(0, bad, rng(1)); !errors.Is(err, game.ErrIllegal) {
			t.Fatalf("%q: %v", bad, err)
		}
	}
	if err := g.Apply(1, "5C", rng(1)); !errors.Is(err, game.ErrIllegal) {
		t.Fatalf("out of turn: %v", err)
	}

	if err := g.Apply(0, "9S", rng(1)); err != nil {
		t.Fatal(err)
	}
	if g.top() != (cards.Card{Rank: 9, Suit: cards.Spades}) || g.Suit != cards.Spades || g.Turn != 1 {
		t.Fatalf("after 9S: top %v suit %v turn %d", g.top(), g.Suit, g.Turn)
	}
	if !slices.Equal(g.Hands[0], cs(t, "4H 8D KC")) {
		t.Fatalf("hand %v", g.Hands[0])
	}

	// An eight names the suit to follow.
	g = table(t, "9H", "", "4H 8D KC", "5C 6C")
	if err := g.Apply(0, "8D:C", rng(1)); err != nil {
		t.Fatal(err)
	}
	if g.Suit != cards.Clubs || g.top().Rank != eight {
		t.Fatalf("after 8D:C: top %v suit %v", g.top(), g.Suit)
	}
	if got := g.Legal(1); !slices.Equal(got, []string{"5C", "6C"}) {
		t.Fatalf("clubs to follow: %v", got)
	}
	g.Hands[1] = cs(t, "4D 8S")
	if got := g.Legal(1); !slices.Equal(got, []string{"8S:C", "8S:D", "8S:S", "8S:H"}) {
		t.Fatalf("the eight's own suit doesn't follow, another eight does: %v", got)
	}
}

func TestDrawing(t *testing.T) {
	g := table(t, "9H", "2C 3C", "KC", "5C 6C")
	if got := g.Legal(0); !slices.Equal(got, []string{"draw"}) {
		t.Fatalf("nothing to play: %v", got)
	}
	if err := g.Apply(0, "draw", rng(1)); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(g.Hands[0], cs(t, "3C KC")) || len(g.Stock) != 1 || g.Turn != 0 {
		t.Fatalf("after drawing: hand %v stock %v turn %d", g.Hands[0], g.Stock, g.Turn)
	}
	g.Apply(0, "draw", rng(1))
	if len(g.Stock) != 0 || !slices.Equal(g.Legal(0), []string{"pass"}) {
		t.Fatalf("the stock is empty and so is the pile: %v", g.Legal(0))
	}

	// When the stock runs out, the pile under the top card is shuffled
	// into a new one.
	g = table(t, "2C 3C 4C 9H", "", "KC", "5C 6C")
	if err := g.Apply(0, "draw", rng(1)); err != nil {
		t.Fatal(err)
	}
	if len(g.Hands[0]) != 2 || len(g.Stock) != 2 || !slices.Equal(g.Discard, cs(t, "9H")) {
		t.Fatalf("after the reshuffle: hand %v stock %v pile %v", g.Hands[0], g.Stock, g.Discard)
	}
	if !slices.Equal(count(&Game{Hands: g.Hands[:1], Stock: g.Stock}), cs(t, "2C 3C 4C KC")) {
		t.Fatalf("the reshuffled cards: %v %v", g.Hands[0], g.Stock)
	}
}

func TestPassingAndBlocked(t *testing.T) {
	g := table(t, "9H", "", "KC 2S", "5C 6C", "3D 7D")
	g.Apply(0, "pass", rng(1))
	if g.Passes != 1 || g.Turn != 1 || g.Over {
		t.Fatalf("after a pass: %+v", g)
	}
	g.Apply(1, "pass", rng(1))
	if g.Over {
		t.Fatal("not everyone has passed")
	}
	g.Apply(2, "pass", rng(1))
	res := g.Result()
	if res == nil || g.ToMove() != nil {
		t.Fatalf("blocked: %+v", g)
	}
	// KC 2S is 12 points, 5C 6C 11 and 3D 7D 10.
	if !slices.Equal(res.Scores, []int{12, 11, 10}) || !slices.Equal(res.Winners, []int{2}) {
		t.Fatalf("result %+v", res)
	}

	g = table(t, "9H", "", "KC", "5C 6C")
	g.Passes = 1
	g.Hands[0] = cs(t, "9C")
	g.Apply(0, "9C", rng(1))
	if g.Passes != 0 {
		t.Fatalf("a play resets the passes: %d", g.Passes)
	}
}

func TestGoingOut(t *testing.T) {
	g := table(t, "9H", "2C", "AH", "5C 6C 8S QH", "KD 7S")
	if g.Result() != nil {
		t.Fatal("no result yet")
	}
	v := g.View(1).(View)
	if !slices.Equal(v.Hand, cs(t, "5C 6C 8S QH")) || !slices.Equal(v.Counts, []int{1, 4, 2}) || v.Hands != nil {
		t.Fatalf("seat 1 sees only its own hand: %+v", v)
	}
	if v.Top != (cards.Card{Rank: 9, Suit: cards.Hearts}) || v.Suit != cards.Hearts || v.Stock != 1 || v.Turn != 0 {
		t.Fatalf("view %+v", v)
	}
	data, _ := json.Marshal(v)
	if strings.Contains(string(data), "AH") || strings.Contains(string(data), "KD") {
		t.Fatalf("others' cards leaked: %s", data)
	}

	g.Apply(0, "AH", rng(1))
	res := g.Result()
	// 5 + 6 + 50 + 10 and 10 + 7.
	if res == nil || !slices.Equal(res.Winners, []int{0}) || !slices.Equal(res.Scores, []int{0, 71, 17}) {
		t.Fatalf("result %+v", res)
	}
	if v := g.View(2).(View); len(v.Hands) != 3 || len(v.Hands[1]) != 4 {
		t.Fatalf("hands are shown at the end: %+v", v)
	}
	if g.Turn != 0 || g.ToMove() != nil || g.Legal(1) != nil {
		t.Fatal("nobody moves once it's over")
	}
}

func TestLoad(t *testing.T) {
	g, _ := Engine{}.New(3, nil, rng(1))
	data, _ := json.Marshal(g)
	if !strings.Contains(string(data), `"suit":"`) {
		t.Fatalf("suits are letters: %s", data)
	}
	loaded, err := Engine{}.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded, g) {
		t.Fatalf("loaded %+v", loaded)
	}
	two, _ := Engine{}.New(2, nil, rng(2))
	data, _ = json.Marshal(two)
	if _, err := (Engine{}).Load(data); err != nil {
		t.Fatalf("a two-player game: %v", err)
	}
	for _, bad := range []string{`{`, `{"hands":[[],[]]}`, `{"hands":[["2C"]],"discard":["3C"]}`, `{"hands":[["ZZ"],[]],"discard":["2C"]}`} {
		if _, err := (Engine{}).Load([]byte(bad)); err == nil {
			t.Fatalf("%s should not load", bad)
		}
	}
}

func TestBot(t *testing.T) {
	bot := func(g *Game) string { return Engine{}.BotMove(g, g.Turn, rng(1)) }

	// An eight waits while anything else plays; the longer suit comes
	// first, and a costly card before a cheap one.
	if m := bot(table(t, "9H", "", "4H 8D QC KH 2H 9C", "5C")); m != "KH" {
		t.Fatalf("hearts are its longest suit: %s", m)
	}
	if m := bot(table(t, "3H", "", "3C 5C 7C KH", "5C")); m != "3C" {
		t.Fatalf("a cheap card in a long suit before a costly one alone: %s", m)
	}
	if m := bot(table(t, "9H", "", "8D 3S 4S KS", "5C")); m != "8D:S" {
		t.Fatalf("an eight names the longest suit: %s", m)
	}
	if m := bot(table(t, "9H", "2C", "3S", "5C")); m != "draw" {
		t.Fatalf("nothing to play: %s", m)
	}
	if m := bot(table(t, "9H", "", "3S", "5C")); m != "pass" {
		t.Fatalf("nothing to draw: %s", m)
	}
}

func TestBotsPlayToTheEnd(t *testing.T) {
	for seed := range uint64(40) {
		players := 2 + int(seed%5)
		r := rng(seed)
		gg, _ := Engine{}.New(players, nil, r)
		g := gg.(*Game)
		for moves := 0; g.Result() == nil; moves++ {
			if moves > 2000 {
				t.Fatalf("seed %d: no end", seed)
			}
			m := Engine{}.BotMove(g, g.Turn, r)
			if err := g.Apply(g.Turn, m, r); err != nil {
				t.Fatalf("seed %d: bot's move %q: %v", seed, m, err)
			}
			if !slices.Equal(count(g), cards.Deck()) {
				t.Fatalf("seed %d: the deck isn't whole after %q", seed, m)
			}
		}
	}
}
