package catalogue

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/khushmeeet/nightlight/server/internal/game"
)

// The games that can play on without a player who left.
var droppers = []string{"ludo", "eights", "poker", "dominoes", "yacht", "landlord"}

func TestDroppersAreTheExpectedGames(t *testing.T) {
	var got []string
	for _, info := range Games(nil).Infos() {
		e, _ := Games(nil).Lookup(info.ID)
		g, err := e.New(info.MinPlayers, defaults(info), rand.New(rand.NewPCG(1, 1)))
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := g.(game.Dropper); ok {
			got = append(got, info.ID)
		}
	}
	slices.Sort(got)
	want := slices.Sorted(slices.Values(droppers))
	if !slices.Equal(got, want) {
		t.Fatalf("games that drop players: %v, want %v", got, want)
	}
}

// TestDroppedPlayersSitOut plays each game with bots at every seat,
// dropping players one by one at random moments until one is left. A
// dropped seat must never be asked to move or win, and the game must
// still end, saved and loaded along the way.
func TestDroppedPlayersSitOut(t *testing.T) {
	games := Games(nil)
	for _, id := range droppers {
		e, _ := games.Lookup(id)
		info := e.Info()
		for _, players := range slices.Compact([]int{3, info.MaxPlayers}) {
			for run := range 20 {
				t.Run(fmt.Sprintf("%s/%d/%d", id, players, run), func(t *testing.T) {
					rng := rand.New(rand.NewPCG(uint64(run), uint64(players)))
					g, err := e.New(players, defaults(info), rng)
					if err != nil {
						t.Fatal(err)
					}
					var gone []int
					var res *game.Result
					for step := 0; res == nil; step++ {
						if step > 50_000 {
							t.Fatalf("no end after %d moves", step)
						}
						if len(gone) < players-1 && rng.IntN(40) == 0 {
							seat := rng.IntN(players)
							if !slices.Contains(gone, seat) {
								gone = append(gone, seat)
								res = g.(game.Dropper).Drop(seat, rng)
								if res == nil && len(gone) == players-1 {
									t.Fatal("one player left but the game goes on")
								}
								g = reload(t, e, g)
								continue
							}
						}
						for _, s := range g.ToMove() {
							if slices.Contains(gone, s) {
								t.Fatalf("seat %d left but is to move", s)
							}
						}
						for _, s := range gone {
							if l := g.Legal(s); len(l) > 0 {
								t.Fatalf("seat %d left but may play %v", s, l)
							}
						}
						movers := g.ToMove()
						if len(movers) == 0 {
							res = g.Result()
							if res == nil {
								t.Fatal("nobody to move and no result")
							}
							break
						}
						s := movers[rng.IntN(len(movers))]
						if err := g.Apply(s, e.BotMove(g, s, rng), rng); err != nil {
							t.Fatalf("bot move: %v", err)
						}
						res = g.Result()
					}
					if len(res.Winners) == 0 && len(gone) == players-1 {
						t.Fatalf("one player left but nobody won: %+v", res)
					}
					for _, w := range res.Winners {
						if slices.Contains(gone, w) {
							t.Fatalf("seat %d left but won: %+v", w, res)
						}
					}
				})
			}
		}
	}
}

func defaults(info game.Info) game.Options {
	opts, err := info.CheckOptions(nil)
	if err != nil {
		panic(err)
	}
	return opts
}

func reload(t *testing.T, e game.Engine, g game.Game) game.Game {
	t.Helper()
	data, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	g, err = e.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	return g
}
