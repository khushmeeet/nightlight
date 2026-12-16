package goban

import (
	"encoding/json"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

func newGame(t *testing.T, size string) *Game {
	t.Helper()
	g, err := Engine{}.New(2, game.Options{"size": size, "side": "black"}, rand.New(rand.NewPCG(1, 2)))
	if err != nil {
		t.Fatal(err)
	}
	return g.(*Game)
}

// setUp builds a position from rows drawn top first, with Black to play
// unless turn says otherwise.
func setUp(t *testing.T, rows ...string) *Game {
	t.Helper()
	g := newGame(t, "9")
	g.Board = strings.Join(rows, "")
	if len(g.Board) != 81 {
		t.Fatalf("board of %d points", len(g.Board))
	}
	g.History = []uint64{hash(g.Board)}
	return g
}

func mustPlay(t *testing.T, g *Game, seat int, moves ...string) {
	t.Helper()
	for _, m := range moves {
		if err := g.Apply(seat, m, nil); err != nil {
			t.Fatalf("%s for seat %d: %v", m, seat, err)
		}
		seat = 1 - seat
	}
}

func TestNames(t *testing.T) {
	g := newGame(t, "13")
	for _, c := range []struct {
		name  string
		point int
	}{{"A13", 0}, {"N13", 12}, {"A1", 156}, {"J5", 8*13 + 8}, {"H8", 5*13 + 7}} {
		if p := g.Point(c.name); p != c.point || g.Name(c.point) != c.name {
			t.Errorf("%s: point %d, name %q", c.name, p, g.Name(c.point))
		}
	}
	for _, bad := range []string{"I5", "O1", "A0", "A14", "", "pass", "A013", "A+13", "J05", "j5", "J5 "} {
		if g.Point(bad) >= 0 {
			t.Errorf("%q should not be a point", bad)
		}
	}
}

func TestSides(t *testing.T) {
	for side, black := range map[string]int{"black": 0, "white": 1} {
		g, _ := Engine{}.New(2, game.Options{"size": "9", "side": side}, rand.New(rand.NewPCG(1, 1)))
		if got := g.(*Game).BlackSeat; got != black {
			t.Errorf("side %s: black is seat %d", side, got)
		}
		if g.ToMove()[0] != black {
			t.Errorf("side %s: black moves first", side)
		}
	}
	if _, err := (Engine{}).New(2, game.Options{"size": "11", "side": "black"}, nil); err == nil {
		t.Error("11 lines is not a size")
	}
}

func TestCapture(t *testing.T) {
	g := setUp(t,
		".........",
		"....x....",
		"...xo....",
		"....x....",
		".........",
		".........",
		".........",
		".........",
		".........",
	)
	mustPlay(t, g, 0, "F7")
	if g.Board[g.Point("E7")] != Empty || g.Prisoners != [2]int{1, 0} {
		t.Fatalf("white stone should be taken: %v %v", g.Board[g.Point("E7")], g.Prisoners)
	}
}

func TestSuicideIsIllegal(t *testing.T) {
	g := setUp(t,
		".o.......",
		"o........",
		".........",
		".........",
		".........",
		".........",
		".........",
		".........",
		".........",
	)
	if slices.Contains(g.Legal(0), "A9") {
		t.Fatal("A9 is suicide for Black")
	}
	if err := g.Apply(0, "A9", nil); err == nil {
		t.Fatal("suicide was played")
	}
}

func TestKo(t *testing.T) {
	g := setUp(t,
		".........",
		"..xo.....",
		".x.xo....",
		"..xo.....",
		".........",
		".........",
		".........",
		".........",
		".........",
	)
	g.Turn = White
	mustPlay(t, g, 1, "C7") // white takes the black stone on D7
	if g.Board[g.Point("D7")] != Empty {
		t.Fatal("white should take D7")
	}
	if slices.Contains(g.Legal(0), "D7") {
		t.Fatal("black may not retake the ko at once")
	}
	mustPlay(t, g, 0, "H2", "J1") // a ko threat and an answer elsewhere
	if !slices.Contains(g.Legal(0), "D7") {
		t.Fatal("black may retake after playing elsewhere")
	}
}

func TestPassesLeadToCountingAndScore(t *testing.T) {
	// Black walls off the left, White the right; a white stone sits dead
	// in Black's area.
	g := setUp(t,
		"...xo....",
		"...xo....",
		".o.xo....",
		"...xo....",
		"...xo....",
		"...xo....",
		"...xo....",
		"...xo....",
		"...xo....",
	)
	g.Prisoners = [2]int{2, 1}
	mustPlay(t, g, 0, "pass", "pass")
	if g.Phase != PhaseCount || len(g.ToMove()) != 2 {
		t.Fatalf("both count after two passes: %s, %v", g.Phase, g.ToMove())
	}
	if !slices.Equal(g.Dead, []int{g.Point("B7")}) {
		t.Fatalf("the white stone on B7 should be read as dead: %v", g.Dead)
	}
	// White disagrees, then thinks better of it.
	mustPlay(t, g, 1, "mark:B7")
	if len(g.Dead) != 0 {
		t.Fatal("B7 should be alive again")
	}
	if err := g.Apply(0, "accept", nil); err != nil {
		t.Fatal(err)
	}
	mustPlay(t, g, 1, "mark:B7")
	if g.Accepted != [2]bool{} {
		t.Fatal("a change takes back any acceptance")
	}
	mustPlay(t, g, 0, "accept", "accept")
	res := g.Result()
	if res == nil {
		t.Fatal("both accepted, so the game is over")
	}
	// Black: 27 points of territory including B7, 2 prisoners and the dead
	// stone: 30. White: 36 points of territory, 1 prisoner and 6.5 komi:
	// 43.5.
	if g.Final.Territory != [2]int{27, 36} || g.Final.Halves != [2]int{60, 87} {
		t.Fatalf("count %+v", g.Final)
	}
	if !slices.Equal(res.Winners, []int{1}) {
		t.Fatalf("white wins: %+v", res)
	}
}

// TestBotYieldsOnACountItIsUnsureOf checks that the bot disputes a group's
// status once, then takes the other player's word for it, so a wrong
// guess can't hold the count up for ever.
func TestBotYieldsOnACountItIsUnsureOf(t *testing.T) {
	g := setUp(t,
		"...xo....",
		"...xo....",
		".o.xo....",
		"...xo....",
		"...xo....",
		"...xo....",
		"...xo....",
		"...xo....",
		"...xo....",
	)
	mustPlay(t, g, 0, "pass", "pass")
	bot := func() string { return Engine{}.BotMove(g, 0, nil) }
	if m := bot(); m != "accept" {
		t.Fatalf("the bot agrees with its own estimate: %s", m)
	}
	// White says the stone on B7 lives; the bot disagrees once.
	mustPlay(t, g, 1, "mark:B7")
	if m := bot(); m != "mark:B7" {
		t.Fatalf("the bot should dispute B7 once: %s", m)
	}
	mustPlay(t, g, 0, "mark:B7")
	// White insists, and the bot gives way.
	mustPlay(t, g, 1, "mark:B7")
	if m := bot(); m != "accept" {
		t.Fatalf("the bot should take white's word for B7: %s", m)
	}
	mustPlay(t, g, 0, "accept")
	mustPlay(t, g, 1, "accept")
	if g.Result() == nil || len(g.Dead) != 0 {
		t.Fatalf("the game ends with B7 alive: dead %v", g.Dead)
	}
}

func TestResume(t *testing.T) {
	g := newGame(t, "9")
	mustPlay(t, g, 0, "E5", "pass", "pass")
	if g.Phase != PhaseCount {
		t.Fatal("counting")
	}
	mustPlay(t, g, 0, "resume")
	if g.Phase != PhasePlay || !slices.Equal(g.ToMove(), []int{1}) {
		t.Fatalf("play resumes with white, who passed first: %v", g.ToMove())
	}
}

func TestLoad(t *testing.T) {
	g := newGame(t, "13")
	mustPlay(t, g, 0, "D4", "K10", "pass")
	data, _ := json.Marshal(g)
	loaded, err := Engine{}.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(loaded.Legal(1), g.Legal(1)) {
		t.Fatal("the loaded game should allow the same moves")
	}
}

// TestBotsPlayToTheEnd plays bots against each other on each board and
// checks they finish, counting included.
func TestBotsPlayToTheEnd(t *testing.T) {
	for _, size := range []string{"9", "13", "19"} {
		for run := range 3 {
			rng := rand.New(rand.NewPCG(uint64(run), 7))
			gg, _ := Engine{}.New(2, game.Options{"size": size, "side": "random"}, rng)
			g := gg.(*Game)
			for step := 0; g.Result() == nil; step++ {
				if step > 3000 {
					t.Fatalf("size %s: no end after %d moves", size, step)
				}
				to := g.ToMove()
				seat := to[rng.IntN(len(to))]
				m := Engine{}.BotMove(g, seat, rng)
				if !slices.Contains(g.Legal(seat), m) {
					t.Fatalf("bot chose %q, not legal", m)
				}
				if err := g.Apply(seat, m, rng); err != nil {
					t.Fatal(err)
				}
			}
			t.Logf("size %s: %d moves, %+v", size, g.Moves, *g.Final)
			stones := strings.Count(g.Board, "x") + strings.Count(g.Board, "o")
			if stones < g.Size*g.Size/4 {
				t.Errorf("size %s: only %d stones on the board at the end", size, stones)
			}
		}
	}
}
