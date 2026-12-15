package backgammon

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

func rng(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, 0)) }

func newGame(t *testing.T, match, cube string, seed uint64) *Game {
	t.Helper()
	g, err := Engine{}.New(2, game.Options{"match": match, "cube": cube}, rng(seed))
	if err != nil {
		t.Fatal(err)
	}
	return g.(*Game)
}

// board sets seat's checkers on its own points: map point → count.
func place(p *Position, seat int, at map[int]int) {
	for pt, n := range at {
		p.Board[abs(seat, pt-1)] = sign(seat) * n
	}
}

// moving builds a game where seat is to move with the given dice.
func moving(seat int, roll [2]int, mine, theirs map[int]int) *Game {
	g := &Game{Match: 5, Cube: true, CubeValue: 1, CubeOwner: -1, Turn: seat}
	place(&g.Position, seat, mine)
	place(&g.Position, 1-seat, theirs)
	total := func(m map[int]int) int {
		n := 0
		for _, c := range m {
			n += c
		}
		return n
	}
	g.Off[seat] = checkers - total(mine)
	g.Off[1-seat] = checkers - total(theirs)
	g.Roll = roll
	g.Dice = []int{roll[0], roll[1]}
	if roll[0] == roll[1] {
		g.Dice = append(g.Dice, roll[0], roll[0])
	}
	g.Phase = PhaseMove
	g.TurnStart = g.Position
	return g
}

func apply(t *testing.T, g *Game, seat int, move string) {
	t.Helper()
	if err := g.Apply(seat, move, rng(1)); err != nil {
		t.Fatalf("%s: %v; legal %v", move, err, g.Legal(seat))
	}
}

func sorted(s []string) []string { s = slices.Clone(s); slices.Sort(s); return s }

func TestStart(t *testing.T) {
	for seed := range uint64(50) {
		g := newGame(t, "5", "on", seed)
		for seat := range 2 {
			n := g.Bar[seat] + g.Off[seat]
			for r := range points {
				n += g.count(seat, r)
			}
			if n != checkers {
				t.Fatalf("seat %d has %d checkers", seat, n)
			}
		}
		if g.Opening[0] == g.Opening[1] || g.Roll != g.Opening || g.Phase != PhaseMove ||
			(g.Turn == 0) != (g.Opening[0] > g.Opening[1]) || len(g.Dice) != 2 {
			t.Fatalf("opening %+v", g)
		}
		if g.Pips(g.Turn) != 167 || g.Pips(1-g.Turn) != 167 {
			t.Fatalf("pips %d %d", g.Pips(0), g.Pips(1))
		}
	}
	if _, err := (Engine{}).New(3, game.Options{"match": "5"}, rng(1)); err == nil {
		t.Error("three players")
	}
}

func TestSteps(t *testing.T) {
	for _, m := range []string{"13/8", "bar/22", "3/off:5", "6/off:6", "24/18"} {
		s, ok := parseStep(m)
		if !ok || s.String() != m {
			t.Errorf("%s reads as %+v %v", m, s, ok)
		}
	}
	for _, bad := range []string{"", "13", "13/13", "13/6", "0/1", "25/20", "3/off", "3/off:x", "8/12", "bar/18"} {
		if s, ok := parseStep(bad); ok {
			t.Errorf("%q read as %+v", bad, s)
		}
	}
}

func TestOpeningMoves(t *testing.T) {
	g := moving(0, [2]int{3, 1}, map[int]int{24: 2, 13: 5, 8: 3, 6: 5}, map[int]int{24: 2, 13: 5, 8: 3, 6: 5})
	legal := g.Legal(0)
	// The other side holds their 6, 8 and 13 points, which are our 19,
	// 17 and 12: 24/21 lands on their 4-point, open, and 24/23 too.
	for _, want := range []string{"8/5", "6/5", "24/21", "24/23", "13/10", "6/3", "8/7"} {
		if !slices.Contains(legal, want) {
			t.Errorf("%s missing from %v", want, legal)
		}
	}
	if slices.Contains(legal, "undo") || g.Legal(1) != nil {
		t.Error("undo before moving, or the other side may move")
	}
	apply(t, g, 0, "8/5")
	if got := sorted(g.Legal(0)); !slices.Contains(got, "6/5") || slices.Contains(got, "8/5") || !slices.Contains(got, "undo") {
		t.Fatalf("after 8/5 with the 3: %v", got)
	}
	apply(t, g, 0, "6/5")
	if g.Turn != 1 || g.Phase != PhaseRoll || g.Last == nil || !slices.Equal(g.Last.Moves, []string{"8/5", "6/5"}) {
		t.Fatalf("turn didn't pass: %+v", g)
	}
	if g.count(0, 4) != 2 || g.count(0, 7) != 2 || g.count(0, 5) != 4 {
		t.Fatal("the point wasn't made")
	}
}

func TestBarAndHitting(t *testing.T) {
	g := moving(0, [2]int{6, 2}, map[int]int{13: 2}, map[int]int{6: 2, 4: 1})
	g.Bar[0] = 1
	g.Off[0]--
	// Their 6-point is our 19 (blocked), their 4 is our 21: a blot.
	if got := g.Legal(0); !slices.Equal(got, []string{"bar/23"}) {
		t.Fatalf("with a checker on the bar: %v", got)
	}
	apply(t, g, 0, "bar/23")
	apply(t, g, 0, "23/17")
	g = moving(0, [2]int{4, 1}, map[int]int{13: 2}, map[int]int{4: 2, 16: 1})
	// Their blot on their 16-point is on our 9.
	apply(t, g, 0, "13/9")
	if g.Bar[1] != 1 || g.count(1, 15) != 0 || g.count(0, 8) != 1 {
		t.Fatalf("no hit: %+v", g.Position)
	}
}

func TestMustUseBothDice(t *testing.T) {
	// Their checkers on their 14, 15 and 16 block our 11, 10 and 9:
	// 13/10 is blocked, so 13/7 and then 7/4 is the only way to use both.
	g := moving(0, [2]int{6, 3}, map[int]int{13: 1}, map[int]int{15: 2, 16: 2, 14: 2})
	if got := g.Legal(0); !slices.Equal(got, []string{"13/7"}) {
		t.Fatalf("legal %v", got)
	}

	// Our 5 and 3 blocked: 10/5 can't be played, and 10/8 leaves 8/3
	// blocked, so only the 2 can be played.
	g = moving(0, [2]int{5, 2}, map[int]int{10: 1}, map[int]int{20: 2, 22: 2})
	if got := g.Legal(0); !slices.Equal(got, []string{"10/8"}) {
		t.Fatalf("only the smaller die: %v", got)
	}

	// Only our 3 blocked: either die can be played, but not both, so
	// the larger it must be.
	g = moving(0, [2]int{5, 2}, map[int]int{10: 1}, map[int]int{22: 2})
	if got := g.Legal(0); !slices.Equal(got, []string{"10/5"}) {
		t.Fatalf("larger die: %v", got)
	}
}

func TestBearingOff(t *testing.T) {
	g := moving(0, [2]int{6, 2}, map[int]int{4: 1, 2: 2}, map[int]int{24: 2})
	if got := sorted(g.Legal(0)); !slices.Equal(got, sorted([]string{"4/off:6", "4/2", "2/off:2"})) {
		t.Fatalf("legal %v", got)
	}
	g = moving(0, [2]int{5, 1}, map[int]int{7: 1, 3: 1}, map[int]int{1: 2})
	// Not all home: no bearing off until the 7 comes in.
	if slices.Contains(g.Legal(0), "3/off:5") {
		t.Fatalf("bore off from outside home: %v", g.Legal(0))
	}
	apply(t, g, 0, "7/6")
	// 3/off:5 isn't allowed while the 6 is higher.
	if got := g.Legal(0); !slices.Equal(got, []string{"6/1", "undo"}) {
		t.Fatalf("legal %v", got)
	}
}

func TestDoubles(t *testing.T) {
	g := moving(0, [2]int{2, 2}, map[int]int{13: 2}, map[int]int{24: 2})
	for range 4 {
		if g.Turn != 0 {
			t.Fatal("turn passed early")
		}
		apply(t, g, 0, g.Legal(0)[0])
	}
	if g.Turn != 1 || g.Pips(0) != 26-8 {
		t.Fatalf("pips %d", g.Pips(0))
	}
}

func TestUndo(t *testing.T) {
	g := moving(0, [2]int{3, 3}, map[int]int{13: 3, 6: 2}, map[int]int{24: 2})
	start := g.Position
	apply(t, g, 0, "13/10")
	apply(t, g, 0, "13/10")
	apply(t, g, 0, "undo")
	if g.Position != start || len(g.Dice) != 4 || len(g.Moves) != 0 {
		t.Fatalf("%+v", g)
	}
}

func TestNoMoveSkipsTurn(t *testing.T) {
	// A checker on the bar against a closed board: the roll can't be
	// played, so the turn passes at once.
	g := newGame(t, "5", "on", 1)
	g.Position = Position{}
	place(&g.Position, 1, map[int]int{6: 2, 5: 2, 4: 2, 3: 2, 2: 2, 1: 2, 13: 3})
	g.Bar[0], g.Off[0] = 1, 14
	g.Phase, g.Turn = PhaseRoll, 0
	apply(t, g, 0, "roll")
	if g.Turn != 1 || g.Phase != PhaseRoll || g.Last == nil || len(g.Last.Moves) != 0 {
		t.Fatalf("closed out but still moving: %+v", g)
	}
}

func TestDoublingCube(t *testing.T) {
	g := newGame(t, "5", "on", 3)
	g.Phase = PhaseRoll
	if !slices.Equal(g.Legal(g.Turn), []string{"roll", "double"}) {
		t.Fatalf("%v", g.Legal(g.Turn))
	}
	doubler := g.Turn
	apply(t, g, doubler, "double")
	if g.Legal(doubler) != nil || !slices.Equal(g.Legal(1-doubler), []string{"take", "drop"}) {
		t.Fatal("the other player doesn't answer")
	}
	apply(t, g, 1-doubler, "take")
	if g.CubeValue != 2 || g.CubeOwner != 1-doubler || g.Phase != PhaseRoll || g.Turn != doubler {
		t.Fatalf("%+v", g)
	}
	if slices.Contains(g.Legal(doubler), "double") {
		t.Error("the doubler doubles again without the cube")
	}
	g.Turn = 1 - doubler
	apply(t, g, g.Turn, "double")
	apply(t, g, doubler, "drop")
	if g.Score[1-doubler] != 2 || len(g.Games) != 1 || g.Games[0].Kind != "dropped" || g.CubeValue != 1 {
		t.Fatalf("drop: %+v", g)
	}

	off := newGame(t, "5", "off", 3)
	off.Phase = PhaseRoll
	if slices.Contains(off.Legal(off.Turn), "double") {
		t.Error("double with the cube off")
	}
}

func TestWinsAndMatch(t *testing.T) {
	for _, c := range []struct {
		name   string
		theirs map[int]int
		off    int
		bar    int
		points int
		kind   string
	}{
		{"single", map[int]int{6: 2}, 13, 0, 2, "single"},
		{"gammon", map[int]int{6: 15}, 0, 0, 4, "gammon"},
		{"backgammon", map[int]int{24: 1, 6: 14}, 0, 0, 6, "backgammon"},
		{"backgammon from the bar", map[int]int{6: 14}, 0, 1, 6, "backgammon"},
	} {
		g := moving(0, [2]int{6, 5}, map[int]int{2: 1}, c.theirs)
		g.Off[1], g.Bar[1] = c.off, c.bar
		g.CubeValue = 2
		g.Match = 9
		apply(t, g, 0, "2/off:6")
		if len(g.Games) != 1 || g.Games[0] != (GameRecord{0, c.points, c.kind}) || g.Score[0] != c.points {
			t.Errorf("%s: %+v", c.name, g.Games)
		}
		if g.Over || g.CubeValue != 1 || g.Pips(0) != 167 {
			t.Errorf("%s: next game not started", c.name)
		}
	}

	g := moving(0, [2]int{6, 5}, map[int]int{2: 1}, map[int]int{6: 2})
	g.Off[1] = 13
	g.Score = [2]int{4, 3}
	apply(t, g, 0, "2/off:6")
	if !g.Over || g.ToMove() != nil {
		t.Fatal("match not over")
	}
	if res := g.Result(); !slices.Equal(res.Winners, []int{0}) || !slices.Equal(res.Scores, []int{5, 3}) {
		t.Fatalf("%+v", res)
	}
}

func TestCrawford(t *testing.T) {
	g := moving(0, [2]int{6, 5}, map[int]int{2: 1}, map[int]int{6: 2})
	g.Off[1] = 13
	g.Score = [2]int{3, 0}
	apply(t, g, 0, "2/off:6") // 4 of 5: the next game is Crawford
	if !g.Crawford {
		t.Fatal("no Crawford game")
	}
	g.Phase = PhaseRoll
	if slices.Contains(g.Legal(g.Turn), "double") {
		t.Fatal("doubling in the Crawford game")
	}
	g.Position = Position{}
	place(&g.Position, 1, map[int]int{1: 1})
	place(&g.Position, 0, map[int]int{6: 2})
	g.Off = [2]int{13, 14}
	g.Turn, g.Phase = 1, PhaseRoll
	g.Roll, g.Dice, g.Phase = [2]int{1, 2}, []int{1, 2}, PhaseMove
	apply(t, g, 1, g.Legal(1)[0])
	if g.Crawford || !g.CrawfordDone || g.Score != [2]int{4, 1} {
		t.Fatalf("after Crawford: %+v", g)
	}
	g.Phase = PhaseRoll
	if !slices.Contains(g.Legal(g.Turn), "double") {
		t.Fatal("no doubling after the Crawford game")
	}
}

func TestViewFromEachSide(t *testing.T) {
	g := newGame(t, "5", "on", 9)
	g.Position = startPosition()
	v0, v1 := g.View(0).(View), g.View(1).(View)
	if v0.Points != v1.Points {
		t.Fatalf("the start looks different from each side:\n%v\n%v", v0.Points, v1.Points)
	}
	if v0.Points[23] != 2 || v0.Points[5] != 5 || v0.Points[0] != -2 || v0.Points[18] != -5 {
		t.Fatalf("%v", v0.Points)
	}
	place(&g.Position, 1, map[int]int{24: 1, 20: 1})
	if v := g.View(1).(View); v.Points[23] != 1 || v.Points[19] != 1 {
		t.Fatalf("seat 1 sees %v", v.Points)
	}
}

func TestLoad(t *testing.T) {
	g := newGame(t, "3", "on", 2)
	data, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Engine{}.Load(data)
	if err != nil || !reflect.DeepEqual(back, g) {
		t.Fatalf("%v\n%+v\n%+v", err, back, g)
	}
	if _, err := (Engine{}).Load([]byte(`{"match":0}`)); err == nil {
		t.Error("bad game loaded")
	}
	if err := g.Apply(g.Turn, "1/off:9", rng(1)); !errors.Is(err, game.ErrIllegal) {
		t.Error(err)
	}
}

func TestBotsPlayToTheEnd(t *testing.T) {
	for seed := range uint64(10) {
		g := newGame(t, "3", "on", seed)
		r := rng(seed)
		for step := 0; g.Result() == nil; step++ {
			if step > 20000 {
				t.Fatalf("seed %d: no end", seed)
			}
			seat := g.ToMove()[0]
			m := Engine{}.BotMove(g, seat, r)
			if !slices.Contains(g.Legal(seat), m) {
				t.Fatalf("bot move %s not in %v", m, g.Legal(seat))
			}
			if err := g.Apply(seat, m, r); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// The bot should beat a player who moves at random nearly every time.
func TestBotBeatsRandom(t *testing.T) {
	wins := 0
	for seed := range uint64(20) {
		g := newGame(t, "1", "off", seed)
		r := rng(seed + 100)
		for g.Result() == nil {
			seat := g.ToMove()[0]
			var m string
			if seat == 0 {
				m = Engine{}.BotMove(g, seat, r)
			} else {
				legal := slices.DeleteFunc(g.Legal(seat), func(m string) bool { return m == "undo" })
				m = legal[r.IntN(len(legal))]
			}
			if err := g.Apply(seat, m, r); err != nil {
				t.Fatal(err)
			}
		}
		if g.Result().Winners[0] == 0 {
			wins++
		}
	}
	if wins < 17 {
		t.Errorf("the bot won only %d of 20", wins)
	}
}
