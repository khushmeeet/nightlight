package checkers

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

// position builds a game from pieces on numbered squares.
func position(turn int, pieces map[int]byte) *Game {
	b := []byte(strings.Repeat(".", squares))
	for sq, p := range pieces {
		b[sq-1] = p
	}
	return &Game{Board: string(b), Turn: turn, Winner: -1}
}

func legal(g *Game) []string {
	return slices.Sorted(slices.Values(g.Legal(g.Turn)))
}

func newGame(t *testing.T) *Game {
	t.Helper()
	g, err := Engine{}.New(2, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return g.(*Game)
}

func TestOpening(t *testing.T) {
	g := newGame(t)
	if g.Board != "bbbbbbbbbbbb........wwwwwwwwwwww" {
		t.Fatalf("board %q", g.Board)
	}
	want := []string{"10-14", "10-15", "11-15", "11-16", "12-16", "9-13", "9-14"}
	if got := legal(g); !slices.Equal(got, want) {
		t.Fatalf("dark's first moves: %v", got)
	}
	if !slices.Equal(g.ToMove(), []int{0}) || g.Legal(1) != nil {
		t.Fatal("dark moves first")
	}
	if err := g.Apply(1, "21-17", nil); !errors.Is(err, game.ErrIllegal) {
		t.Fatalf("light moving first: %v", err)
	}
	for _, bad := range []string{"9-12", "9-18", "13-17", "x", ""} {
		if err := g.Apply(0, bad, nil); !errors.Is(err, game.ErrIllegal) {
			t.Fatalf("%q: %v", bad, err)
		}
	}

	if err := g.Apply(0, "11-15", nil); err != nil {
		t.Fatal(err)
	}
	if g.Board != "bbbbbbbbbb.b..b.....wwwwwwwwwwww" || g.Turn != 1 {
		t.Fatalf("after 11-15: %q, turn %d", g.Board, g.Turn)
	}
	want = []string{"21-17", "22-17", "22-18", "23-18", "23-19", "24-19", "24-20"}
	if got := legal(g); !slices.Equal(got, want) {
		t.Fatalf("light's replies: %v", got)
	}
}

func TestCapturesAreCompulsory(t *testing.T) {
	g := position(0, map[int]byte{14: DarkMan, 18: LightMan, 1: DarkMan, 30: LightMan})
	if got := legal(g); !slices.Equal(got, []string{"14x23"}) {
		t.Fatalf("only the capture: %v", got)
	}
	if err := g.Apply(0, "1-5", nil); !errors.Is(err, game.ErrIllegal) {
		t.Fatalf("a step when a capture is there: %v", err)
	}
	if err := g.Apply(0, "14x23", nil); err != nil {
		t.Fatal(err)
	}
	if g.Board[17] != Empty || g.Board[22] != DarkMan || g.Board[13] != Empty {
		t.Fatalf("after the capture: %q", g.Board)
	}
}

func TestMultipleCaptures(t *testing.T) {
	// A capture must be followed to its end.
	g := position(0, map[int]byte{6: DarkMan, 10: LightMan, 19: LightMan, 32: LightMan})
	if got := legal(g); !slices.Equal(got, []string{"6x15x24"}) {
		t.Fatalf("double jump: %v", got)
	}
	if err := g.Apply(0, "6x15", nil); !errors.Is(err, game.ErrIllegal) {
		t.Fatalf("stopping halfway: %v", err)
	}
	if err := g.Apply(0, "6x15x24", nil); err != nil {
		t.Fatal(err)
	}
	if g.Board[9] != Empty || g.Board[18] != Empty || g.Board[23] != DarkMan {
		t.Fatalf("both pieces should be taken: %q", g.Board)
	}

	// A king jumps both ways, may choose between captures, and never
	// takes the same piece twice.
	g = position(0, map[int]byte{15: DarkKing, 18: LightMan, 17: LightMan, 10: LightMan})
	if got := legal(g); !slices.Equal(got, []string{"15x22x13", "15x6"}) {
		t.Fatalf("king's captures: %v", got)
	}
	if err := g.Apply(0, "15x6", nil); err != nil {
		t.Fatal(err)
	}
	if g.Board[5] != DarkKing || g.Board[9] != Empty || g.Board[16] != LightMan {
		t.Fatalf("after 15x6: %q", g.Board)
	}
}

func TestCrowning(t *testing.T) {
	// Reaching the far row crowns a man and ends its move, even when a
	// king could jump on.
	g := position(0, map[int]byte{22: DarkMan, 26: LightMan, 27: LightMan})
	if got := legal(g); !slices.Equal(got, []string{"22x31"}) {
		t.Fatalf("crowning ends the capture: %v", got)
	}
	if err := g.Apply(0, "22x31", nil); err != nil {
		t.Fatal(err)
	}
	if g.Board[30] != DarkKing {
		t.Fatalf("dark man on 31 is crowned: %q", g.Board)
	}

	g = position(1, map[int]byte{5: LightMan, 20: DarkMan})
	if err := g.Apply(1, "5-1", nil); err != nil {
		t.Fatal(err)
	}
	if g.Board[0] != LightKing {
		t.Fatalf("light man on 1 is crowned: %q", g.Board)
	}

	// A capture may land in the corner square, and crown there.
	g = position(1, map[int]byte{10: LightMan, 6: DarkMan})
	if got := legal(g); !slices.Equal(got, []string{"10x1"}) {
		t.Fatalf("capture into the corner: %v", got)
	}
	if err := g.Apply(1, "10x1", nil); err != nil {
		t.Fatal(err)
	}
	if g.Board[0] != LightKing || g.Board[5] != Empty {
		t.Fatalf("after 10x1: %q", g.Board)
	}

	// A king reaching either end row stays the king it was.
	g = position(0, map[int]byte{6: DarkKing, 27: LightKing})
	g.Apply(0, "6-1", nil)
	g.Apply(1, "27-31", nil)
	if g.Board[0] != DarkKing || g.Board[30] != LightKing {
		t.Fatalf("kings on the end rows: %q", g.Board)
	}

	// Kings step backwards too; men never do.
	g = position(0, map[int]byte{18: DarkKing, 1: LightMan})
	if got := legal(g); !slices.Equal(got, []string{"18-14", "18-15", "18-22", "18-23"}) {
		t.Fatalf("king's steps: %v", got)
	}
	g = position(0, map[int]byte{18: DarkMan, 1: LightMan})
	if got := legal(g); !slices.Equal(got, []string{"18-22", "18-23"}) {
		t.Fatalf("man's steps: %v", got)
	}
}

func TestWinning(t *testing.T) {
	// Taking the last piece wins.
	g := position(0, map[int]byte{14: DarkMan, 18: LightMan})
	if err := g.Apply(0, "14x23", nil); err != nil {
		t.Fatal(err)
	}
	if r := g.Result(); r == nil || !slices.Equal(r.Winners, []int{0}) || r.Reason != "finished" {
		t.Fatalf("result %+v", r)
	}
	if g.ToMove() != nil || g.Legal(1) != nil {
		t.Fatal("nobody moves once it's over")
	}
	if err := g.Apply(1, "1-5", nil); !errors.Is(err, game.ErrIllegal) {
		t.Fatalf("a move after the end: %v", err)
	}

	// So does leaving the other side with no move.
	g = position(0, map[int]byte{1: DarkMan, 6: DarkMan, 9: DarkMan, 13: LightMan})
	if err := g.Apply(0, "1-5", nil); err != nil {
		t.Fatal(err)
	}
	if r := g.Result(); r == nil || !slices.Equal(r.Winners, []int{0}) {
		t.Fatalf("light is blocked: %+v", r)
	}
	if g.Result() == nil || newGame(t).Result() != nil {
		t.Fatal("only a finished game has a result")
	}
}

func TestQuietMovesDraw(t *testing.T) {
	g := position(0, map[int]byte{1: DarkKing, 9: DarkMan, 32: LightKing})
	g.Quiet = quietLimit - 1
	if err := g.Apply(0, "9-13", nil); err != nil {
		t.Fatal(err)
	}
	if g.Over || g.Quiet != 0 {
		t.Fatalf("a man's move starts the count again: %+v", g)
	}

	g.Quiet = quietLimit - 2
	if err := g.Apply(1, "32-28", nil); err != nil {
		t.Fatal(err)
	}
	if g.Over || g.Quiet != quietLimit-1 {
		t.Fatalf("one short of the limit: %+v", g)
	}
	if err := g.Apply(0, "1-6", nil); err != nil {
		t.Fatal(err)
	}
	if r := g.Result(); r == nil || len(r.Winners) != 0 {
		t.Fatalf("80 quiet moves draw: %+v", r)
	}

	// The same from a game started afresh.
	g = newGame(t)
	g.Board = position(0, map[int]byte{1: DarkKing, 32: LightKing}).Board
	g.Quiet = quietLimit - 1
	if err := g.Apply(0, "1-6", nil); err != nil {
		t.Fatal(err)
	}
	if r := g.Result(); r == nil || len(r.Winners) != 0 {
		t.Fatalf("a draw has no winner: %+v", r)
	}

	// A capture starts the count again too.
	g = position(0, map[int]byte{14: DarkKing, 18: LightMan, 32: LightKing})
	g.Quiet = quietLimit - 1
	if err := g.Apply(0, "14x23", nil); err != nil {
		t.Fatal(err)
	}
	if g.Over || g.Quiet != 0 {
		t.Fatalf("after a capture: %+v", g)
	}
}

func TestLoad(t *testing.T) {
	g := newGame(t)
	g.Apply(0, "11-15", nil)
	data, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := Engine{}.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	if *loaded.(*Game) != *g {
		t.Fatalf("loaded %+v, want %+v", loaded, g)
	}
	if _, err := (Engine{}).Load([]byte(`{"board":"bbb"}`)); err == nil {
		t.Fatal("a short board should not load")
	}
	if _, err := (Engine{}).Load([]byte(`{`)); err == nil {
		t.Fatal("bad JSON should not load")
	}
	if _, err := (Engine{}).New(3, nil, nil); err == nil {
		t.Fatal("three players")
	}
	if v := g.View(1); v != g {
		t.Fatal("nothing is hidden")
	}
}

func TestBotKeepsItsPieces(t *testing.T) {
	// 10-15 loses the man to 19x10; 10-14 is safe.
	for seed := range uint64(50) {
		g := position(0, map[int]byte{10: DarkMan, 19: LightMan})
		if m := (Engine{}).BotMove(g, 0, rand.New(rand.NewPCG(seed, 0))); m != "10-14" {
			t.Fatalf("seed %d: %s", seed, m)
		}
	}
	// Given a choice of captures, it takes the one that wins.
	for seed := range uint64(20) {
		g := position(0, map[int]byte{6: DarkMan, 7: DarkMan, 10: LightMan, 19: LightMan})
		if got := legal(g); !slices.Equal(got, []string{"6x15x24", "7x14"}) {
			t.Fatalf("captures: %v", got)
		}
		if m := (Engine{}).BotMove(g, 0, rand.New(rand.NewPCG(seed, 0))); m != "6x15x24" {
			t.Fatalf("seed %d: %s", seed, m)
		}
	}
}

func TestBotPlaysEitherSide(t *testing.T) {
	// 23-18 loses the man to 14x23; 23-19 is safe.
	for seed := range uint64(50) {
		g := position(1, map[int]byte{23: LightMan, 14: DarkMan})
		if m := (Engine{}).BotMove(g, 1, rand.New(rand.NewPCG(seed, 0))); m != "23-19" {
			t.Fatalf("seed %d: %s", seed, m)
		}
	}
}

func TestMaterial(t *testing.T) {
	if b := newGame(t).board(); b.material(0) != 0 || b.material(1) != 0 {
		t.Fatal("the start is even")
	}
	tests := []struct {
		pieces     map[int]byte
		seat, want int
	}{
		{map[int]byte{1: DarkKing}, 0, 150},
		{map[int]byte{1: DarkKing}, 1, -150},
		{map[int]byte{25: DarkMan}, 0, 112},  // six rows on
		{map[int]byte{5: LightMan}, 1, 112},  // six rows on, the other way
		{map[int]byte{29: LightMan}, 1, 100}, // at home
		{map[int]byte{5: LightMan, 25: DarkMan, 32: LightKing}, 0, -150},
	}
	for _, tt := range tests {
		b := position(0, tt.pieces).board()
		if got := b.material(tt.seat); got != tt.want {
			t.Errorf("%v for seat %d: %d, want %d", tt.pieces, tt.seat, got, tt.want)
		}
	}
}

// minimax is the bot's search without pruning.
func minimax(b *board, seat, depth int) int {
	moves := b.moves(seat)
	if len(moves) == 0 {
		return -10_000 - depth
	}
	if depth == 0 {
		return b.material(seat)
	}
	best := -inf
	for _, m := range moves {
		next := *b
		next.play(m)
		best = max(best, -minimax(&next, 1-seat, depth-1))
	}
	return best
}

func TestSearch(t *testing.T) {
	// Having no move loses, and losing sooner is worse.
	b := position(0, map[int]byte{32: LightMan}).board()
	if got := b.search(0, 3, -inf, inf); got != -10_003 {
		t.Fatalf("no move, 3 to go: %d", got)
	}
	if got := b.search(0, 0, -inf, inf); got != -10_000 {
		t.Fatalf("no move, none to go: %d", got)
	}

	// Pruning never changes the answer, and the move the bot picks is one
	// of the best: compare with a full search along random games.
	rng := rand.New(rand.NewPCG(7, 0))
	for range 3 {
		g := newGame(t)
		for ply := 0; ply < 40 && g.Result() == nil; ply++ {
			b := g.board()
			for depth := 1; depth <= 3; depth++ {
				if got, want := b.search(g.Turn, depth, -inf, inf), minimax(&b, g.Turn, depth); got != want {
					t.Fatalf("%q depth %d: search %d, minimax %d", g.Board, depth, got, want)
				}
			}
			next := b
			next.play(b.best(g.Turn, 3, rng))
			if got, want := -minimax(&next, 1-g.Turn, 2), minimax(&b, g.Turn, 3); got != want {
				t.Fatalf("%q: the bot's move scores %d, the best %d", g.Board, got, want)
			}
			legal := g.Legal(g.Turn)
			g.Apply(g.Turn, legal[rng.IntN(len(legal))], rng)
		}
	}
}

func TestBotsPlayToTheEnd(t *testing.T) {
	for seed := range uint64(3) {
		rng := rand.New(rand.NewPCG(seed, 0))
		g := newGame(t)
		for ply := 0; g.Result() == nil; ply++ {
			if ply > 400 {
				t.Fatalf("seed %d: no end after %d moves: %q", seed, ply, g.Board)
			}
			m := (Engine{}).BotMove(g, g.Turn, rng)
			if err := g.Apply(g.Turn, m, rng); err != nil {
				t.Fatalf("seed %d: bot's move %q: %v", seed, m, err)
			}
		}
	}
}
