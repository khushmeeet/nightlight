package yacht

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

func newGame(t *testing.T, players int) *Game {
	t.Helper()
	g, err := Engine{}.New(players, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return g.(*Game)
}

func rng(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, 0)) }

func scoreMoves(g *Game) []string {
	var out []string
	for _, m := range g.Legal(g.Turn) {
		if strings.HasPrefix(m, "score:") {
			out = append(out, strings.TrimPrefix(m, "score:"))
		}
	}
	return out
}

func TestRolling(t *testing.T) {
	g := newGame(t, 2)
	if got := g.Legal(0); !slices.Equal(got, []string{"roll"}) {
		t.Fatalf("a turn starts with a roll: %v", got)
	}
	if g.Legal(1) != nil || !slices.Equal(g.ToMove(), []int{0}) {
		t.Fatal("seat 0 goes first")
	}
	if v := g.View(0).(View); v.Scores != nil {
		t.Fatalf("no box scores before the first roll: %v", v.Scores)
	}
	for _, bad := range []string{"score:chance", "roll:012", "roll:", "", "pass"} {
		if err := g.Apply(0, bad, rng(1)); !errors.Is(err, game.ErrIllegal) {
			t.Fatalf("%q before rolling: %v", bad, err)
		}
	}
	if err := g.Apply(1, "roll", rng(1)); !errors.Is(err, game.ErrIllegal) {
		t.Fatalf("out of turn: %v", err)
	}

	if err := g.Apply(0, "roll", rng(1)); err != nil {
		t.Fatal(err)
	}
	for _, d := range g.Dice {
		if d < 1 || d > 6 {
			t.Fatalf("dice %v", g.Dice)
		}
	}
	legal := g.Legal(0)
	if len(legal) != 1+30+13 || legal[0] != "roll" || legal[1] != "roll:0" || legal[30] != "roll:1234" {
		t.Fatalf("after one roll: %d moves %v", len(legal), legal)
	}
	for _, bad := range []string{"roll:01234", "roll:5", "roll:00", "roll:10", "score:bogus"} {
		if err := g.Apply(0, bad, rng(1)); !errors.Is(err, game.ErrIllegal) {
			t.Fatalf("%q: %v", bad, err)
		}
	}

	// Kept dice stay put; the others are rolled again.
	g.Dice = [5]int{6, 1, 6, 1, 6}
	changed := false
	for seed := range uint64(20) {
		h := *g
		if err := h.Apply(0, "roll:024", rng(seed)); err != nil {
			t.Fatal(err)
		}
		if h.Dice[0] != 6 || h.Dice[2] != 6 || h.Dice[4] != 6 || h.Rolls != 2 {
			t.Fatalf("kept dice moved: %v", h.Dice)
		}
		changed = changed || h.Dice[1] != 1 || h.Dice[3] != 1
	}
	if !changed {
		t.Fatal("the other dice were never rolled")
	}

	g.Apply(0, "roll", rng(2))
	g.Apply(0, "roll", rng(3))
	if g.Rolls != 3 || len(g.Legal(0)) != 13 || slices.Contains(g.Legal(0), "roll") {
		t.Fatalf("three rolls at most: %v", g.Legal(0))
	}
}

func TestBoxScores(t *testing.T) {
	tests := []struct {
		dice  [5]int
		box   Box
		score int
	}{
		{[5]int{1, 1, 2, 3, 1}, Ones, 3},
		{[5]int{2, 2, 2, 2, 5}, Twos, 8},
		{[5]int{3, 1, 1, 1, 1}, Threes, 3},
		{[5]int{4, 4, 1, 1, 1}, Fours, 8},
		{[5]int{5, 5, 5, 5, 5}, Fives, 25},
		{[5]int{1, 2, 3, 4, 5}, Sixes, 0},
		{[5]int{3, 3, 3, 4, 5}, ThreeKind, 18},
		{[5]int{3, 3, 2, 4, 5}, ThreeKind, 0},
		{[5]int{6, 6, 6, 6, 2}, ThreeKind, 26},
		{[5]int{6, 6, 6, 6, 2}, FourKind, 26},
		{[5]int{6, 6, 6, 2, 2}, FourKind, 0},
		{[5]int{2, 2, 2, 2, 2}, FourKind, 10},
		{[5]int{6, 6, 6, 2, 2}, FullHouse, 25},
		{[5]int{6, 6, 2, 2, 1}, FullHouse, 0},
		{[5]int{6, 6, 6, 6, 6}, FullHouse, 0},
		{[5]int{1, 2, 3, 4, 6}, SmallStraight, 30},
		{[5]int{6, 3, 4, 5, 3}, SmallStraight, 30},
		{[5]int{2, 3, 4, 5, 6}, SmallStraight, 30},
		{[5]int{1, 2, 3, 5, 6}, SmallStraight, 0},
		{[5]int{5, 4, 3, 2, 1}, LargeStraight, 40},
		{[5]int{2, 3, 4, 5, 6}, LargeStraight, 40},
		{[5]int{1, 2, 3, 4, 6}, LargeStraight, 0},
		{[5]int{4, 4, 4, 4, 4}, Yacht, 50},
		{[5]int{4, 4, 4, 4, 3}, Yacht, 0},
		{[5]int{1, 2, 3, 4, 6}, Chance, 16},
	}
	for _, tt := range tests {
		if got := boxScore(tt.box, tt.dice, false); got != tt.score {
			t.Errorf("%v in %v: %d, want %d", tt.dice, tt.box, got, tt.score)
		}
	}
	// A joker counts as a full house and both straights.
	for box, want := range map[Box]int{FullHouse: 25, SmallStraight: 30, LargeStraight: 40, ThreeKind: 15, Chance: 15, Yacht: 50} {
		if got := boxScore(box, [5]int{3, 3, 3, 3, 3}, true); got != want {
			t.Errorf("joker in %v: %d, want %d", box, got, want)
		}
	}
}

func TestScoringAndTotals(t *testing.T) {
	g := newGame(t, 2)
	g.Dice, g.Rolls = [5]int{6, 6, 6, 2, 2}, 1
	v := g.View(1).(View)
	if v.Scores["full-house"] != 25 || v.Scores["sixes"] != 18 || v.Scores["yacht"] != 0 || len(v.Scores) != 13 {
		t.Fatalf("what each box would score: %v", v.Scores)
	}
	if err := g.Apply(0, "score:full-house", rng(1)); err != nil {
		t.Fatal(err)
	}
	if g.Cards[0].Boxes[FullHouse] != 25 || g.Turn != 1 || g.Rolls != 0 || g.Dice != [5]int{} {
		t.Fatalf("after scoring: %+v", g)
	}
	g.Dice, g.Rolls = [5]int{6, 6, 6, 2, 2}, 2
	if !slices.Contains(scoreMoves(g), "full-house") {
		t.Fatal("seat 1's card is its own")
	}
	g.Turn = 0
	g.Dice, g.Rolls = [5]int{6, 6, 6, 2, 2}, 2
	if slices.Contains(scoreMoves(g), "full-house") {
		t.Fatal("a used box can't be scored again")
	}

	// The upper bonus comes at 63.
	c := newCard()
	c.Boxes[Ones], c.Boxes[Twos], c.Boxes[Threes] = 3, 6, 9
	c.Boxes[Fours], c.Boxes[Fives], c.Boxes[Sixes] = 12, 15, 17
	c.Boxes[Chance] = 20
	if c.upperTotal() != 62 || c.bonus() != 0 || c.total() != 82 {
		t.Fatalf("62: upper %d bonus %d total %d", c.upperTotal(), c.bonus(), c.total())
	}
	c.Boxes[Ones] = 4
	if c.bonus() != 35 || c.total() != 118 {
		t.Fatalf("63: bonus %d total %d", c.bonus(), c.total())
	}
	c.Boxes[Yacht], c.Yachts = 0, 2
	if c.total() != 318 {
		t.Fatalf("a scratched yacht box counts nothing: %d", c.total())
	}
	cv := (&Game{Cards: []Card{c}}).View(0).(View).Cards[0]
	if cv.Upper != 63 || cv.Bonus != 35 || cv.YachtBonus != 200 || cv.Total != 318 || cv.Boxes["yacht"] != 0 || len(cv.Boxes) != 8 {
		t.Fatalf("card view %+v", cv)
	}
}

func TestJokers(t *testing.T) {
	g := newGame(t, 1)
	card := &g.Cards[0]
	g.Dice, g.Rolls = [5]int{4, 4, 4, 4, 4}, 1

	// The first yacht is an ordinary roll.
	if got := scoreMoves(g); len(got) != 13 {
		t.Fatalf("first yacht: %v", got)
	}
	g.Apply(0, "score:yacht", rng(1))
	if card.Boxes[Yacht] != 50 || card.Yachts != 0 {
		t.Fatalf("first yacht scored %+v", card)
	}

	// Another one earns the bonus and must go in its number's box.
	g.Dice, g.Rolls = [5]int{4, 4, 4, 4, 4}, 1
	if got := scoreMoves(g); !slices.Equal(got, []string{"fours"}) {
		t.Fatalf("with fours open: %v", got)
	}
	g.Apply(0, "score:fours", rng(1))
	if card.Boxes[Fours] != 20 || card.Yachts != 1 {
		t.Fatalf("bonus yacht %+v", card)
	}

	// With its number used, it goes in a lower box as a joker.
	g.Dice, g.Rolls = [5]int{4, 4, 4, 4, 4}, 1
	want := []string{"three-kind", "four-kind", "full-house", "small-straight", "large-straight", "chance"}
	if got := scoreMoves(g); !slices.Equal(got, want) {
		t.Fatalf("joker boxes: %v", got)
	}
	if s := g.View(0).(View).Scores; s["large-straight"] != 40 || s["full-house"] != 25 || s["chance"] != 20 {
		t.Fatalf("joker scores %v", s)
	}
	g.Apply(0, "score:large-straight", rng(1))
	if card.Boxes[LargeStraight] != 40 || card.Yachts != 2 {
		t.Fatalf("joker straight %+v", card)
	}

	// With every lower box used, an upper box takes it for nothing.
	for _, b := range []Box{ThreeKind, FourKind, FullHouse, SmallStraight, Chance} {
		card.Boxes[b] = 0
	}
	g.Dice, g.Rolls = [5]int{4, 4, 4, 4, 4}, 1
	if got := scoreMoves(g); !slices.Equal(got, []string{"ones", "twos", "threes", "fives", "sixes"}) {
		t.Fatalf("only upper boxes left: %v", got)
	}

	// Once the Yacht box is used, only a yacht is a joker.
	g = newGame(t, 1)
	g.Cards[0].Boxes[Yacht] = 50
	g.Dice, g.Rolls = [5]int{1, 2, 3, 4, 6}, 1
	if s := g.View(0).(View).Scores; s["full-house"] != 0 || s["large-straight"] != 0 || len(s) != 12 {
		t.Fatalf("no joker: %v", s)
	}
	g.Apply(0, "score:chance", rng(1))
	if g.Cards[0].Yachts != 0 || g.Cards[0].Boxes[Chance] != 16 {
		t.Fatalf("no bonus without a yacht: %+v", g.Cards[0])
	}

	// A scratched Yacht box still makes jokers, but earns no bonus.
	g = newGame(t, 1)
	g.Cards[0].Boxes[Yacht] = 0
	g.Cards[0].Boxes[Twos] = 4
	g.Dice, g.Rolls = [5]int{2, 2, 2, 2, 2}, 3
	if got := scoreMoves(g); len(got) != 6 || got[0] != "three-kind" {
		t.Fatalf("scratched yacht: %v", got)
	}
	g.Apply(0, "score:full-house", rng(1))
	if g.Cards[0].Boxes[FullHouse] != 25 || g.Cards[0].Yachts != 0 {
		t.Fatalf("no bonus after a scratched yacht: %+v", g.Cards[0])
	}
}

func TestGameEnds(t *testing.T) {
	g := newGame(t, 3)
	for round := range 13 {
		for seat := range 3 {
			if g.Over || g.Turn != seat {
				t.Fatalf("round %d: turn %d, over %v", round, g.Turn, g.Over)
			}
			g.Dice, g.Rolls = [5]int{seat + 1, seat + 1, seat + 1, seat + 1, 6}, 1
			if err := g.Apply(seat, "score:"+scoreMoves(g)[0], rng(1)); err != nil {
				t.Fatal(err)
			}
		}
	}
	res := g.Result()
	if res == nil || g.ToMove() != nil || g.Legal(0) != nil {
		t.Fatalf("over after 13 rounds: %+v", res)
	}
	// Each seat scored ones to chance in order with four of its number
	// and a six: its number's box, sixes, three and four of a kind and
	// chance score.
	if !slices.Equal(res.Scores, []int{40, 56, 72}) || !slices.Equal(res.Winners, []int{2}) {
		t.Fatalf("result %+v", res)
	}
	if v := g.View(0).(View); v.Scores != nil {
		t.Fatalf("no box scores once over: %v", v.Scores)
	}

	// Ties share the win.
	g = &Game{Cards: []Card{newCard(), newCard()}, Over: true}
	if res := g.Result(); !slices.Equal(res.Winners, []int{0, 1}) {
		t.Fatalf("tie %+v", res)
	}
	if newGame(t, 1).Result() != nil {
		t.Fatal("no result before the end")
	}
}

func TestLoad(t *testing.T) {
	g := newGame(t, 2)
	g.Apply(0, "roll", rng(1))
	g.Cards[1].Boxes[Chance] = 21
	data, _ := json.Marshal(g)
	loaded, err := Engine{}.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded, g) {
		t.Fatalf("loaded %+v, want %+v", loaded, g)
	}
	for _, bad := range []string{`{`, `{"cards":[]}`} {
		if _, err := (Engine{}).Load([]byte(bad)); err == nil {
			t.Fatalf("%s should not load", bad)
		}
	}
	for _, n := range []int{0, 7} {
		if _, err := (Engine{}).New(n, nil, nil); err == nil {
			t.Fatalf("%d players", n)
		}
	}
}

func TestBotChoices(t *testing.T) {
	g := newGame(t, 1)
	if m := (Engine{}).BotMove(g, 0, nil); m != "roll" {
		t.Fatalf("first: %s", m)
	}
	g.Dice, g.Rolls = [5]int{6, 6, 6, 2, 3}, 1
	if m := (Engine{}).BotMove(g, 0, nil); m != "roll:012" {
		t.Fatalf("three sixes: %s", m)
	}
	g.Dice, g.Rolls = [5]int{5, 5, 5, 5, 5}, 1
	if m := (Engine{}).BotMove(g, 0, nil); m != "score:yacht" {
		t.Fatalf("a yacht: %s", m)
	}
	g.Dice, g.Rolls = [5]int{2, 3, 4, 5, 6}, 1
	if m := (Engine{}).BotMove(g, 0, nil); m != "score:large-straight" {
		t.Fatalf("a large straight: %s", m)
	}
	// It counts the upper bonus: two twos are short of par for twos,
	// but less so than anything else on a poor last roll.
	g.Dice, g.Rolls = [5]int{2, 2, 4, 5, 6}, 3
	if m := (Engine{}).BotMove(g, 0, nil); m != "score:twos" {
		t.Fatalf("a poor last roll with twos: %s", m)
	}
	g.Dice, g.Rolls = [5]int{1, 3, 4, 5, 6}, 3
	if m := (Engine{}).BotMove(g, 0, nil); m != "score:small-straight" {
		t.Fatalf("a small straight beats a lone one: %s", m)
	}
	g.Dice, g.Rolls = [5]int{6, 6, 6, 6, 2}, 3
	if m := (Engine{}).BotMove(g, 0, nil); m != "score:sixes" {
		t.Fatalf("four sixes: %s", m)
	}
	// A bonus yacht goes in its number's box.
	h := newGame(t, 1)
	h.Cards[0].Boxes[Yacht] = 50
	h.Dice, h.Rolls = [5]int{3, 3, 3, 3, 3}, 1
	if m := (Engine{}).BotMove(h, 0, nil); m != "score:threes" {
		t.Fatalf("a bonus yacht: %s", m)
	}
	// With nothing good left to hope for, it gives up the cheapest box.
	g.Dice, g.Rolls = [5]int{1, 2, 4, 6, 6}, 3
	if m := (Engine{}).BotMove(g, 0, nil); m != "score:ones" {
		t.Fatalf("a poor last roll: %s", m)
	}
}

func TestBotsPlayToTheEnd(t *testing.T) {
	for players := 1; players <= 6; players += 5 {
		r := rng(uint64(players))
		g := newGame(t, players)
		for g.Result() == nil {
			m := (Engine{}).BotMove(g, g.Turn, r)
			if err := g.Apply(g.Turn, m, r); err != nil {
				t.Fatalf("bot's move %q: %v", m, err)
			}
		}
		for i, s := range g.Result().Scores {
			if s < 100 {
				t.Errorf("%d players: seat %d scored only %d", players, i, s)
			}
		}
	}
}
