package hearts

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

func rng(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, 0)) }

func newGame(t *testing.T, seed uint64) *Game {
	t.Helper()
	g, err := Engine{}.New(4, game.Options{"points": "100"}, rng(seed))
	if err != nil {
		t.Fatal(err)
	}
	return g.(*Game)
}

// playing builds a game in the middle of a hand, with tricks already
// played and seat turn to lead.
func playing(t *testing.T, turn, tricks int, hands ...string) *Game {
	t.Helper()
	g := &Game{Target: 100, Phase: PhasePlay, Turn: turn, Tricks: tricks}
	for i, h := range hands {
		g.Hands[i] = cs(t, h)
	}
	return g
}

func apply(t *testing.T, g *Game, seat int, move string) {
	t.Helper()
	if err := g.Apply(seat, move, rng(1)); err != nil {
		t.Fatalf("seat %d plays %s: %v", seat, move, err)
	}
}

// whole reports whether the cards in hands and set aside make the deck.
func whole(g *Game) bool {
	var all []cards.Card
	for i := range players {
		all = slices.Concat(all, g.Hands[i], g.Passing[i])
	}
	cards.Sort(all)
	return slices.Equal(all, cards.Deck())
}

func TestDeal(t *testing.T) {
	g := newGame(t, 1)
	for i, h := range g.Hands {
		if len(h) != 13 || !slices.IsSortedFunc(h, cards.Compare) {
			t.Fatalf("hand %d: %v", i, h)
		}
	}
	if !whole(g) || g.Phase != PhasePass || g.Target != 100 || g.Deal != 0 {
		t.Fatalf("new game %+v", g)
	}
	if !slices.Equal(g.ToMove(), []int{0, 1, 2, 3}) {
		t.Fatalf("everyone passes at once: %v", g.ToMove())
	}

	opts, _ := Engine{}.Info().CheckOptions(nil)
	if opts["points"] != "100" {
		t.Fatalf("default target: %v", opts)
	}
	if g, _ := (Engine{}).New(4, game.Options{"points": "50"}, rng(1)); g.(*Game).Target != 50 {
		t.Fatal("a 50-point game")
	}
	for _, opts := range []game.Options{{}, {"points": "x"}, {"points": "0"}} {
		if _, err := (Engine{}).New(4, opts, rng(1)); err == nil {
			t.Fatalf("options %v", opts)
		}
	}
	if _, err := (Engine{}).New(3, game.Options{"points": "100"}, rng(1)); err == nil {
		t.Fatal("three players")
	}
}

func TestPassing(t *testing.T) {
	g := newGame(t, 2)
	hand1 := slices.Clone(g.Hands[1])
	legal := g.Legal(1)
	if len(legal) != 286 || legal[0] != strings.Join(cards.Strings(hand1[:3]), ",") {
		t.Fatalf("every three cards: %d, first %q", len(legal), legal[0])
	}
	unsorted := hand1[1].String() + "," + hand1[0].String() + "," + hand1[2].String()
	for _, bad := range []string{unsorted, hand1[0].String(), hand1[0].String() + "," + hand1[1].String(), g.Hands[0][0].String() + "," + hand1[0].String() + "," + hand1[1].String()} {
		if err := g.Apply(1, bad, rng(1)); !errors.Is(err, game.ErrIllegal) {
			t.Fatalf("%q: %v", bad, err)
		}
	}

	chosen := [players]string{}
	for _, seat := range []int{1, 3, 0, 2} {
		chosen[seat] = g.Legal(seat)[seat*20]
		apply(t, g, seat, chosen[seat])
		if seat == 1 {
			if !slices.Equal(g.ToMove(), []int{0, 2, 3}) || g.Legal(1) != nil || len(g.Hands[1]) != 10 {
				t.Fatalf("after seat 1 passes: to move %v, hand %v", g.ToMove(), g.Hands[1])
			}
			v1, v0 := g.View(1).(View), g.View(0).(View)
			if strings.Join(cards.Strings(v1.Passing), ",") != chosen[1] || v1.Passed != [4]bool{false, true, false, false} {
				t.Fatalf("seat 1's view: %+v", v1)
			}
			if v0.Passing != nil || v0.Passed != v1.Passed || v0.Counts != [4]int{13, 10, 13, 13} {
				t.Fatalf("seat 0's view: %+v", v0)
			}
			data, _ := json.Marshal(v0)
			for _, c := range strings.Split(chosen[1], ",") {
				if strings.Contains(string(data), `"`+c+`"`) {
					t.Fatalf("seat 0 sees a card seat 1 passed: %s", data)
				}
			}
		}
		if !whole(g) {
			t.Fatalf("cards went missing after seat %d passed", seat)
		}
	}

	// The cards went left, and the two of clubs leads.
	for i := range players {
		got := strings.Join(cards.Strings(g.Received[(i+1)%players]), ",")
		if got != chosen[i] {
			t.Fatalf("seat %d passed %s, but seat %d got %s", i, chosen[i], (i+1)%players, got)
		}
		if len(g.Hands[i]) != 13 || !slices.IsSortedFunc(g.Hands[i], cards.Compare) {
			t.Fatalf("hand %d after passing: %v", i, g.Hands[i])
		}
	}
	if g.Phase != PhasePlay || !slices.Contains(g.Hands[g.Turn], twoOfClubs) {
		t.Fatalf("phase %s, turn %d", g.Phase, g.Turn)
	}
	if got := g.Legal(g.Turn); !slices.Equal(got, []string{"2C"}) {
		t.Fatalf("the first lead: %v", got)
	}
	if v := g.View(0).(View); v.Received == nil || v.Passing != nil || v.Passed != [4]bool{} {
		t.Fatalf("after passing: %+v", v)
	}

	if (&Game{}).PublicMove(1, chosen[1]) != "pass" || (&Game{}).PublicMove(1, "QS") != "QS" {
		t.Fatal("passed cards are secret; played ones are not")
	}
}

func TestPassDirections(t *testing.T) {
	for deal, offset := range []int{1, 3, 2, 0, 1} {
		if deal == 3 {
			continue // checked below
		}
		g := &Game{Target: 100, Deal: deal}
		g.deal(rng(uint64(deal)))
		if v := g.View(2).(View); v.PassTo != (2+offset)%players || v.Phase != PhasePass {
			t.Fatalf("deal %d: %+v", deal, v)
		}
		var chosen [players]string
		for i := range players {
			chosen[i] = g.Legal(i)[0]
			apply(t, g, i, chosen[i])
		}
		for i := range players {
			if got := strings.Join(cards.Strings(g.Received[(i+offset)%players]), ","); got != chosen[i] {
				t.Fatalf("deal %d: seat %d passed %s, but %s arrived", deal, i, chosen[i], got)
			}
		}
	}

	// Every fourth hand, nobody passes.
	g := &Game{Target: 100, Deal: 3}
	g.deal(rng(3))
	if v := g.View(0).(View); g.Phase != PhasePlay || v.PassTo != -1 || len(g.ToMove()) != 1 {
		t.Fatalf("a hand without passing: %+v", v)
	}
	if !slices.Contains(g.Hands[g.Turn], twoOfClubs) {
		t.Fatal("the two of clubs leads")
	}
}

func TestFirstTrick(t *testing.T) {
	g := playing(t, 0, 0, "2C 5D", "QS 3H 4D", "4H 5H", "7C KC")
	for _, bad := range []string{"5D", "QS"} {
		if err := g.Apply(0, bad, rng(1)); !errors.Is(err, game.ErrIllegal) {
			t.Fatalf("%s: %v", bad, err)
		}
	}
	apply(t, g, 0, "2C")
	if got := g.Legal(1); !slices.Equal(got, []string{"4D"}) {
		t.Fatalf("no points on the first trick: %v", got)
	}
	apply(t, g, 1, "4D")
	if got := g.Legal(2); !slices.Equal(got, []string{"4H", "5H"}) {
		t.Fatalf("unless there is nothing else: %v", got)
	}
	apply(t, g, 2, "4H")
	if got := g.Legal(3); !slices.Equal(got, []string{"7C", "KC"}) {
		t.Fatalf("follow suit: %v", got)
	}
	if g.Legal(0) != nil || !slices.Equal(g.ToMove(), []int{3}) {
		t.Fatal("one player at a time")
	}
	apply(t, g, 3, "KC")
	if g.Turn != 3 || g.Taken != [4]int{0, 0, 0, 1} || g.Tricks != 1 || len(g.Trick) != 0 || len(g.LastTrick) != 4 || !g.Broken {
		t.Fatalf("after the first trick: %+v", g)
	}
	if g.LastTrick[0] != (Play{Seat: 0, Card: twoOfClubs}) {
		t.Fatalf("last trick %v", g.LastTrick)
	}
}

func TestLeadingHearts(t *testing.T) {
	g := playing(t, 0, 1, "2H 5D")
	if got := g.Legal(0); !slices.Equal(got, []string{"5D"}) {
		t.Fatalf("hearts aren't broken: %v", got)
	}
	g.Broken = true
	if got := g.Legal(0); !slices.Equal(got, []string{"2H", "5D"}) {
		t.Fatalf("hearts are broken: %v", got)
	}
	g = playing(t, 0, 1, "2H 3H")
	if got := g.Legal(0); !slices.Equal(got, []string{"2H", "3H"}) {
		t.Fatalf("only hearts left: %v", got)
	}
	// After the first trick, a player who can follow suit must.
	g = playing(t, 1, 1, "5D", "3C 4D KD QS")
	g.Trick = []Play{{Seat: 0, Card: cs(t, "5D")[0]}}
	if got := g.Legal(1); !slices.Equal(got, []string{"4D", "KD"}) {
		t.Fatalf("follow suit: %v", got)
	}
	// After the first trick, anything goes when void.
	g = playing(t, 1, 1, "5D", "QS 3H 4C")
	g.Trick = []Play{{Seat: 0, Card: cs(t, "5D")[0]}}
	if got := g.Legal(1); !slices.Equal(got, []string{"QS", "3H", "4C"}) {
		t.Fatalf("void after the first trick: %v", got)
	}
}

func TestTricks(t *testing.T) {
	// The highest card of the suit led wins, whatever else is played.
	g := playing(t, 1, 5, "3D", "5D", "AS QS", "KD")
	apply(t, g, 1, "5D")
	apply(t, g, 2, "AS")
	apply(t, g, 3, "KD")
	apply(t, g, 0, "3D")
	if g.Turn != 3 || g.Taken != [4]int{} {
		t.Fatalf("king of diamonds takes it: %+v", g)
	}
	g = playing(t, 1, 5, "3D", "5D", "AS QS", "KD")
	apply(t, g, 1, "5D")
	apply(t, g, 2, "QS")
	apply(t, g, 3, "KD")
	apply(t, g, 0, "3D")
	if g.Taken != [4]int{0, 0, 0, 13} || g.Broken {
		t.Fatalf("the queen costs 13 and doesn't break hearts: %+v", g)
	}
}

func TestHandScoring(t *testing.T) {
	// The last trick ends the hand, and a new one is dealt.
	g := playing(t, 0, 12, "AH", "2H", "3C", "4C")
	g.Taken = [4]int{5, 13, 4, 0}
	g.Scores = [4]int{10, 20, 30, 40}
	for i, c := range []string{"AH", "2H", "3C", "4C"} {
		apply(t, g, i, c)
	}
	if g.Scores != [4]int{17, 33, 34, 40} || !slices.Equal(g.History, [][4]int{{7, 13, 4, 0}}) {
		t.Fatalf("scores %v, history %v", g.Scores, g.History)
	}
	if g.Deal != 1 || g.Phase != PhasePass || g.Tricks != 0 || g.Taken != [4]int{} || g.Broken || !whole(g) {
		t.Fatalf("the next hand: %+v", g)
	}
	if v := g.View(0).(View); v.PassTo != 3 || len(v.LastTrick) != 4 {
		t.Fatalf("passing right next, and the last trick still shows: %+v", v)
	}

	// Taking every point shoots the moon.
	g = playing(t, 0, 12, "AH", "2H", "3C", "4C")
	g.Taken = [4]int{24, 0, 0, 0}
	for i, c := range []string{"AH", "2H", "3C", "4C"} {
		apply(t, g, i, c)
	}
	if g.Scores != [4]int{0, 26, 26, 26} {
		t.Fatalf("the moon: %v", g.Scores)
	}
}

func TestGameEnds(t *testing.T) {
	g := playing(t, 0, 12, "AH", "2H", "3C", "4C")
	g.Scores = [4]int{40, 98, 50, 40}
	g.Taken = [4]int{0, 3, 0, 0}
	for i, c := range []string{"AH", "2H", "3C", "4C"} {
		apply(t, g, i, c)
	}
	// Seat 0 takes two points to reach 42, and seat 1 reaches 101.
	res := g.Result()
	if res == nil || !slices.Equal(res.Winners, []int{3}) || !slices.Equal(res.Scores, []int{42, 101, 50, 40}) {
		t.Fatalf("result %+v", res)
	}
	if g.ToMove() != nil || g.Legal(0) != nil {
		t.Fatal("nobody moves once it's over")
	}

	g = playing(t, 0, 12, "AH", "2H", "3C", "4C")
	g.Scores = [4]int{40, 97, 50, 42}
	g.Taken = [4]int{0, 3, 0, 0}
	for i, c := range []string{"AH", "2H", "3C", "4C"} {
		apply(t, g, i, c)
	}
	if res := g.Result(); res == nil || !slices.Equal(res.Winners, []int{0, 3}) {
		t.Fatalf("a shared win: %+v", res)
	}
	if newGame(t, 1).Result() != nil {
		t.Fatal("no result yet")
	}
}

func TestViewHidesHands(t *testing.T) {
	g := newGame(t, 4)
	v := g.View(2).(View)
	if !slices.Equal(v.Hand, g.Hands[2]) || v.Counts != [4]int{13, 13, 13, 13} || v.Trick == nil || v.History == nil {
		t.Fatalf("view %+v", v)
	}
	data, _ := json.Marshal(v)
	for _, i := range []int{0, 1, 3} {
		for _, c := range g.Hands[i] {
			if strings.Contains(string(data), `"`+c.String()+`"`) {
				t.Fatalf("seat 2 sees %s from seat %d", c, i)
			}
		}
	}
}

func TestLoad(t *testing.T) {
	g := newGame(t, 5)
	apply(t, g, 0, g.Legal(0)[7])
	data, _ := json.Marshal(g)
	loaded, err := Engine{}.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded.(*Game).View(0), g.View(0)) || !reflect.DeepEqual(loaded.ToMove(), g.ToMove()) {
		t.Fatalf("loaded %+v", loaded)
	}
	for _, bad := range []string{`{`, `{"target":100}`, `{"target":0,"phase":"play"}`} {
		if _, err := (Engine{}).Load([]byte(bad)); err == nil {
			t.Fatalf("%s should not load", bad)
		}
	}
}

func TestBot(t *testing.T) {
	bot := func(g *Game, seat int) string { return Engine{}.BotMove(g, seat, rng(1)) }

	g := playing(t, 0, 0, "2C 3C 9D QS KS AS 2H")
	g.Phase = PhasePass
	if m := bot(g, 0); m != "QS,KS,AS" {
		t.Fatalf("passes the queen and the spades above her: %s", m)
	}
	if !slices.Contains(g.Legal(0), "QS,KS,AS") {
		t.Fatal("the bot's pass is a legal move")
	}
	// Without dangerous spades: high hearts, then high cards in short
	// suits, which a long suit's ace doesn't beat.
	g = playing(t, 0, 0, "2C 3C 4C AC 9D TD 2S 3S 4S 2H 3H JH QH")
	g.Phase = PhasePass
	if m := bot(g, 0); m != "TD,JH,QH" {
		t.Fatalf("hearts and a short suit: %s", m)
	}

	// Void in the suit led, it throws the queen.
	g = playing(t, 1, 3, "", "QS AH 2S")
	g.Trick = []Play{{Seat: 0, Card: cs(t, "5D")[0]}}
	if m := bot(g, 1); m != "QS" {
		t.Fatalf("dump the queen: %s", m)
	}
	g.Hands[1] = cs(t, "3S AH 2H")
	if m := bot(g, 1); m != "AH" {
		t.Fatalf("or the highest heart: %s", m)
	}

	// Off-suit cards never win the trick, however high.
	g = playing(t, 2, 3, "", "", "3D 9D")
	g.Trick = []Play{{Seat: 0, Card: cs(t, "5D")[0]}, {Seat: 1, Card: cs(t, "AS")[0]}}
	if m := bot(g, 2); m != "3D" {
		t.Fatalf("five of diamonds is winning: %s", m)
	}
	// Following, it plays the highest card that still loses.
	g = playing(t, 2, 3, "", "", "3D 9D QD")
	g.Trick = []Play{{Seat: 0, Card: cs(t, "5D")[0]}, {Seat: 1, Card: cs(t, "TD")[0]}}
	if m := bot(g, 2); m != "9D" {
		t.Fatalf("duck: %s", m)
	}
	// If it must win, it wins high when last and low otherwise.
	g.Hands[2] = cs(t, "JD KD")
	if m := bot(g, 2); m != "JD" {
		t.Fatalf("someone may still beat it: %s", m)
	}
	g.Trick = append(g.Trick, Play{Seat: 3, Card: cs(t, "2D")[0]})
	g.Turn = 2
	if m := bot(g, 2); m != "KD" {
		t.Fatalf("it takes the trick anyway: %s", m)
	}
	// It won't spend the queen to win a trick someone may still beat.
	g = playing(t, 1, 3, "", "QS KS")
	g.Trick = []Play{{Seat: 0, Card: cs(t, "5S")[0]}}
	if m := bot(g, 1); m != "KS" {
		t.Fatalf("keep the queen: %s", m)
	}
	// Leading, it plays low and keeps the queen back.
	g = playing(t, 0, 3, "9C 4S QS")
	if m := bot(g, 0); m != "4S" {
		t.Fatalf("lead: %s", m)
	}
}

func TestBotsPlayToTheEnd(t *testing.T) {
	for seed := range uint64(6) {
		r := rng(seed)
		g := newGame(t, seed)
		for moves := 0; g.Result() == nil; moves++ {
			if moves > 5000 {
				t.Fatalf("seed %d: no end", seed)
			}
			seat := g.ToMove()[0]
			m := Engine{}.BotMove(g, seat, r)
			if err := g.Apply(seat, m, r); err != nil {
				t.Fatalf("seed %d: bot's move %q: %v", seed, m, err)
			}
		}
		for _, h := range g.History {
			sum := h[0] + h[1] + h[2] + h[3]
			if sum != moonPoints && sum != 3*moonPoints {
				t.Fatalf("seed %d: a hand cost %v", seed, h)
			}
		}
		if slices.Max(g.Scores[:]) < 100 {
			t.Fatalf("seed %d: ended at %v", seed, g.Scores)
		}
	}
}
