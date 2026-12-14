package table

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/khushmeeet/nightlight/server/internal/auth"
	"github.com/khushmeeet/nightlight/server/internal/game/catalogue"
)

// TestEveryGamePlaysThrough plays each game the server offers to the end
// at a table, with the fewest and the most players: Ann picks a random
// move from those her state allows, and bots take the other seats.
func TestEveryGamePlaysThrough(t *testing.T) {
	games := catalogue.Games(nil)
	for _, info := range games.Infos() {
		for _, players := range slices.Compact([]int{info.MinPlayers, info.MaxPlayers}) {
			t.Run(fmt.Sprintf("%s/%d", info.ID, players), func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					r := NewRegistry(games, auth.NewSigner([]byte("0123456789abcdef0123456789abcdef")), Options{})
					t.Cleanup(func() { r.Shutdown(context.Background()) })
					tb, err := r.Create(t.Context(), ann, info.ID, Setup{Players: players, FillWithBots: true}, -1)
					if err != nil {
						t.Fatal(err)
					}
					a := connect(t, tb, ann)
					a.send(inMsg{Type: msgStart})
					playThrough(t, a, players, rand.New(rand.NewPCG(uint64(players), 0)))
				})
			})
		}
	}
}

// playThrough plays Ann's moves until the game is over.
func playThrough(t *testing.T, a *player, players int, rng *rand.Rand) {
	t.Helper()
	var cur msg
	moves := 0
	for step := range 20_000 {
		fresh := false
		for _, m := range a.drain() {
			switch m.Type {
			case "state":
				cur, fresh = m, true
				if len(m.View) == 0 || string(m.View) == "null" {
					t.Fatalf("state without a view: %+v", m)
				}
				if lm := m.LastMove; lm != nil && lm.Seat != 0 && strings.Contains(lm.Move, ",") {
					t.Fatalf("Ann sees another seat's secret move %q", lm.Move)
				}
			case "reject":
				t.Fatalf("Ann's move was refused: %+v", m)
			case "game-over":
				res := m.Result
				for _, w := range res.Winners {
					if w < 0 || w >= players {
						t.Fatalf("winner %d of %d", w, players)
					}
				}
				if res.Scores != nil && len(res.Scores) != players {
					t.Fatalf("scores %v for %d players", res.Scores, players)
				}
				if moves == 0 {
					t.Fatal("Ann never moved")
				}
				t.Logf("Ann made %d moves; result %+v", moves, *res)
				return
			}
		}
		a.queued = nil
		if fresh && len(cur.Legal) > 0 {
			move := cur.Legal[rng.IntN(len(cur.Legal))]
			a.send(inMsg{Type: msgMove, V: cur.V, Move: move, MoveID: strconv.Itoa(step)})
			moves++
			continue
		}
		time.Sleep(botDelay) // the bots' turn
	}
	t.Fatalf("no game over; last state %+v", cur)
}
