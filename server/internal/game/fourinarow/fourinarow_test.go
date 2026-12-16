package fourinarow

import (
	"encoding/json"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

func newGame(t *testing.T) *Game {
	t.Helper()
	g, err := Engine{}.New(2, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return g.(*Game)
}

// play applies moves alternately, starting with seat 0.
func play(t *testing.T, g *Game, moves ...string) {
	t.Helper()
	for i, m := range moves {
		if err := g.Apply(i%2, m, nil); err != nil {
			t.Fatalf("move %d (%s): %v", i, m, err)
		}
	}
}

func TestVerticalWin(t *testing.T) {
	g := newGame(t)
	play(t, g, "3", "4", "3", "4", "3", "4", "3")
	res := g.Result()
	if res == nil || !slices.Equal(res.Winners, []int{0}) {
		t.Fatalf("result %+v", res)
	}
	if len(g.Line) != 4 || g.ToMove() != nil || g.Legal(1) != nil {
		t.Fatalf("game should be over with a line: %+v", g)
	}
}

func TestDiagonalWin(t *testing.T) {
	g := newGame(t)
	//  . . . X
	//  . . X O
	//  . X O O
	//  X O O X   (X is seat 0)
	play(t, g, "0", "1", "1", "2", "3", "2", "2", "3", "4", "3", "3")
	if res := g.Result(); res == nil || res.Winners[0] != 0 {
		t.Fatalf("want a diagonal win for seat 0, got %+v\n%v", res, g.Cells)
	}
}

func TestIllegalMoves(t *testing.T) {
	g := newGame(t)
	for _, m := range []string{"7", "-1", "x", "", "03", "+3", " 3", "3 "} {
		if err := g.Apply(0, m, nil); err != game.ErrIllegal {
			t.Errorf("Apply(%q) = %v", m, err)
		}
	}
	if err := g.Apply(1, "0", nil); err != game.ErrIllegal {
		t.Errorf("out of turn: %v", err)
	}
	play(t, g, "0", "0", "0", "0", "0", "0")
	if err := g.Apply(0, "0", nil); err != game.ErrIllegal {
		t.Errorf("full column: %v", err)
	}
	if slices.Contains(g.Legal(0), "0") {
		t.Error("a full column should not be legal")
	}
}

func TestDraw(t *testing.T) {
	g := newGame(t)
	// Fill columns in pairs so no four ever line up.
	order := []string{"0", "1", "0", "1", "0", "1", "1", "0", "1", "0", "1", "0",
		"2", "3", "2", "3", "2", "3", "3", "2", "3", "2", "3", "2",
		"4", "5", "4", "5", "4", "5", "5", "4", "5", "4", "5", "4",
		"6", "6", "6", "6", "6", "6"}
	play(t, g, order...)
	res := g.Result()
	if res == nil || len(res.Winners) != 0 {
		t.Fatalf("want a draw, got %+v\n%v", res, g.Cells)
	}
}

func TestLoadRoundTrip(t *testing.T) {
	g := newGame(t)
	play(t, g, "3", "4", "3")
	data, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := Engine{}.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	if h := loaded.(*Game); h.Cells != g.Cells || h.Turn != g.Turn || *h.Last != *g.Last {
		t.Fatalf("loaded %+v, want %+v", h, g)
	}
}

func TestBotTakesWinsAndBlocks(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))

	g := newGame(t)
	play(t, g, "0", "6", "0", "6", "0") // seat 0 threatens column 0
	if m := (Engine{}).BotMove(g, 1, rng); m != "0" {
		t.Errorf("bot should block column 0, played %s", m)
	}

	g = newGame(t)
	play(t, g, "0", "6", "0", "6", "1", "6") // seat 1 threatens column 6
	if m := (Engine{}).BotMove(g, 0, rng); m != "6" {
		t.Errorf("bot should block column 6, played %s", m)
	}
	g.Turn = 1
	if m := (Engine{}).BotMove(g, 1, rng); m != "6" {
		t.Errorf("bot should win in column 6, played %s", m)
	}
}

func TestBotBeatsRandomPlayer(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 7))
	wins := 0
	for range 50 {
		g := newGame(t)
		for g.Result() == nil {
			var m string
			if g.Turn == 0 {
				m = Engine{}.BotMove(g, 0, rng)
			} else {
				legal := g.Legal(1)
				m = legal[rng.IntN(len(legal))]
			}
			if err := g.Apply(g.Turn, m, nil); err != nil {
				t.Fatal(err)
			}
		}
		if w := g.Result().Winners; len(w) == 1 && w[0] == 0 {
			wins++
		}
	}
	if wins < 45 {
		t.Fatalf("bot won only %d of 50 games against random moves", wins)
	}
}

// board builds a position from rows drawn top to bottom, X for seat 0 and
// O for seat 1, with turn to move.
func board(t *testing.T, turn int, rows ...string) *Game {
	t.Helper()
	g := newGame(t)
	for i, line := range rows {
		r := len(rows) - 1 - i
		for c, ch := range line {
			switch ch {
			case 'X':
				g.Cells[r][c] = 1
			case 'O':
				g.Cells[r][c] = 2
			}
		}
	}
	g.Turn = turn
	return g
}

func TestBotNeverSetsUpAWin(t *testing.T) {
	// The opponent has three in row 1 and wins if the bot fills the cell
	// under either end, in column 0 or 4. Checked for both seats.
	for seat, g := range []*Game{
		board(t, 0,
			".OOO...",
			".OXO..."),
		board(t, 1,
			".XXX...",
			".XOX..."),
	} {
		rng := rand.New(rand.NewPCG(uint64(seat), 9))
		for range 200 {
			if m := (Engine{}).BotMove(g, seat, rng); m == "0" || m == "4" {
				t.Fatalf("seat %d played %s, letting the opponent win", seat, m)
			}
		}
	}
}

func TestBotBlocksEvenWhenBlockingLoses(t *testing.T) {
	// X threatens column 0. Blocking there lets X win on the diagonal
	// above, but every other move loses at once: block, and hope.
	g := board(t, 1,
		".X.....",
		"XOX....",
		"XOOX...",
		"XOOXO..")
	rng := rand.New(rand.NewPCG(3, 3))
	for range 100 {
		if m := (Engine{}).BotMove(g, 1, rng); m != "0" {
			t.Fatalf("bot should block column 0, played %s", m)
		}
	}
}

func TestBotFavoursTheCentre(t *testing.T) {
	// On an empty board, column c is weighted 4-|c-3|: 1 2 3 4 3 2 1.
	rng := rand.New(rand.NewPCG(5, 6))
	const n = 1600
	var count [Cols]int
	for range n {
		m := (Engine{}).BotMove(newGame(t), 0, rng)
		c := int(m[0] - '0')
		count[c]++
	}
	for c, got := range count {
		want := n * (4 - abs(c-3)) / 16
		if got < want*7/10 || got > want*13/10 {
			t.Errorf("column %d chosen %d times in %d, want about %d (all: %v)", c, got, n, want, count)
		}
	}
}

func TestWinningLineOrder(t *testing.T) {
	g := newGame(t)
	play(t, g, "0", "0", "1", "1", "3", "3", "2") // X fills row 0, ending in the middle
	if want := []Cell{{0, 0}, {0, 1}, {0, 2}, {0, 3}}; !slices.Equal(g.Line, want) {
		t.Errorf("row line %v, want %v", g.Line, want)
	}
	g = newGame(t)
	play(t, g, "0", "1", "1", "2", "3", "2", "2", "3", "4", "3", "3")
	if want := []Cell{{0, 0}, {1, 1}, {2, 2}, {3, 3}}; !slices.Equal(g.Line, want) {
		t.Errorf("diagonal line %v, want %v", g.Line, want)
	}
}

func TestBackslashDiagonalWin(t *testing.T) {
	// X has three down the "\" diagonal from the top left; the fourth
	// lands at the bottom of column 3.
	g := board(t, 0,
		"X......",
		"OX.....",
		"OOX....",
		"OOO....")
	if err := g.Apply(0, "3", nil); err != nil {
		t.Fatal(err)
	}
	if res := g.Result(); res == nil || !slices.Equal(res.Winners, []int{0}) {
		t.Fatalf("want a win for seat 0, got %+v", res)
	}
	if want := []Cell{{0, 3}, {1, 2}, {2, 1}, {3, 0}}; !slices.Equal(g.Line, want) {
		t.Errorf("line %v, want %v", g.Line, want)
	}
}
