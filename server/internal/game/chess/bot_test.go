package chess

import (
	"errors"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

// fakeAdvisor answers with a fixed move or error, and remembers what it
// was asked.
type fakeAdvisor struct {
	move         string
	err          error
	moves        []string
	skill, depth int
}

func (f *fakeAdvisor) BestMove(moves []string, skill, depth int) (string, error) {
	f.moves, f.skill, f.depth = slices.Clone(moves), skill, depth
	return f.move, f.err
}

func TestBotAsksTheAdvisor(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 1))
	g := newGame(t, game.Options{"side": "white", "level": "medium"})
	play(t, g, "e2e4")
	f := &fakeAdvisor{move: "c7c5"}
	if m := (Engine{Advisor: f}).BotMove(g, 1, rng); m != "c7c5" {
		t.Fatalf("the advisor's move: %s", m)
	}
	if !slices.Equal(f.moves, []string{"e2e4"}) || f.skill != levels["medium"].skill || f.depth != levels["medium"].depth {
		t.Fatalf("asked %+v", f)
	}

	// A failure or a move that isn't legal leaves it to the built-in search.
	for _, f := range []*fakeAdvisor{{move: "e2e4"}, {move: "", err: errors.New("crashed")}} {
		m := (Engine{Advisor: f}).BotMove(g, 1, rng)
		if !slices.Contains(g.Legal(1), m) {
			t.Fatalf("with %+v the bot played %q", f, m)
		}
	}
}

func TestBuiltInBot(t *testing.T) {
	rng := rand.New(rand.NewPCG(2, 2))
	for _, c := range []struct{ name, fen, want string }{
		{"takes a hanging queen", "4k3/8/8/3q4/8/8/8/3QK3 w - - 0 1", "d1d5"},
		{"mates in one", "7k/8/6K1/8/8/8/8/R7 w - - 0 1", "a1a8"},
		{"takes a loose knight", "4k3/8/8/8/8/2n5/8/Q3K3 w - - 0 1", "a1c3"},
		{"pushes a pawn as far as it can", "4k3/8/8/8/8/8/P7/4K3 w - - 0 1", "a2a4"},
		{"pushes Black's pawn too", "4k3/p7/8/8/8/8/8/4K3 b - - 0 1", "a7a5"},
		// The pawn taken is blocked, so the other side can't answer by
		// pushing it.
		{"takes a pawn before pushing one", "4k3/1p6/1P6/8/8/8/7P/4K2Q w - - 0 1", "h1b7"},
		{"takes a pawn before pushing one, as Black", "4k2q/7p/8/8/8/1p6/1P6/4K3 b - - 0 1", "h8b2"},
	} {
		g := fromFEN(t, c.fen)
		if m := (Engine{}).BotMove(g, g.seatToMove(), rng); m != c.want {
			t.Errorf("%s: played %s, want %s", c.name, m, c.want)
		}
	}

	// It looks at the reply: the pawn on d5 is guarded, so taking it
	// loses the queen.
	g := fromFEN(t, "4k3/8/4p3/3p4/8/8/8/3QK3 w - - 0 1")
	for range 20 {
		if m := (Engine{}).BotMove(g, 0, rng); m == "d1d5" {
			t.Fatal("the bot gave its queen for a pawn")
		}
	}
}

// TestBotsPlayToTheEnd plays the built-in bot against itself, and against
// random moves, which it should beat.
func TestBotsPlayToTheEnd(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 3))
	games := 6
	if testing.Short() {
		games = 2
	}
	wins := 0
	for i := range games {
		g := newGame(t, game.Options{"side": "white"})
		against := i%2 == 1 // random moves for seat 1 in every other game
		for g.Result() == nil {
			seat := g.ToMove()[0]
			var m string
			if against && seat == 1 {
				legal := g.Legal(1)
				m = legal[rng.IntN(len(legal))]
			} else {
				m = Engine{}.BotMove(g, seat, rng)
			}
			if err := g.Apply(seat, m, nil); err != nil {
				t.Fatalf("game %d: %s: %v", i, m, err)
			}
		}
		res := g.Result()
		if against && slices.Equal(res.Winners, []int{0}) {
			wins++
		}
		t.Logf("game %d, random moves %v: %s after %d half-moves", i, against, g.end, len(g.Moves))
	}
	if wins < games/2-1 {
		t.Fatalf("the bot beat random moves in only %d of %d games", wins, games/2)
	}
}
