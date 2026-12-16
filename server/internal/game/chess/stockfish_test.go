package chess_test

import (
	"math/rand/v2"
	"os"
	"os/exec"
	"testing"

	"github.com/khushmeeet/nightlight/server/internal/game"
	"github.com/khushmeeet/nightlight/server/internal/game/chess"
	"github.com/khushmeeet/nightlight/server/internal/stockfish"
)

// counted counts the advisor's failures, so the test knows Stockfish
// itself played every move.
type counted struct {
	chess.Advisor
	asked, failed int
}

func (c *counted) BestMove(moves []string, skill, depth int) (string, error) {
	c.asked++
	m, err := c.Advisor.BestMove(moves, skill, depth)
	if err != nil {
		c.failed++
	}
	return m, err
}

// TestStockfishBotsPlayToTheEnd plays Stockfish against itself at each
// bot level.
func TestStockfishBotsPlayToTheEnd(t *testing.T) {
	// NIGHTLIGHT_STOCKFISH, if set, must work; else stockfish on PATH,
	// without which the test is skipped.
	var path string
	if p := os.Getenv("NIGHTLIGHT_STOCKFISH"); p != "" {
		var err error
		if path, err = exec.LookPath(p); err != nil {
			t.Fatalf("NIGHTLIGHT_STOCKFISH: %v", err)
		}
	} else {
		var err error
		if path, err = exec.LookPath("stockfish"); err != nil {
			t.Skip("no stockfish on PATH; set NIGHTLIGHT_STOCKFISH to run this test")
		}
	}
	pool := stockfish.New(path, 1, nil)
	defer pool.Close()
	rng := rand.New(rand.NewPCG(4, 4))

	for _, level := range []string{"easy", "medium", "hard"} {
		t.Run(level, func(t *testing.T) {
			advisor := &counted{Advisor: pool}
			e := chess.Engine{Advisor: advisor}
			g, err := e.New(2, game.Options{"side": "random", "level": level}, rng)
			if err != nil {
				t.Fatal(err)
			}
			for g.Result() == nil {
				seat := g.ToMove()[0]
				if err := g.Apply(seat, e.BotMove(g, seat, rng), nil); err != nil {
					t.Fatal(err)
				}
			}
			if advisor.failed > 0 {
				t.Fatalf("Stockfish failed %d of %d times", advisor.failed, advisor.asked)
			}
			v := g.View(0).(chess.View)
			t.Logf("%s after %d moves; result %+v", v.End, len(v.History), *g.Result())
		})
	}
}
