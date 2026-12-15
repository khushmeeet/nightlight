package ludo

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

func newGame(t *testing.T, players int) *Game {
	t.Helper()
	g, err := Engine{}.New(players, nil, rng(1))
	if err != nil {
		t.Fatal(err)
	}
	return g.(*Game)
}

// rolled puts seat to move with a given roll.
func rolled(g *Game, seat, roll int) {
	g.Turn, g.Roll, g.Phase = seat, roll, PhaseMove
}

func apply(t *testing.T, g *Game, seat int, move string) {
	t.Helper()
	if err := g.Apply(seat, move, rng(1)); err != nil {
		t.Fatalf("%s: %v; legal %v", move, err, g.Legal(seat))
	}
}

func TestNew(t *testing.T) {
	for players, want := range map[int][]int{2: {0, 2}, 3: {0, 1, 2}, 4: {0, 1, 2, 3}} {
		g := newGame(t, players)
		if !slices.Equal(g.Quarters, want) || len(g.Tokens) != players || g.Tokens[0] != [4]int{-1, -1, -1, -1} {
			t.Errorf("%d players: %+v", players, g)
		}
	}
	for _, n := range []int{1, 5} {
		if _, err := (Engine{}).New(n, nil, rng(1)); err == nil {
			t.Errorf("%d players allowed", n)
		}
	}
}

func TestSquares(t *testing.T) {
	g := newGame(t, 4)
	if g.Square(0, 0) != 0 || g.Square(1, 0) != 13 || g.Square(3, 50) != (39+50)%52 || g.Square(0, 51) != -1 || g.Square(0, Yard) != -1 {
		t.Fatal("squares")
	}
	for sq, want := range map[int]bool{0: true, 8: true, 13: true, 21: true, 47: true, 1: false, 12: false, 51: false} {
		if Safe(sq) != want {
			t.Errorf("square %d safe: %v", sq, !want)
		}
	}
}

func TestLeavingTheYard(t *testing.T) {
	g := newGame(t, 2)
	if !slices.Equal(g.Legal(0), []string{"roll"}) || g.Legal(1) != nil {
		t.Fatal("start")
	}
	// Every roll but a six is lost while all tokens are in the yard.
	for seed := uint64(0); ; seed++ {
		g := newGame(t, 2)
		if err := g.Apply(0, "roll", rng(seed)); err != nil {
			t.Fatal(err)
		}
		if g.Roll == 6 {
			if g.Turn != 0 || g.Phase != PhaseMove || len(g.Legal(0)) != 4 {
				t.Fatalf("a six: %+v %v", g, g.Legal(0))
			}
			break
		}
		if g.Turn != 1 || g.Phase != PhaseRoll || g.Last == nil || g.Last.Token != -1 {
			t.Fatalf("roll %d: %+v", g.Roll, g)
		}
	}
	rolled(g, 0, 6)
	apply(t, g, 0, "move:2")
	if g.Tokens[0][2] != 0 || g.Turn != 0 || g.Phase != PhaseRoll {
		t.Fatalf("a six rolls again: %+v", g)
	}
}

func TestMovingAndHome(t *testing.T) {
	g := newGame(t, 2)
	g.Tokens[0] = [4]int{10, 53, Home, Yard}
	rolled(g, 0, 3)
	if got := g.Legal(0); !slices.Equal(got, []string{"move:0", "move:1"}) {
		t.Fatalf("%v", got)
	}
	apply(t, g, 0, "move:1")
	if g.Tokens[0][1] != Home || g.Turn != 1 {
		t.Fatalf("%+v", g)
	}
	rolled(g, 0, 4)
	if got := g.Legal(0); !slices.Equal(got, []string{"move:0"}) {
		t.Fatalf("an exact roll is needed: %v", got)
	}
}

func TestCapture(t *testing.T) {
	g := newGame(t, 2)
	// Seat 1 starts on square 26; its position 4 is square 30, which is
	// seat 0's position 30.
	g.Tokens[0][0] = 27
	g.Tokens[1][0] = 4
	rolled(g, 0, 3)
	apply(t, g, 0, "move:0")
	if g.Tokens[1][0] != Yard || !g.Last.Hit || g.Turn != 0 {
		t.Fatalf("no capture, or no bonus roll: %+v", g)
	}

	// Safe: seat 1's start square, 26, is seat 0's position 26.
	g = newGame(t, 2)
	g.Tokens[0][0] = 23
	g.Tokens[1][0] = 0
	rolled(g, 0, 3)
	apply(t, g, 0, "move:0")
	if g.Tokens[1][0] != 0 || g.Last.Hit || g.Turn != 1 {
		t.Fatalf("captured on a safe square: %+v", g)
	}

	// Two tokens on one square both go.
	g = newGame(t, 4)
	g.Tokens[0][0] = 10
	g.Tokens[1][0], g.Tokens[1][1] = 0, 1 // squares 13 and 14
	g.Tokens[1][1] = 1
	g.Tokens[2][0] = (14 - 26 + 52) % 52 // square 14 for seat 2
	rolled(g, 0, 4)
	apply(t, g, 0, "move:0")
	if g.Tokens[1][1] != Yard || g.Tokens[2][0] != Yard || g.Tokens[1][0] != 0 {
		t.Fatalf("%+v", g.Tokens)
	}
}

func TestWinning(t *testing.T) {
	g := newGame(t, 3)
	g.Tokens[2] = [4]int{Home, Home, Home, 50}
	rolled(g, 2, 6)
	apply(t, g, 2, "move:3")
	if res := g.Result(); res == nil || !slices.Equal(res.Winners, []int{2}) || !slices.Equal(res.Scores, []int{0, 0, 4}) {
		t.Fatalf("%+v", res)
	}
	if g.ToMove() != nil || g.Legal(2) != nil {
		t.Fatal("play goes on")
	}
}

func TestLoad(t *testing.T) {
	g := newGame(t, 4)
	g.Tokens[1][2] = 33
	data, _ := json.Marshal(g)
	back, err := Engine{}.Load(data)
	if err != nil || !reflect.DeepEqual(back, g) {
		t.Fatal(err)
	}
	if _, err := (Engine{}).Load([]byte(`{"tokens":[]}`)); err == nil {
		t.Error("bad game loaded")
	}
	if err := g.Apply(0, "move:0", rng(1)); !errors.Is(err, game.ErrIllegal) {
		t.Error(err)
	}
}

func TestBot(t *testing.T) {
	g := newGame(t, 2)
	g.Tokens[0] = [4]int{27, 5, Yard, Yard}
	g.Tokens[1][0] = 4 // seat 0's position 30
	rolled(g, 0, 3)
	if m := (Engine{}).BotMove(g, 0, nil); m != "move:0" {
		t.Errorf("didn't capture: %s", m)
	}
	rolled(g, 0, 6)
	g.Tokens[1][0] = Yard
	if m := (Engine{}).BotMove(g, 0, nil); m != "move:2" && m != "move:3" {
		t.Errorf("didn't bring a token out: %s", m)
	}
}

func TestBotsPlayToTheEnd(t *testing.T) {
	for players := 2; players <= 4; players++ {
		for seed := range uint64(10) {
			g := newGame(t, players)
			r := rng(seed)
			for step := 0; g.Result() == nil; step++ {
				if step > 20000 {
					t.Fatal("no end")
				}
				seat := g.ToMove()[0]
				if err := g.Apply(seat, Engine{}.BotMove(g, seat, r), r); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}
